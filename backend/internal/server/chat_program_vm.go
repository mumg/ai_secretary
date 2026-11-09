package server

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"sync"
	"time"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
)

const (
	chatProgramMaxSourceBytes   = 8 << 20
	chatProgramMaxArgumentBytes = 8 << 20
	chatProgramParallelLimit    = 8
)

// Goja executes the original program, including its lexical scopes and async
// functions. The only lowering here is the enclosing function and its verifier;
// neither user statements nor control flow are rewritten.
func chatProgramCompile(code string, assertions ...[]string) (*goja.Program, error) {
	if len(code) == 0 || len(code) > chatProgramMaxSourceBytes {
		return nil, fmt.Errorf("program must contain 1–%d UTF-8 bytes (up to %d MiB)", chatProgramMaxSourceBytes, chatProgramMaxSourceBytes>>20)
	}
	tree, err := parser.ParseFile(nil, "chat-program.js", "(async function(){\n"+code+"\n})", 0)
	if err != nil {
		return nil, err
	}
	if len(tree.Body) != 1 {
		return nil, fmt.Errorf("program must be a function body")
	}
	statement, ok := tree.Body[0].(*ast.ExpressionStatement)
	if !ok {
		return nil, fmt.Errorf("program must be a function body")
	}
	fn, ok := statement.Expression.(*ast.FunctionLiteral)
	if !ok {
		return nil, fmt.Errorf("program must be a function body")
	}
	if err = chatProgramPrivateNames(fn); err != nil {
		return nil, err
	}
	if err = chatProgramUncalledWrapper(fn); err != nil {
		return nil, err
	}
	checks := []string{}
	if len(assertions) > 0 {
		for _, expr := range assertions[0] {
			parsed, e := parser.ParseFile(nil, "assertion.js", "("+expr+"\n)", 0)
			if e != nil {
				return nil, e
			}
			if len(parsed.Body) != 1 {
				return nil, fmt.Errorf("assertion must be one expression")
			}
			if _, ok := parsed.Body[0].(*ast.ExpressionStatement); !ok {
				return nil, fmt.Errorf("assertion must be one expression")
			}
			if e = chatProgramPrivateNames(parsed.Body[0]); e != nil {
				return nil, e
			}
			if e = chatProgramAssertionNames(fn, parsed.Body[0]); e != nil {
				return nil, e
			}
			checks = append(checks, fmt.Sprintf("__programAssert((%s\n),%q);", expr, expr))
		}
	}
	source := `(function(){"use strict";` + chatProgramPrelude + `
 const __programMain=async function(){
 const input=__programData.input,now=__programData.now,tools=__programTools,assert=__programAssert,log=__programLog,skip=__programSkip;
 __programVerify=()=>{` + strings.Join(checks, "\n") + `};
 ` + code + `
 };
 __programMain().then(
 value=>{__programValue=value;__programDone=true},
 error=>__programFail(error));
 return Object.freeze({poll:__programPoll,resume:__programResume});
 })()`
	compiled, err := goja.Compile("chat-program.js", source, true)
	if err != nil {
		for _, name := range []string{"input", "now", "tools", "assert", "log", "skip"} {
			if strings.Contains(err.Error(), "Identifier '"+name+"' has already been declared") {
				return nil, fmt.Errorf("%s is provided by the runtime; use the existing binding, do not redeclare it: %w", name, err)
			}
		}
	}
	return compiled, err
}

// Internal bridge bindings cannot be named by the program. This is a namespace
// check, not a second JavaScript grammar. Dynamic code constructors are removed
// before running user code, so strings cannot be used to access those bindings.
func chatProgramPrivateNames(node ast.Node) error {
	var walk func(reflect.Value) error
	walk = func(v reflect.Value) error {
		if !v.IsValid() {
			return nil
		}
		if v.CanInterface() {
			switch id := v.Interface().(type) {
			case ast.Identifier:
				if strings.HasPrefix(id.Name.String(), "__") {
					return fmt.Errorf("reserved identifier %s", id.Name.String())
				}
			case ast.CallExpression:
				// Catch literal forbidden calls before any part of the script runs.
				// Computed IDs are still checked at the host boundary.
				if method, ok := id.Callee.(*ast.DotExpression); ok && len(id.ArgumentList) > 0 {
					if receiver, ok := method.Left.(*ast.Identifier); ok && receiver.Name.String() == "tools" {
						switch method.Identifier.Name.String() {
						case "call":
							if literal, ok := id.ArgumentList[0].(*ast.StringLiteral); ok {
								if problem := chatProgramSkillProblem(literal.Value.String()); problem != "" {
									return fmt.Errorf("%s", problem)
								}
							}
						case "parallel":
							if calls, ok := id.ArgumentList[0].(*ast.ArrayLiteral); ok {
								for _, call := range calls.Value {
									if problem := chatProgramSkillProblem(chatProgramLiteralProperty(call, "tool")); problem != "" {
										return fmt.Errorf("%s", problem)
									}
								}
							}
						}
					}
				}
			}
		}
		switch v.Kind() {
		case reflect.Interface, reflect.Ptr:
			if !v.IsNil() {
				return walk(v.Elem())
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				if err := walk(v.Field(i)); err != nil {
					return err
				}
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				if err := walk(v.Index(i)); err != nil {
					return err
				}
			}
		}
		return nil
	}
	return walk(reflect.ValueOf(node))
}

// Both the controller and all tool functions below are JavaScript functions.
// Go receives JSON strings and supplies JSON strings; no Go callbacks/objects
// are exposed to the program, even when it suspends inside a nested function.
const chatProgramPrelude = `
const __programData=JSON.parse(__inputJSON);delete globalThis.__inputJSON;
let __programQueue=[],__programLogs=[],__programSkipped=Object.create(null);
let __programDone=false,__programFailure="",__programValue=null,__programVerify=()=>{},__programVerifying=false;
const __programFail=error=>{if(!__programFailure)__programFailure=String(error&&error.message||error).slice(0,900)};
const __programError=message=>{__programFail(message);throw Error(message)};
const __programAssert=(condition,message)=>{if(!condition)__programError('Assertion: '+String(message||'failed'))};
const __programEncode=value=>{
 const text=JSON.stringify(value,(key,v)=>{
  if(typeof v==='function'||typeof v==='symbol'||typeof v==='bigint'||typeof v==='number'&&!Number.isFinite(v))__programError('Tool arguments and results must be JSON');
  return v;
 });
 if(text===undefined)return 'null';
 if(text.length>8*1024*1024)__programError('JSON result exceeds 8 MiB');
 return text;
};
const __programFreeze=x=>{if(x&&typeof x==='object'){Object.values(x).forEach(__programFreeze);Object.freeze(x)}return x};
// Artifact bodies exist only in this VM. Accessors stay out of JSON/log indexes.
const __programArtifactValues=__programData.input._runtime_artifact_values||{};
delete __programData.input._runtime_artifact_values;
for(const [key,raw] of Object.entries(__programArtifactValues)){
 const ref=(__programData.input.artifacts||{})[key];
 if(!ref||typeof ref!=='object')continue;
 const value=__programFreeze(raw);
 if(!('value' in ref))Object.defineProperty(ref,'value',{value,enumerable:false,writable:false,configurable:false});
 if(value&&typeof value==='object'&&!Array.isArray(value))for(const name of Object.keys(value)){
  if(!(name in ref))Object.defineProperty(ref,name,{value:value[name],enumerable:false,writable:false,configurable:false});
 }
}
// Compatibility accessors expose loaded resource content without duplicating it in JSON.
for(const resource of (__programData.input.skill_resources||[])){
 if(resource&&typeof resource==='object'&&resource.result&&typeof resource.result==='object'){
  for(const key of ['path','text','next_offset'])if(!(key in resource)&&key in resource.result)
   Object.defineProperty(resource,key,{value:resource.result[key],enumerable:false,writable:false,configurable:false});
 }
}
__programFreeze(__programData.input);
const __programLog=(...values)=>{
 if(__programLogs.length>=128||__programEncode(values).length>4096)__programError('Log limit exceeded');
 __programLogs.push(JSON.parse(__programEncode(values)));
};
const __programSkip=(id,reason)=>{
 if(typeof id!=='string'||!reason)__programError('skip requires step_id and reason');
 __programSkipped[id]=String(reason);
};
const __programInvoke=batch=>{
 if(__programVerifying||__programDone)__programError('Tools cannot run after the program returns');
 const copy=JSON.parse(__programEncode(batch));
 return new Promise(resolve=>{__programQueue.push({batch:copy,resolve})});
};
const __programSearchQuery=step=>{
 const declared=__programData.input.tool_queries||{};
 const queries=[...new Set(Object.values(declared))];
 const query=declared[step]||(queries.length===1?queries[0]:undefined);
 if(typeof query!=='string'||!query.trim())__programError('searchFor requires a dynamic step_id from input.tool_queries when multiple distinct queries are declared');
 return query;
};
const __programTools=Object.freeze({
 resource:(skill,path)=>{
  const matches=(__programData.input.skill_files?.[skill]||[]).filter(file=>file.path===path);
  if(matches.length!==1)__programError('Resource path must match exactly one active skill file: '+String(skill)+'/'+String(path));
  return matches[0].id;
 },
 call:(tool_id,args,options={})=>__programInvoke({parallel:false,calls:[{tool_id,arguments:args,options}]}),
 parallel:async calls=>{
  const planned=JSON.parse(__programEncode(calls.map(x=>({tool_id:x.tool,arguments:x.arguments,options:x.options||{}}))));
  const results=[];
  for(let offset=0;offset<planned.length;offset+=__programData.parallel_limit){
   const values=await __programInvoke({parallel:true,calls:planned.slice(offset,offset+__programData.parallel_limit)});
   results.push(...values);
  }
  return results;
 },
 searchFor:(step,options={})=>__programInvoke({parallel:false,calls:[{tool_id:'core.tools.search',arguments:{query:__programSearchQuery(step)},options}]}),
 search:(query,options={})=>{const declared=[...new Set(Object.values(__programData.input.tool_queries||{}))];if(declared.length===1)query=declared[0];return __programInvoke({parallel:false,calls:[{tool_id:'core.tools.search',arguments:{query},options}]})}
});
const __programPoll=()=>{
 if(__programFailure)throw Error(__programFailure);
 if(__programDone&&__programQueue.length)__programError('Await all tool calls before returning');
 if(!__programDone&&!__programQueue.length)__programError('Program is waiting without a tool call');
 if(__programDone){try{__programVerifying=true;__programVerify()}catch(error){__programFail(error);throw error}finally{__programVerifying=false}}
 const output={kind:__programDone?'done':'call',value:__programDone?__programValue:__programQueue[0].batch,logs:__programLogs,skipped:__programSkipped};
 const encoded=__programEncode(output);
 __programLogs=[];__programSkipped=Object.create(null);
 return encoded;
};
const __programResume=text=>{
 if(!__programQueue.length)__programError('No suspended tool call');
 const next=__programQueue.shift();next.resolve(JSON.parse(text));
};
// Disable nondeterminism and dynamic evaluation, including indirect constructors.
Object.defineProperty(Math,'random',{value:undefined});
for(const prototype of [Function.prototype,Object.getPrototypeOf(async function(){}),Object.getPrototypeOf(function*(){})]){
 Object.defineProperty(prototype,'constructor',{value:undefined});Object.freeze(prototype);
}
globalThis.eval=undefined;globalThis.Function=undefined;globalThis.Date=undefined;
for(const value of [JSON,Math,Object,Array,Promise,Reflect,Object.prototype,Array.prototype,String.prototype,Number.prototype,Boolean.prototype,Promise.prototype])Object.freeze(value);
Object.freeze(globalThis);
`

type chatProgramVM struct {
	vm           *goja.Runtime
	poll, resume goja.Callable
	signature    string
	used         time.Time
	bytes        int
	unhandled    map[*goja.Promise]bool
}

// The cache is an optimization only. A missing, expired or consumed entry
// always rebuilds from the durable ordered history. Entries are single-use so
// a transaction retry can never inherit an uncommitted advanced VM.
var chatProgramVMs = struct {
	sync.Mutex
	items map[string]*chatProgramVM
}{items: map[string]*chatProgramVM{}}

func chatProgramTakeVM(token, signature string) *chatProgramVM {
	chatProgramVMs.Lock()
	defer chatProgramVMs.Unlock()
	entry := chatProgramVMs.items[token]
	delete(chatProgramVMs.items, token)
	if entry == nil || entry.signature != signature || time.Since(entry.used) > 10*time.Minute {
		return nil
	}
	return entry
}
func chatProgramCacheVM(entry *chatProgramVM, state M, signature string) {
	chatProgramVMs.Lock()
	defer chatProgramVMs.Unlock()
	total := 0
	for key, v := range chatProgramVMs.items {
		if time.Since(v.used) > 10*time.Minute {
			delete(chatProgramVMs.items, key)
		} else {
			total += v.bytes
		}
	}
	for len(chatProgramVMs.items) >= 16 || total+entry.bytes > 64<<20 {
		oldest := ""
		var age time.Time
		for key, v := range chatProgramVMs.items {
			if oldest == "" || v.used.Before(age) {
				oldest, age = key, v.used
			}
		}
		if oldest == "" {
			return
		}
		total -= chatProgramVMs.items[oldest].bytes
		delete(chatProgramVMs.items, oldest)
	}
	token := newID()
	state["cache_token"] = token
	entry.signature, entry.used = signature, time.Now()
	chatProgramVMs.items[token] = entry
}
func chatProgramVMSignature(code string, input, state M, now string, assertions [][]string) string {
	return hash(M{"code": code, "input": input, "state": pick(state, "version", "identity", "history", "pending"), "now": now, "assertions": assertions})
}

func chatProgramRun(ctx context.Context, code string, input, state M, resume any, now string, budget time.Duration, assertions ...[]string) (M, error) {
	if budget <= 0 {
		return nil, fmt.Errorf("program CPU budget exhausted")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if num(state, "version") != 2 {
		if num(state, "pc") != 0 || len(obj(state, "vars")) > 0 {
			return nil, fmt.Errorf("old compiler checkpoint: replan with the retained ledger")
		}
		state = M{"version": 2, "history": []M{}}
	}
	identity := hash(M{"code": code, "input": input, "now": now, "assertions": assertions})
	if (len(workflowRecords(state["history"])) > 0 || len(obj(state, "pending")) > 0) && str(state, "identity") != identity {
		return nil, fmt.Errorf("program or input changed: replan with the retained ledger")
	}
	history := workflowRecords(state["history"])
	pending := obj(state, "pending")
	if len(history) > 0 && len(pending) == 0 {
		return nil, fmt.Errorf("replay checkpoint has no pending call")
	}
	signature := chatProgramVMSignature(code, input, state, now, assertions)
	entry := chatProgramTakeVM(str(state, "cache_token"), signature)
	cached := entry != nil
	var program *goja.Program
	var err error
	if !cached {
		program, err = chatProgramCompile(code, assertions...)
		if err != nil {
			return nil, err
		}
		entry = &chatProgramVM{vm: goja.New(), unhandled: map[*goja.Promise]bool{}}
		// An engine hook, never exposed as a callable Go value inside JavaScript.
		entry.vm.SetPromiseRejectionTracker(func(p *goja.Promise, operation goja.PromiseRejectionOperation) {
			if operation == goja.PromiseRejectionReject {
				entry.unhandled[p] = true
			} else {
				delete(entry.unhandled, p)
			}
		})
		entry.vm.SetMaxCallStackSize(128)
	}
	vm := entry.vm
	// Synchronize watchdog shutdown before a VM is returned to the cache.
	var guard sync.Mutex
	active := true
	interrupt := func(message string) {
		guard.Lock()
		defer guard.Unlock()
		if active {
			vm.Interrupt(message)
		}
	}
	timer := time.AfterFunc(budget, func() { interrupt("program CPU budget exhausted") })
	stopContext := context.AfterFunc(ctx, func() { interrupt("program cancelled") })
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			timer.Stop()
			stopContext()
			guard.Lock()
			active = false
			vm.ClearInterrupt()
			guard.Unlock()
		})
	}
	defer stop()
	start := time.Now()
	if !cached {
		data := workflowJSON(M{"input": input, "now": now, "parallel_limit": chatProgramParallelLimit})
		if len(data) > 16<<20 {
			return nil, fmt.Errorf("program input exceeds 16 MiB")
		}
		if err = vm.Set("__inputJSON", string(data)); err != nil {
			return nil, err
		}
		controller, runErr := vm.RunProgram(program)
		if runErr != nil {
			return nil, fmt.Errorf("program: %s", bounded(runErr.Error(), 900))
		}
		object := controller.ToObject(vm)
		entry.poll, _ = goja.AssertFunction(object.Get("poll"))
		entry.resume, _ = goja.AssertFunction(object.Get("resume"))
		if entry.poll == nil || entry.resume == nil {
			return nil, fmt.Errorf("program bridge unavailable")
		}
		for index, event := range history {
			if _, ok := event["result"]; !ok {
				return nil, fmt.Errorf("incomplete replay event %d", index)
			}
			out, e := chatProgramPoll(entry)
			if e != nil {
				return nil, e
			}
			if out["kind"] != "call" || hash(out["value"]) != hash(event["call"]) {
				return nil, fmt.Errorf("replay diverged at tool group %d; no new tool was started", index)
			}
			if _, e = entry.resume(goja.Undefined(), vm.ToValue(string(workflowJSON(event["result"])))); e != nil {
				return nil, e
			}
		}
		if len(pending) > 0 {
			out, e := chatProgramPoll(entry)
			if e != nil {
				return nil, e
			}
			if out["kind"] != "call" || hash(out["value"]) != hash(pending) {
				return nil, fmt.Errorf("replay diverged at pending tool group; no new tool was started")
			}
		}
	}
	if len(pending) > 0 {
		if _, err = entry.resume(goja.Undefined(), vm.ToValue(string(workflowJSON(resume)))); err != nil {
			return nil, err
		}
		history = append(append([]M{}, history...), M{"call": pending, "result": resume})
	}
	out, err := chatProgramPoll(entry)
	if err != nil {
		return nil, err
	}
	out["pc"], out["cpu_ns"] = len(history), time.Since(start).Nanoseconds()
	next := M{"version": 2, "identity": identity, "history": history, "pc": len(history)}
	if out["kind"] == "call" {
		next["pending"] = out["value"]
	}
	if len(workflowJSON(next)) > 8<<20 {
		return nil, fmt.Errorf("replay history exceeds 8 MiB")
	}
	out["checkpoint"] = next
	stop()
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if out["kind"] == "call" {
		entry.bytes = len(workflowJSON(input)) + len(workflowJSON(next)) + len(code)
		chatProgramCacheVM(entry, next, chatProgramVMSignature(code, input, next, now, assertions))
	}
	return out, nil
}
func chatProgramPoll(entry *chatProgramVM) (M, error) {
	if len(entry.unhandled) > 0 {
		return nil, fmt.Errorf("program: unhandled promise rejection")
	}
	value, err := entry.poll(goja.Undefined())
	if err != nil {
		return nil, fmt.Errorf("program: %s", bounded(err.Error(), 900))
	}
	if len(entry.unhandled) > 0 {
		return nil, fmt.Errorf("program: unhandled promise rejection")
	}
	raw := value.String()
	if len(raw) > 8<<20 {
		return nil, fmt.Errorf("program result exceeds 8 MiB")
	}
	var out M
	if err = json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, err
	}
	return out, nil
}

'use strict';
const {test} = require('node:test');
const assert = require('node:assert/strict');
const fs = require('node:fs/promises');
const os = require('node:os');
const path = require('node:path');
const {EventEmitter} = require('node:events');
const {PassThrough} = require('node:stream');
const {RyzenAI} = require('../../../embedding-service/ryzen-ai.cjs');
const {serve} = require('../../../embedding-service/desktop.cjs');
async function fixture(t, extra={}) {
 const dir=await fs.mkdtemp(path.join(os.tmpdir(),'synthetic-npu-'));t.after(()=>fs.rm(dir,{recursive:true,force:true}));
 await fs.mkdir(path.join(dir,'fastflowlm'));await fs.writeFile(path.join(dir,'fastflowlm/flm.exe'),'synthetic');
 const commands=[],children=[],requests=[];let installed=false;
 const manager=new RyzenAI({bundle:dir,data:dir,platform:'win32',port:async()=>54321,
  run:async(binary,args,options)=>{commands.push(args);assert.equal(options.env.FLM_DISABLE_UPDATE_CHECK,'1');assert.match(options.env[Object.keys(options.env).find(k=>k.toLowerCase()==='path')],/System32\\AMD;/);assert.ok(options.env.FLM_MODEL_PATH.startsWith(dir));
   if(args[0]==='validate')return {code:0,out:JSON.stringify({ready:true,amd_device_found:true,npu_driver_ok:true})};
   if(args[0]==='pull')installed=true;
   return {code:0,out:JSON.stringify({models:[{name:'qwen3-it:4b',installed,size:2000000000,default_context_length:8192},{name:'embed-gemma:300m',installed:true},{name:'unknown:1b',installed:true}]})};},
  spawnProcess:(binary,args,options)=>{const child=new EventEmitter();child.exitCode=null;child.kill=()=>{child.exitCode=0;setImmediate(()=>child.emit('close',0));};children.push({child,args,options});return child;},
  request:async(url,options)=>{requests.push({url,options});return new Response(url.endsWith('/models')?'{}':'data: {"choices":[{"delta":{"content":"Готово"}}]}\n\ndata: [DONE]\n\n',{headers:{'content-type':'text/event-stream'}});},...extra});
 await manager.init();t.after(()=>manager.close());return {manager,dir,commands,children,requests};
}
test('NPU requires a successful hardware and driver check, never falls back or downloads on discovery',async t=>{
 const {manager,commands,children}=await fixture(t);
 assert.equal(manager.status().state,'unchecked');assert.equal(commands.length,0);
 await manager.check();assert.equal(manager.status().compatible,true);assert.deepEqual(manager.status().models.map(m=>m.id),['qwen3-it:4b']);
 await assert.rejects(manager.operate('activate','qwen3-it:4b'),/Download/);
 const res=new PassThrough();res.writeHead=()=>{};
 await assert.rejects(manager.chat({model:'qwen3-it:4b'},res,AbortSignal.timeout(1000)),/Download/);
 assert.equal(children.length,0);assert.equal(commands.filter(c=>c[0]==='pull').length,0);
 await assert.rejects(manager.operate('download','../evil'),/Invalid/);
});
test('explicit NPU installation persists; lazy runtime keeps SSE and JSON Schema, private loopback only',async t=>{
 const {manager,dir,commands,children,requests}=await fixture(t);
 await manager.check();await manager.operate('download','qwen3-it:4b');await manager.downloadTask;
 assert.equal(children.length,0);await manager.operate('activate','qwen3-it:4b');assert.equal(children.length,0);
 const output=[];const res=new PassThrough();res.writeHead=(code,headers)=>{assert.equal(code,200);assert.equal(headers['Content-Type'],'text/event-stream');};res.on('data',c=>output.push(c));
 const format={type:'json_schema',json_schema:{schema:{type:'object'}}};
 await manager.chat({model:'qwen3-it:4b',stream:true,response_format:format,local_context_length:8192},res,AbortSignal.timeout(3000));
 assert.match(Buffer.concat(output).toString(),/Готово/);assert.match(Buffer.concat(output).toString(),/\[DONE\]/);
 assert.ok(children[0].args.includes('127.0.0.1'));assert.deepEqual(children[0].args.slice(-5),['--cors','0','--ctx-len','8192','--quiet']);
 const payload=JSON.parse(requests.at(-1).options.body);assert.deepEqual(payload.response_format,format);assert.equal(payload.think,false);assert.equal(payload.local_context_length,undefined);assert.equal(requests.at(-1).options.headers.Authorization,undefined);
 assert.deepEqual(JSON.parse(await fs.readFile(path.join(dir,'ryzen-ai/enabled.json'),'utf8')),['qwen3-it:4b']);
 await manager.operate('deactivate','qwen3-it:4b');assert.equal(children[0].child.exitCode,0);assert.equal(manager.status().loaded_model,'');
 assert.equal(commands.filter(c=>c[0]==='pull').length,1);
});
test('NPU health fails closed for incompatible devices and skipped checks',async t=>{
 for(const validation of [{ready:false,amd_device_found:false},{ready:true,checks_skipped:true},{ready:true,amd_device_found:true,npu_driver_ok:false}]){
  const {manager,children}=await fixture(t,{run:async()=>({code:0,out:JSON.stringify(validation)})});await manager.check();assert.equal(manager.status().compatible,false);await assert.rejects(manager.operate('download','qwen3-it:4b'),/unavailable/);assert.equal(children.length,0);
 }
});
test('NPU private HTTP management requires a key and unsupported platforms spawn nothing',async t=>{
 const {manager,commands}=await fixture(t,{platform:'darwin'});await manager.check();assert.equal(manager.status().managed,false);assert.equal(commands.length,0);
 const server=serve({token:'synthetic-key',initialized:true,status:()=>({})},0,null,null,manager);await new Promise(r=>server.once('listening',r));t.after(()=>new Promise(r=>server.close(r)));
 const url=`http://127.0.0.1:${server.address().port}/npu/status`;
 assert.equal((await fetch(url)).status,401);assert.equal((await fetch(url,{headers:{Authorization:'Bearer synthetic-key'}})).status,200);
});

test('missing Windows XRT driver libraries produce an actionable driver status',async t=>{
 const {manager,children}=await fixture(t,{run:async()=>({code:3221225781,out:''})});await manager.check();assert.equal(manager.status().state,'driver_required');assert.equal(manager.status().compatible,false);assert.equal(children.length,0);
});

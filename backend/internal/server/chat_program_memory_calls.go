package server

import (
	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
	"reflect"
	"sort"
)

// Memory bookkeeping is already owned by the host. Infer only literal,
// session-scoped read/save calls; external tools retain explicit declarations.
func chatProgramMemoryDeclarations(plan M, available []M) M {
	tree, err := parser.ParseFile(nil, "chat-memory.js", "(async function(){\n"+str(plan, "program")+"\n})", 0)
	if err != nil {
		return plan
	}
	plan = workflowClone(plan)
	declarations := workflowRecords(plan["declarations"])
	inferred := map[string]M{}
	var walk func(reflect.Value)
	walk = func(v reflect.Value) {
		if !v.IsValid() {
			return
		}
		if v.CanInterface() {
			if call, ok := v.Interface().(ast.CallExpression); ok && len(call.ArgumentList) > 0 {
				method, ok := call.Callee.(*ast.DotExpression)
				if ok && method.Identifier.Name.String() == "call" {
					receiver, ok := method.Left.(*ast.Identifier)
					literal, isLiteral := call.ArgumentList[0].(*ast.StringLiteral)
					if ok && receiver.Name.String() == "tools" && isLiteral {
						id := literal.Value.String()
						if (id == "core.chat_context.read" || id == "core.chat_context.save") && chatProgramTool(available, id) != nil {
							step := ""
							if len(call.ArgumentList) > 2 {
								if options, ok := call.ArgumentList[2].(*ast.ObjectLiteral); ok {
									for _, property := range options.Value {
										if property, ok := property.(*ast.PropertyKeyed); ok && !property.Computed {
											key := ""
											switch k := property.Key.(type) {
											case *ast.Identifier:
												key = k.Name.String()
											case *ast.StringLiteral:
												key = k.Value.String()
											}
											if value, ok := property.Value.(*ast.StringLiteral); ok && key == "step_id" {
												step = value.Value.String()
											}
										}
									}
								}
							}
							covered := false
							for _, d := range declarations {
								if step != "" && str(d, "step_id") == step || step == "" && str(d, "tool_id") == id {
									covered = true
									break
								}
							}
							if !covered {
								if step == "" {
									if id == "core.chat_context.read" {
										step = "host_memory_read"
									} else {
										step = "host_memory_save"
									}
								}
								if d := inferred[step]; d != nil {
									d["max_calls"] = num(d, "max_calls") + 1
								} else {
									inferred[step] = M{"step_id": step, "tool_id": id, "max_calls": 1, "side_effects": id == "core.chat_context.save", "require_review": false, "expected_result": "Вспомогательная работа с памятью текущего чата"}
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
				walk(v.Elem())
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				walk(v.Field(i))
			}
		case reflect.Slice, reflect.Array:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(tree))
	// Stable ordering keeps program identity and replay deterministic.
	keys := []string{}
	for id := range inferred {
		keys = append(keys, id)
	}
	sort.Strings(keys)
	for _, id := range keys {
		declarations = append(declarations, inferred[id])
	}
	plan["memory_declarations"] = keys
	plan["declarations"] = declarations
	budget := 0
	for _, d := range declarations {
		budget += int(num(d, "max_calls"))
	}
	if num(plan, "call_budget") < float64(budget) {
		plan["call_budget"] = budget
	}
	return plan
}

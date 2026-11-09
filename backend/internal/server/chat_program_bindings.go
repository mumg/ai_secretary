package server

import (
	"fmt"
	"reflect"

	"github.com/dop251/goja/ast"
	"github.com/dop251/goja/parser"
)

// Reject literal code/declaration mismatches before spending a policy request
// or starting any tools. Computed targets and dynamic receipts stay subject to
// the existing host-boundary checks; this does not infer permissions.
func chatProgramBindingProblem(plan M) string {
	tree, err := parser.ParseFile(nil, "chat-bindings.js", "(async function(){\n"+str(plan, "program")+"\n})", 0)
	if err != nil {
		return err.Error()
	}
	declarations := workflowRecords(plan["declarations"])
	problem := ""
	var walk func(reflect.Value)
	walk = func(v reflect.Value) {
		if !v.IsValid() || problem != "" {
			return
		}
		if v.CanInterface() {
			if call, ok := v.Interface().(ast.CallExpression); ok && len(call.ArgumentList) > 2 {
				method, methodOK := call.Callee.(*ast.DotExpression)
				tool, literal := call.ArgumentList[0].(*ast.StringLiteral)
				if methodOK && literal && method.Identifier.Name.String() == "call" {
					if receiver, ok := method.Left.(*ast.Identifier); ok && receiver.Name.String() == "tools" {
						step := chatProgramLiteralProperty(call.ArgumentList[2], "step_id")
						for _, d := range declarations {
							if step != "" && str(d, "step_id") == step && str(d, "tool_query") == "" && str(d, "tool_id") != tool.Value.String() {
								problem = fmt.Sprintf("Шаг %q: код вызывает %q, а declaration.tool_id=%q. Используй один и тот же фактический инструмент в коде и декларации; при отсутствии контракта объяви динамический поиск, не подставляй другой инструмент.", step, tool.Value.String(), str(d, "tool_id"))
								return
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
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				walk(v.Index(i))
			}
		}
	}
	walk(reflect.ValueOf(tree))
	return problem
}

func chatProgramLiteralProperty(expression ast.Expression, name string) string {
	object, ok := expression.(*ast.ObjectLiteral)
	if !ok {
		return ""
	}
	for _, raw := range object.Value {
		property, ok := raw.(*ast.PropertyKeyed)
		if !ok || property.Computed {
			continue
		}
		key := ""
		switch value := property.Key.(type) {
		case *ast.Identifier:
			key = value.Name.String()
		case *ast.StringLiteral:
			key = value.Value.String()
		}
		if value, ok := property.Value.(*ast.StringLiteral); ok && key == name {
			return value.Value.String()
		}
	}
	return ""
}

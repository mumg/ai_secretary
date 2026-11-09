package server

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/dop251/goja"
	"github.com/dop251/goja/ast"
)

// Check names before any external side effect. Goja otherwise permits unresolved
// globals at compile time and reports them only in the final verifier.
var chatProgramGlobalsOnce sync.Once
var chatProgramGlobals map[string]bool

func chatProgramAssertionNames(fn *ast.FunctionLiteral, expression ast.Node) error {
	chatProgramGlobalsOnce.Do(func() {
		chatProgramGlobals = map[string]bool{}
		for _, name := range goja.New().GlobalObject().GetOwnPropertyNames() {
			chatProgramGlobals[name] = true
		}
		for _, name := range []string{"input", "now", "tools", "assert", "log", "skip"} {
			chatProgramGlobals[name] = true
		}
	})
	known := map[string]bool{}
	for name := range chatProgramGlobals {
		known[name] = true
	}
	bind := func(target any) {
		chatProgramAssertionWalk(target, func(node any) bool {
			switch id := node.(type) {
			case *ast.Identifier:
				known[id.Name.String()] = true
			case ast.Identifier:
				known[id.Name.String()] = true
			}
			return true
		})
	}
	for _, decl := range fn.DeclarationList {
		for _, b := range decl.List {
			bind(b.Target)
		}
	}
	for _, statement := range fn.Body.List {
		switch s := statement.(type) {
		case *ast.LexicalDeclaration:
			for _, b := range s.List {
				bind(b.Target)
			}
		case *ast.VariableStatement:
			for _, b := range s.List {
				bind(b.Target)
			}
		case *ast.FunctionDeclaration:
			if s.Function.Name != nil {
				bind(s.Function.Name)
			}
		case *ast.ClassDeclaration:
			if s.Class.Name != nil {
				bind(s.Class.Name)
			}
		}
	}
	// Callback parameters and local declarations belong to the assertion itself.
	chatProgramAssertionWalk(expression, func(node any) bool {
		switch n := node.(type) {
		case *ast.Binding:
			bind(n.Target)
		case *ast.ParameterList:
			bind(n.Rest)
		case *ast.FunctionLiteral:
			if n.Name != nil {
				bind(n.Name)
			}
		}
		return true
	})
	var problem error
	chatProgramAssertionWalk(expression, func(node any) bool {
		if id, ok := node.(*ast.Identifier); ok && !known[id.Name.String()] && problem == nil {
			problem = fmt.Errorf("assertions reference undeclared variable %q; use a variable declared in the program's top-level scope (for example preview.status), not an implicit result", id.Name.String())
		}
		return problem == nil
	})
	return problem
}

// Property names such as preview.status are not variable references. Computed
// properties and shorthand properties are expressions and must be visited.
func chatProgramAssertionWalk(root any, visit func(any) bool) {
	var walk func(reflect.Value)
	walk = func(v reflect.Value) {
		if !v.IsValid() {
			return
		}
		if v.Kind() == reflect.Interface {
			if !v.IsNil() {
				walk(v.Elem())
			}
			return
		}
		if v.Kind() == reflect.Ptr && v.IsNil() {
			return
		}
		if v.CanInterface() {
			node := v.Interface()
			if !visit(node) {
				return
			}
			switch n := node.(type) {
			case *ast.DotExpression:
				walk(reflect.ValueOf(n.Left))
				return
			case *ast.PrivateDotExpression:
				walk(reflect.ValueOf(n.Left))
				return
			case *ast.PropertyKeyed:
				if n.Computed {
					walk(reflect.ValueOf(n.Key))
				}
				walk(reflect.ValueOf(n.Value))
				return
			}
		}
		switch v.Kind() {
		case reflect.Ptr:
			walk(v.Elem())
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
	walk(reflect.ValueOf(root))
}

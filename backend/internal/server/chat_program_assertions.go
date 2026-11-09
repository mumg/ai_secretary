package server

import (
	"fmt"
	"reflect"
	"strings"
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
			name := id.Name.String()
			if owner := chatProgramNestedOwner(fn, name); owner != "" {
				problem = fmt.Errorf("assertions reference %q, which is declared inside function %s, not at the program's top level. The program is already the body of an async function: write its statements at top level without a wrapper function such as async function main()", name, owner)
			} else {
				problem = fmt.Errorf("assertions reference undeclared variable %q; use a variable declared in the program's top-level scope (for example preview.status), not an implicit result", name)
			}
		}
		return problem == nil
	})
	return problem
}

// The name of a top-level function whose body declares name, or "".
func chatProgramNestedOwner(fn *ast.FunctionLiteral, name string) string {
	for _, statement := range fn.Body.List {
		declaration, ok := statement.(*ast.FunctionDeclaration)
		if !ok || declaration.Function == nil {
			continue
		}
		found := false
		chatProgramAssertionWalk(declaration.Function.Body, func(node any) bool {
			if b, ok := node.(*ast.Binding); ok {
				chatProgramAssertionWalk(b.Target, func(target any) bool {
					if id, ok := target.(*ast.Identifier); ok && id.Name.String() == name {
						found = true
					}
					return !found
				})
			}
			return !found
		})
		if found {
			if declaration.Function.Name != nil {
				return declaration.Function.Name.Name.String() + "()"
			}
			return "(anonymous)"
		}
	}
	return ""
}

// A body made only of function declarations runs nothing: the model wrapped
// the program in a function it never calls.
func chatProgramUncalledWrapper(fn *ast.FunctionLiteral) error {
	names := []string{}
	for _, statement := range fn.Body.List {
		switch s := statement.(type) {
		case *ast.FunctionDeclaration:
			if s.Function != nil && s.Function.Name != nil {
				names = append(names, s.Function.Name.Name.String()+"()")
			}
		case *ast.EmptyStatement:
		default:
			return nil
		}
	}
	if len(names) == 0 {
		return nil
	}
	return fmt.Errorf("program only declares %s and never calls it, so nothing would run. The program is already the body of an async function: write its statements at top level without a wrapper function", strings.Join(names, ", "))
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

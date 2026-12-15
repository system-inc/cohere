package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// libraryFunction names the default library's function a callee is, as `ObjectConstructor.create` or
// `Reflect.construct`, its owner's name and its own, and "" for anything else. The checker resolves the callee's
// property, so `Object.create`, `globalThis.Object.create` and `Object['create']` are one function, and a
// property of the program's own object named `create` is none. program is read for its default library.
//
// The callee's name is read first, and only a name in names, the ones the rule asks about, reaches the checker:
// every call in the file comes through here, and resolving each callee's symbol costs a rule more than the rest of
// it together. The gate is exact, since the checker resolves a property only by a name written as text, and a key
// held in a binding resolves to the binding, which no library function is.
func libraryFunction(
	typeChecker *checker.Checker,
	program rule.Program,
	written *ast.Node,
	names []string,
) string {
	callee := ast.SkipParentheses(written)
	var name *ast.Node
	switch callee.Kind {
	case ast.KindPropertyAccessExpression:
		name = callee.Name()
	case ast.KindElementAccessExpression:
		name = callee.AsElementAccessExpression().ArgumentExpression
	default:
		return ""
	}
	switch name.Kind {
	case ast.KindIdentifier, ast.KindStringLiteral, ast.KindNoSubstitutionTemplateLiteral:
		if !slices.Contains(names, name.Text()) {
			return ""
		}
	default:
		return ""
	}
	symbol := typeChecker.GetSymbolAtLocation(name)
	if symbol == nil ||
		symbol.Parent() == nil ||
		!rule.IsSymbolFromDefaultLibrary(program, symbol) {
		return ""
	}
	return symbol.Parent().Name() + "." + symbol.Name()
}

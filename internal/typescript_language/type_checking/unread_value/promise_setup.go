package unread_value

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// IsPromiseSetup is whether function is what a `new Promise` runs, whose value the language itself throws away: written
// as the first argument of a `new` on an identifier spelled `Promise` that resolves to the global.
//
// The first-argument test is what keeps `new Promise(foo, (resolve, reject) => 1)` clean, and the identifier test is
// what keeps `new Promise.foo(...)` and `new foo.Promise(...)` clean, since neither callee is an identifier at all.
func IsPromiseSetup(ruleContext rule.Context, function *ast.Node) bool {
	parent := function.Parent
	if parent == nil || parent.Kind != ast.KindNewExpression {
		return false
	}
	// `new Promise` with no argument list at all has no arguments to index.
	if arguments := parent.Arguments(); len(arguments) == 0 || arguments[0] != function {
		return false
	}
	callee := parent.Expression()
	return callee != nil && ast.IsIdentifier(callee) && callee.Text() == "Promise" &&
		rule.IsFirstDeclaredInDeclarationFile(ruleContext.TypeChecker.GetSymbolAtLocation(callee))
}

// Settles is whether expression calls the `resolve` or `reject` that setup is given, `return resolve(value)` being the
// usual early way out. Of `failed ? reject(error) : resolve(value)` both have to.
func Settles(ruleContext rule.Context, setup *ast.Node, expression *ast.Node) bool {
	settling := ast.SkipParentheses(expression)
	if ast.IsConditionalExpression(settling) {
		conditional := settling.AsConditionalExpression()
		return Settles(ruleContext, setup, conditional.WhenTrue) && Settles(ruleContext, setup, conditional.WhenFalse)
	}
	if !ast.IsCallExpression(settling) || !ast.IsIdentifier(settling.Expression()) {
		return false
	}
	for index, parameter := range setup.Parameters() {
		if index < 2 && isParameterRead(ruleContext, parameter, settling.Expression()) {
			return true
		}
	}
	return false
}

// HandsOnResolve is whether setup calls the `resolve` it is given or hands it on, so the promise can finish: as an
// argument, or kept in a variable, a property or a list. A mention is not enough, since `setTimeout(() => resolve, 10)`
// never calls it. A first parameter whose name begins with an underscore is left out on purpose, as in a timeout that
// only rejects, and then it is `reject` that has to be handed on.
func HandsOnResolve(ruleContext rule.Context, setup *ast.Node) bool {
	parameters := setup.Parameters()
	if len(parameters) > 1 && ast.IsIdentifier(parameters[0].Name()) &&
		strings.HasPrefix(parameters[0].Name().Text(), "_") {
		parameters = parameters[1:]
	}
	if len(parameters) == 0 || setup.Body() == nil {
		return false
	}
	var finds func(node *ast.Node) bool
	finds = func(node *ast.Node) bool {
		return isParameterRead(ruleContext, parameters[0], node) && isHandedOn(node) || node.ForEachChild(finds)
	}
	return finds(setup.Body())
}

func isParameterRead(ruleContext rule.Context, parameter *ast.Node, node *ast.Node) bool {
	return ast.IsIdentifier(node) && ast.IsIdentifier(parameter.Name()) &&
		node.Text() == parameter.Name().Text() &&
		reference.ReadSymbol(ruleContext.TypeChecker, node) == parameter.Symbol()
}

// isHandedOn is whether value is called where it stands, or given to something that can call it.
func isHandedOn(value *ast.Node) bool {
	parent := value.Parent
	switch parent.Kind {
	case ast.KindCallExpression, ast.KindNewExpression, ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment,
		ast.KindArrayLiteralExpression, ast.KindVariableDeclaration, ast.KindJsxExpression:
		return true
	case ast.KindPropertyAccessExpression:
		// `resolve.bind(undefined, 'a')` is another `resolve`.
		return parent.Name().Text() == "bind" && ast.IsCallExpression(parent.Parent) && isHandedOn(parent.Parent)
	case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindNonNullExpression:
		return isHandedOn(parent)
	case ast.KindConditionalExpression:
		return parent.AsConditionalExpression().Condition != value && isHandedOn(parent)
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		if ast.IsAssignmentOperator(binary.OperatorToken.Kind) {
			return binary.Right == value
		}
		return ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) && isHandedOn(parent)
	}
	return false
}

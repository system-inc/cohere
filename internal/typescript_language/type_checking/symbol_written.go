package type_checking

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// valueKeepers are the wrappers TypeScript lets stand around the target of a write and erases: parentheses, `as`,
// `<T>`, `satisfies` and `!`.
const valueKeepers = ast.OEKParentheses | ast.OEKAssertions

// IsWriteTarget reports whether an expression is written where it stands: assigned, destructured into, incremented, or
// bound by a loop. It is ast.IsAssignmentTarget past every wrapper around the expression that TypeScript erases, since
// `(value as unknown) = other` writes value when it runs. The compiler's own answer stops at a cast, and so does what
// it counts as assigned when it narrows, so code the checker says is a string may hold anything after such a write.
//
// A cast around a whole pattern, `([value] as unknown[]) = other`, is refused by TypeScript (TS2364), so it isn't
// followed, and a rule asking whether an array or an object literal is a pattern asks ast.IsAssignmentTarget itself.
func IsWriteTarget(expression *ast.Node) bool {
	return WriteOf(expression) != nil
}

// WriteOf is what writes an expression where it stands (IsWriteTarget), the assignment, the increment or the loop, and
// nil where nothing does. It is ast.GetAssignmentTarget past the same wrappers.
func WriteOf(expression *ast.Node) *ast.Node {
	target := expression
	for ast.IsOuterExpression(target.Parent, valueKeepers) {
		target = target.Parent
	}
	return ast.GetAssignmentTarget(target)
}

// AssignedValue is the value a plain `=` gives target, a name or a member written to, through a cast or not, and nil
// for every other write: a destructuring, a compound or logical assignment, `++`, or a loop's head. An `=` that is
// itself written stands in a pattern, `[value = fallback] = list`, where it gives a default the list may override.
func AssignedValue(target *ast.Node) *ast.Node {
	assignment := WriteOf(target)
	if assignment == nil || assignment.Kind != ast.KindBinaryExpression || IsWriteTarget(assignment) {
		return nil
	}
	binary := assignment.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken ||
		ast.SkipOuterExpressions(binary.Left, valueKeepers) != target {
		return nil
	}
	return binary.Right
}

// SymbolWrittenUnder reports whether anything under node writes symbol's binding: an assignment of any kind to a name
// that resolves to it, through a cast or not (IsWriteTarget), a destructuring one among them, an increment, or a loop
// binding it.
//
// A shorthand property's name in a destructuring write, `({ isLiteral } = other)` or with a default,
// `({ isLiteral = fallback } = other)`, is the property's to the checker, so GetSymbolAtLocation names the property and
// never the binding it writes. There the written binding is read as the shorthand's value symbol. Every rule asking
// whether a binding is written asks here, so neither case can be missed by one copy and not another.
//
// A nil symbol, a binding the checker couldn't name, is answered as written. A caller asks in order to trust that a
// binding holds what it was given, and a binding it can't name gives it nothing to trust, so the answer fails closed
// rather than reading as never written.
func SymbolWrittenUnder(typeChecker *checker.Checker, node *ast.Node, symbol *ast.Symbol) bool {
	if symbol == nil {
		return true
	}
	written := false
	var visit ast.Visitor
	visit = func(current *ast.Node) bool {
		if written {
			return true
		}
		if current.Kind == ast.KindIdentifier && IsWriteTarget(current) {
			named := typeChecker.GetSymbolAtLocation(current)
			if parent := current.Parent; parent != nil && parent.Kind == ast.KindShorthandPropertyAssignment {
				named = typeChecker.GetShorthandAssignmentValueSymbol(parent)
			}
			if named == symbol {
				written = true
				return true
			}
		}
		return current.ForEachChild(visit)
	}
	node.ForEachChild(visit)
	return written
}

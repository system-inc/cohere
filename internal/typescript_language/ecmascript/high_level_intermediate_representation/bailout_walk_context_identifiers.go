// Upstream's `FindContextIdentifiers`, exactly, for the two `Todo`s that read it.
//
// `context_identifiers.go` answers the same question for cohere's lowering, and differs from upstream
// on purpose there: it counts a write or a read anywhere inside a closure, where upstream counts only
// one that reaches a binding declared outside that closure. The difference decides a bailout. In
// `const f = () => { let i = 0; i++; }` cohere's lowering calls `i` shared with a closure, and
// upstream calls it the closure's own local and compiles the component. So the bailout check carries
// its own copy of the rule as upstream states it, and the lowering keeps the one its passes were
// measured against.
package high_level_intermediate_representation

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
)

// upstreamContextUsage is `IdentifierInfo` in `FindContextIdentifiers.ts`.
type upstreamContextUsage struct {
	reassigned                bool
	reassignedByInnerFunction bool
	referencedByInnerFunction bool
}

// findUpstreamContextIdentifiers fills walk.context with the bindings upstream lowers as context
// variables, or returns the `Todo` upstream throws while looking.
//
// Upstream traverses the compiled function's descendants, so the function itself is not on the
// stack of enclosing functions and a write in its own body is not a write "by an inner function".
// The stack holds the four kinds Babel's visitor pushes: function declarations, function
// expressions, arrows, and object methods, which in TypeScript's tree are a method or an accessor
// inside an object literal. A class method is not pushed, as Babel's `ClassMethod` is not.
//
// A binding counts for an inner function only when it is declared outside that function:
// `currentFn.scope.parent.getBinding(name)` names the binding seen from just outside it, and the
// identifier's own binding is that one exactly when the closure did not declare it.
func (walk *bailoutWalk) findUpstreamContextIdentifiers() *CompilerBailout {
	usage := map[*ast.Symbol]*upstreamContextUsage{}
	entry := func(symbol *ast.Symbol) *upstreamContextUsage {
		if symbol == nil {
			return nil
		}
		if existing, found := usage[symbol]; found {
			return existing
		}
		fresh := &upstreamContextUsage{}
		usage[symbol] = fresh
		return fresh
	}

	var functions []*ast.Node
	var thrown *CompilerBailout

	var handleAssignment func(target *ast.Node)
	handleAssignment = func(target *ast.Node) {
		if thrown != nil || target == nil {
			return
		}
		unwrapped := ast.SkipParentheses(target)
		switch unwrapped.Kind {
		case ast.KindIdentifier:
			symbol := symbolAt(walk.typeChecker, unwrapped)
			usageOfTarget := entry(symbol)
			if usageOfTarget == nil {
				return
			}
			usageOfTarget.reassigned = true
			if len(functions) > 0 && !declaredWithin(symbol, functions[len(functions)-1]) {
				usageOfTarget.reassignedByInnerFunction = true
			}
		case ast.KindArrayLiteralExpression:
			for _, element := range unwrapped.AsArrayLiteralExpression().Elements.Nodes {
				handleAssignment(patternElementTarget(element))
			}
		case ast.KindObjectLiteralExpression:
			for _, property := range unwrapped.AsObjectLiteralExpression().Properties.Nodes {
				handleAssignment(patternPropertyTarget(property))
			}
		case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
			// A write through a property is a mutation, not a reassignment of a binding.
		default:
			thrown = &CompilerBailout{
				Category: CompilerBailoutCategoryTodo,
				Stage:    CompilerStageLowering,
				Reason: "[FindContextIdentifiers] Cannot handle Object destructuring assignment target " +
					babelType(unwrapped),
				Range: tokenRange(walk.sourceFile, unwrapped),
			}
		}
	}

	var visit func(node *ast.Node)
	visit = func(node *ast.Node) {
		if thrown != nil || node == nil {
			return
		}
		pushed := isUpstreamInnerFunction(node)
		if pushed {
			functions = append(functions, node)
		}
		switch node.Kind {
		case ast.KindBinaryExpression:
			expression := node.AsBinaryExpression()
			if ast.IsAssignmentOperator(expression.OperatorToken.Kind) {
				handleAssignment(expression.Left)
			}
		case ast.KindPrefixUnaryExpression:
			expression := node.AsPrefixUnaryExpression()
			if expression.Operator == ast.KindPlusPlusToken || expression.Operator == ast.KindMinusMinusToken {
				handleAssignment(expression.Operand)
			}
		case ast.KindPostfixUnaryExpression:
			handleAssignment(node.AsPostfixUnaryExpression().Operand)
		case ast.KindIdentifier:
			// Babel's `Identifier` visitor never sees a JSX tag, which is a `JSXIdentifier` there.
			if len(functions) > 0 && !isInJsxTagName(node) && !ast.IsPartOfTypeNode(node) {
				symbol := symbolAt(walk.typeChecker, node)
				if usageOfReference := entry(symbol); usageOfReference != nil &&
					!declaredWithin(symbol, functions[len(functions)-1]) {
					usageOfReference.referencedByInnerFunction = true
				}
			}
		}
		node.ForEachChild(func(child *ast.Node) bool {
			visit(child)
			return thrown != nil
		})
		if pushed {
			functions = functions[:len(functions)-1]
		}
	}
	walk.root.ForEachChild(func(child *ast.Node) bool {
		visit(child)
		return thrown != nil
	})
	if thrown != nil {
		return thrown
	}

	for symbol, usageOfSymbol := range usage {
		if usageOfSymbol.reassignedByInnerFunction ||
			(usageOfSymbol.reassigned && usageOfSymbol.referencedByInnerFunction) {
			walk.context[symbol] = true
		}
	}
	return nil
}

// isUpstreamInnerFunction reports whether Babel's visitor in `FindContextIdentifiers` pushes this node
// as a function scope.
func isUpstreamInnerFunction(node *ast.Node) bool {
	switch node.Kind {
	case ast.KindFunctionDeclaration, ast.KindFunctionExpression, ast.KindArrowFunction:
		return true
	case ast.KindMethodDeclaration, ast.KindGetAccessor, ast.KindSetAccessor:
		return node.Parent != nil && node.Parent.Kind == ast.KindObjectLiteralExpression
	}
	return false
}

// isInJsxTagName reports whether an identifier is part of a JSX tag, `Foo` in `<Foo>` or `<Foo.Bar>`.
func isInJsxTagName(node *ast.Node) bool {
	for current := node; current != nil && current.Parent != nil; current = current.Parent {
		switch current.Parent.Kind {
		case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement, ast.KindJsxClosingElement:
			return current.Parent.TagName() == current
		case ast.KindPropertyAccessExpression:
			continue
		}
		return false
	}
	return false
}

// patternElementTarget is what an element of an array assignment pattern writes: the target inside a
// rest or behind a default.
func patternElementTarget(element *ast.Node) *ast.Node {
	switch element.Kind {
	case ast.KindOmittedExpression:
		return nil
	case ast.KindSpreadElement:
		return element.AsSpreadElement().Expression
	case ast.KindBinaryExpression:
		if expression := element.AsBinaryExpression(); expression.OperatorToken.Kind == ast.KindEqualsToken {
			return expression.Left
		}
	}
	return element
}

// patternPropertyTarget is what a property of an object assignment pattern writes.
func patternPropertyTarget(property *ast.Node) *ast.Node {
	switch property.Kind {
	case ast.KindPropertyAssignment:
		return patternElementTarget(property.AsPropertyAssignment().Initializer)
	case ast.KindShorthandPropertyAssignment:
		return property.Name()
	case ast.KindSpreadAssignment:
		return property.AsSpreadAssignment().Expression
	}
	return nil
}

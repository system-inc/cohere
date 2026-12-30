package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
)

// declaredPart is something in a generic call that is no literal and says what a type parameter is: its type, and the
// type the signature declares where it stands.
type declaredPart struct {
	// node is the expression whose type source is, nil for an annotation, whose type is known at once.
	node            *ast.Node
	source          *checker.Type
	target          *checker.Type
	priority        checker.InferencePriority
	isContravariant bool
	// isElement is whether node is one of a list that is typed as a whole, so its type is a list of node's.
	isElement bool
}

// declaredParts gathers the parts of one call. Where each stands is asked with its argument held to the type the
// signature writes, and its own type only after, so the checker never types it by a type parameter.
type declaredParts struct {
	typeChecker *checker.Checker
	// nothing is the type the checker infers nothing from, which a plain never isn't.
	nothing *checker.Type
	found   []declaredPart
}

// add walks an expression to the parts in it: into a literal, one written `as const`, a list, a condition, a fallback
// and a function, none of which is one, and no further than anything else, which is.
func (parts *declaredParts) add(node *ast.Node) {
	switch node.Kind {
	case ast.KindParenthesizedExpression:
		parts.add(node.Expression())
		return
	case ast.KindConditionalExpression:
		parts.add(node.AsConditionalExpression().WhenTrue)
		parts.add(node.AsConditionalExpression().WhenFalse)
		return
	case ast.KindBinaryExpression:
		sides := node.AsBinaryExpression()
		operator := sides.OperatorToken.Kind
		if operator == ast.KindQuestionQuestionToken || operator == ast.KindBarBarToken {
			parts.add(sides.Left)
			parts.add(sides.Right)
			return
		}
	case ast.KindAsExpression, ast.KindTypeAssertionExpression:
		// `as const` says how a literal is read and declares none of its keys.
		if ast.IsConstAssertion(node) {
			parts.add(node.Expression())
			return
		}
	case ast.KindArrayLiteralExpression:
		parts.addList(node)
		return
	case ast.KindObjectLiteralExpression, ast.KindJsxAttributes:
		for _, property := range node.Properties() {
			parts.addProperty(property)
		}
		return
	case ast.KindArrowFunction, ast.KindFunctionExpression:
		parts.addFunction(node, parts.typeChecker.GetContextualType(node, checker.ContextFlagsNone))
		return
	}
	parts.addWhole(node, node)
}

// addWhole adds node as a part standing where place does, unless nothing is declared there.
func (parts *declaredParts) addWhole(node *ast.Node, place *ast.Node) {
	if target := parts.typeChecker.GetContextualType(place, checker.ContextFlagsNone); target != nil {
		parts.found = append(parts.found, declaredPart{node: node, target: target})
	}
}

// addList adds what a list holds. Where nothing says what one element is, the list is typed as a whole, and each
// element says what a list of its kind would.
func (parts *declaredParts) addList(list *ast.Node) {
	whole := parts.typeChecker.GetContextualType(list, checker.ContextFlagsNone)
	for _, element := range list.Elements() {
		switch {
		case element.Kind == ast.KindSpreadElement:
			parts.addWhole(element.Expression(), list)
		case whole != nil && parts.typeChecker.GetContextualType(element, checker.ContextFlagsNone) == nil:
			parts.found = append(parts.found, declaredPart{node: element, target: whole, isElement: true})
		default:
			parts.add(element)
		}
	}
}

// addProperty adds what a member of an object literal, or a JSX attribute, holds. What a literal spreads is no part,
// since a key written over a spread is chosen there, in a call or in none.
func (parts *declaredParts) addProperty(property *ast.Node) {
	switch property.Kind {
	case ast.KindPropertyAssignment:
		parts.add(property.Initializer())
	case ast.KindJsxAttribute:
		if value := property.Initializer(); value != nil && value.Kind == ast.KindJsxExpression {
			parts.addInBraces(value)
		}
	case ast.KindShorthandPropertyAssignment:
		parts.addWhole(property.Name(), property.Name())
	case ast.KindMethodDeclaration:
		parts.addFunction(property, parts.typeChecker.GetContextualTypeForObjectLiteralElement(
			property, checker.ContextFlagsNone,
		))
	}
}

// addInBraces adds what JSX's braces hold, which may be nothing but a comment.
func (parts *declaredParts) addInBraces(braces *ast.Node) {
	if braces.Expression() != nil {
		parts.add(braces.Expression())
	}
}

// addFunction adds what a function that stands where wanted is declared says: its parameters' annotations, and what it
// returns, by its annotation or by each return and yield. Where wanted is a type parameter, the function's own type
// says it whole.
func (parts *declaredParts) addFunction(function *ast.Node, wanted *checker.Type) {
	if wanted != nil && wanted.Flags()&checker.TypeFlagsTypeParameter != 0 {
		parts.found = append(parts.found, declaredPart{source: parts.typeAsAnnotated(function), target: wanted})
		return
	}
	if wanted != nil {
		signatures := parts.typeChecker.GetSignaturesOfType(
			parts.typeChecker.GetNonNullableType(wanted), checker.SignatureKindCall,
		)
		if len(signatures) == 1 {
			parts.addAnnotations(function, signatures[0])
		}
	}
	if function.Body() == nil || function.Type() != nil {
		return
	}
	if function.Body().Kind != ast.KindBlock {
		parts.add(function.Body())
		return
	}
	// The walk stops at a function inside. What that returns is typed by the function itself or by a call of its own,
	// so it says nothing here, and reading it at each level around would double the work with every call in a call.
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		if (node.Kind == ast.KindReturnStatement || node.Kind == ast.KindYieldExpression) && node.Expression() != nil {
			parts.add(node.Expression())
		}
		return !ast.IsFunctionLike(node) && node.ForEachChild(visit)
	}
	function.Body().ForEachChild(visit)
}

// addAnnotations adds what a function annotates of the signature wanted of it.
func (parts *declaredParts) addAnnotations(function *ast.Node, wanted *checker.Signature) {
	for index, parameter := range function.Parameters() {
		if parameter.Type() != nil {
			parts.found = append(parts.found, declaredPart{
				source:          checker.CheckerGetTypeFromTypeNode(parts.typeChecker, parameter.Type()),
				target:          parts.typeChecker.GetTypeAtPosition(wanted, index),
				isContravariant: true,
			})
		}
	}
	if function.Type() != nil {
		parts.found = append(parts.found, declaredPart{
			source: checker.CheckerGetTypeFromTypeNode(parts.typeChecker, function.Type()),
			target: checker.CheckerGetReturnTypeOfSignature(parts.typeChecker, wanted),
		})
	}
}

// typeAsAnnotated is a function's type as far as it's written: its parameters, and what it returns only where that is
// annotated, since a literal it returns declares nothing.
func (parts *declaredParts) typeAsAnnotated(function *ast.Node) *checker.Type {
	returned := parts.nothing
	if function.Type() != nil {
		returned = checker.CheckerGetTypeFromTypeNode(parts.typeChecker, function.Type())
	}
	var parameters []*ast.Symbol
	for _, parameter := range function.Parameters() {
		parameters = append(parameters, parameter.Symbol())
	}
	return checker.CheckerGetOrCreateTypeFromSignature(parts.typeChecker, checker.CheckerNewSignature(
		parts.typeChecker, checker.SignatureFlagsNone, function, nil, nil, parameters, returned, nil, len(parameters),
	))
}

// isHandedALiteral reports a call with an object literal anywhere in what it is handed.
func isHandedALiteral(call *ast.Node) bool {
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		return node.Kind == ast.KindObjectLiteralExpression || node.ForEachChild(visit)
	}
	for _, argument := range call.Arguments() {
		if visit(argument) {
			return true
		}
	}
	return false
}

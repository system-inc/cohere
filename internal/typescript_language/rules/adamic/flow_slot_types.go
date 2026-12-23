package adamic

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/flow"
)

// flowSlotTypes is a slot's type two ways: filled, as the call or element it belongs to fills it in, nil for a slot
// that is none, and declared, as the called function declares it, its type parameters still in place, nil when no
// function's declaration gives the slot.
//
// writer is the declaration that writes the slot's type, a called function or a property, nil where the slot's own file
// writes it.
type flowSlotTypes struct {
	filled   *checker.Type
	declared *checker.Type
	writer   *ast.Node
}

// property is the slot of the property name of a value going into slot, by the property's own type. Where an index
// signature gives it, that is a slot only when its type is `unknown`, `any` or `object`, which a value is read back out
// of by a narrowing.
func (slot flowSlotTypes) property(typeChecker *checker.Checker, name string) flowSlotTypes {
	propertySlot := flowSlotTypes{writer: slot.writer}
	typeOf := func(holder *checker.Type) *checker.Type {
		if holder == nil {
			return nil
		}
		if property := typeChecker.GetPropertyOfType(holder, name); property != nil {
			if declarations := property.Declarations(); len(declarations) != 0 {
				propertySlot.writer = declarations[0]
			}
			return typeChecker.GetTypeOfSymbol(property)
		}
		for _, index := range typeChecker.GetIndexInfosOfType(holder) {
			if index.ValueType().Flags()&(checker.TypeFlagsAnyOrUnknown|checker.TypeFlagsNonPrimitive) != 0 {
				return index.ValueType()
			}
		}
		return nil
	}
	propertySlot.declared = typeOf(slot.declared)
	propertySlot.filled = typeOf(slot.filled)
	return propertySlot
}

// flowSlot is whether node is an expression written where a value goes into a slot with a type: an argument, a
// return or an arrow's expression body, a yield's operand, an initializer, an assignment's right side, an object
// literal's field or shorthand field, an array literal's element, a spread's operand, `satisfies`'s operand, a JSX
// attribute's value or spread, what a `throw` throws, or the operand of a cast to `unknown`, `object` or `{}`, the one
// cast no rule refuses (isWideningCast). A destructuring target is no value.
func flowSlot(node *ast.Node) bool {
	parent := node.Parent
	if parent == nil || !ast.IsExpression(node) {
		return false
	}
	// A function or class written in place is no value a class's instance can be, and asking its type before its
	// context is read fixes its parameters' types.
	switch node.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindClassExpression:
		return false
	}
	switch parent.Kind {
	case ast.KindCallExpression, ast.KindNewExpression:
		return slices.Contains(parent.Arguments(), node)
	case ast.KindReturnStatement, ast.KindYieldExpression, ast.KindSatisfiesExpression, ast.KindJsxExpression,
		ast.KindJsxSpreadAttribute, ast.KindThrowStatement:
		return true
	case ast.KindAsExpression, ast.KindTypeAssertionExpression:
		return isWideningCast(parent)
	case ast.KindSpreadAssignment, ast.KindSpreadElement, ast.KindArrayLiteralExpression:
		return !flow.IsDestructuringTarget(node)
	case ast.KindArrowFunction:
		return parent.Body() == node
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertyDeclaration, ast.KindBindingElement:
		return parent.Initializer() == node
	case ast.KindPropertyAssignment:
		return parent.Initializer() == node && !flow.IsDestructuringTarget(parent.Parent)
	case ast.KindShorthandPropertyAssignment:
		return parent.Name() == node && !flow.IsDestructuringTarget(parent.Parent)
	case ast.KindBinaryExpression:
		binary := parent.AsBinaryExpression()
		switch binary.OperatorToken.Kind {
		case ast.KindEqualsToken, ast.KindQuestionQuestionEqualsToken, ast.KindBarBarEqualsToken,
			ast.KindAmpersandAmpersandEqualsToken:
			return binary.Right == node
		}
	}
	return false
}

// isInferredSlot is whether node's value gives the slot it goes into its type: a variable's or a field's with none
// written, or the result of a function with none written.
func isInferredSlot(node *ast.Node) bool {
	switch parent := node.Parent; parent.Kind {
	case ast.KindVariableDeclaration, ast.KindPropertyDeclaration, ast.KindArrowFunction:
		return parent.Type() == nil
	case ast.KindReturnStatement:
		function := ast.GetContainingFunction(parent)
		return function != nil && function.Type() == nil
	}
	return false
}

// isWideningCast is whether a cast is to `unknown`, `object` or `{}`, as it is written, and stands by itself. One cast
// again, `held as unknown as Style`, only takes the value past the check, and is refused by the rules on casts.
func isWideningCast(cast *ast.Node) bool {
	switch written := cast.Type(); written.Kind {
	case ast.KindUnknownKeyword, ast.KindObjectKeyword:
	case ast.KindTypeLiteral:
		if len(written.Members()) != 0 {
			return false
		}
	default:
		return false
	}
	holder := cast.Parent
	for holder != nil && holder.Kind == ast.KindParenthesizedExpression {
		holder = holder.Parent
	}
	return holder == nil || holder.Kind != ast.KindAsExpression && holder.Kind != ast.KindTypeAssertionExpression
}

// flowParameterSlot is the slot of a signature's parameter at position: filled in as the call resolved it, and as the
// function's own declaration writes it.
func flowParameterSlot(typeChecker *checker.Checker, signature *checker.Signature, position int) flowSlotTypes {
	slot := flowSlotTypes{filled: typeChecker.GetTypeAtPosition(signature, position), writer: signature.Declaration()}
	if declaration := signature.Declaration(); ast.IsFunctionLike(declaration) {
		if declared := checker.CheckerGetSignatureFromDeclaration(typeChecker, declaration); declared != nil &&
			declared != signature {
			slot.declared = typeChecker.GetTypeAtPosition(declared, position)
		}
	}
	return slot
}

/*
 * flowSlotOf is the type of the slot a slot's value goes into, read from what declares it, never from the checker's
 * contextual type: asked of an argument or a JSX attribute out of the checker's own order, a contextual type fixed
 * types that other rules then read differently, run to run, as a house's census showed and no fixture has yet
 * reproduced (TestTheFlowIndexLeavesTheTypeVerdictClean). So the slot is read where it is declared: an argument's
 * parameter in the call's resolved signature, a JSX attribute's prop in the element's, an annotated variable's,
 * parameter's or field's type, an annotated function's return type, an assignment target's type, `satisfies`'s type,
 * and an object or array literal's member through the slot the literal itself goes into, to flowTypeDepth. Any other
 * slot, an unannotated callback's return say, is none, and carries no road.
 */
func flowSlotOf(typeChecker *checker.Checker, node *ast.Node, depth int) flowSlotTypes {
	parent := node.Parent
	if parent == nil || depth > flowTypeDepth {
		return flowSlotTypes{}
	}
	switch parent.Kind {
	case ast.KindParenthesizedExpression:
		return flowSlotOf(typeChecker, parent, depth+1)
	case ast.KindCallExpression, ast.KindNewExpression:
		position := slices.Index(parent.Arguments(), node)
		signature := typeChecker.GetResolvedSignature(parent)
		if position < 0 || signature == nil {
			return flowSlotTypes{}
		}
		return flowParameterSlot(typeChecker, signature, position)
	case ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertyDeclaration:
		if parent.Initializer() != node || parent.Type() == nil {
			return flowSlotTypes{}
		}
		return flowSlotTypes{filled: checker.CheckerGetTypeFromTypeNode(typeChecker, parent.Type())}
	case ast.KindReturnStatement, ast.KindArrowFunction:
		function := parent
		if parent.Kind == ast.KindReturnStatement {
			function = ast.GetContainingFunction(parent)
		}
		if function == nil || function.Type() == nil {
			return flowSlotTypes{}
		}
		return flowSlotTypes{filled: checker.CheckerGetTypeFromTypeNode(typeChecker, function.Type())}
	case ast.KindBinaryExpression:
		return flowSlotTypes{filled: typeChecker.GetTypeAtLocation(parent.AsBinaryExpression().Left)}
	case ast.KindSatisfiesExpression, ast.KindAsExpression, ast.KindTypeAssertionExpression:
		return flowSlotTypes{filled: checker.CheckerGetTypeFromTypeNode(typeChecker, parent.Type())}
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		// A key that isn't written out names no property, and may still be an index signature's.
		key := ast.GetPropertyNameForPropertyNameNode(parent.Name())
		return flowSlotOf(typeChecker, parent.Parent, depth+1).property(typeChecker, key)
	case ast.KindSpreadAssignment, ast.KindArrayLiteralExpression:
		// A spread's value and an array's element go into the literal's own slot, read whole: an array's slot is named
		// by its element type (flowTypeNames.keysOf).
		literal := parent
		if parent.Kind == ast.KindSpreadAssignment {
			literal = parent.Parent
		}
		return flowSlotOf(typeChecker, literal, depth+1)
	case ast.KindJsxExpression, ast.KindJsxSpreadAttribute:
		return flowJsxSlotOf(typeChecker, parent)
	}
	return flowSlotTypes{}
}

// flowJsxSlotOf is the slot a JSX attribute's value or spread goes into: the element's props, for a value the prop its
// attribute names.
func flowJsxSlotOf(typeChecker *checker.Checker, holder *ast.Node) flowSlotTypes {
	attribute := holder
	if holder.Kind == ast.KindJsxExpression {
		attribute = holder.Parent
		if attribute == nil || attribute.Kind != ast.KindJsxAttribute {
			return flowSlotTypes{}
		}
	}
	properties := flowJsxProperties(typeChecker, attribute)
	if attribute.Kind == ast.KindJsxSpreadAttribute {
		return properties
	}
	name := attribute.Name()
	if name == nil || name.Kind != ast.KindIdentifier {
		return flowSlotTypes{}
	}
	return properties.property(typeChecker, name.Text())
}

// flowJsxProperties is the slot of the props of the element a JSX attribute or spread is written on, the first
// parameter of its resolved signature.
func flowJsxProperties(typeChecker *checker.Checker, attribute *ast.Node) flowSlotTypes {
	if attribute.Parent == nil || attribute.Parent.Parent == nil {
		return flowSlotTypes{}
	}
	signature := typeChecker.GetResolvedSignature(attribute.Parent.Parent)
	if signature == nil || len(signature.Parameters()) == 0 {
		return flowSlotTypes{}
	}
	return flowParameterSlot(typeChecker, signature, 0)
}

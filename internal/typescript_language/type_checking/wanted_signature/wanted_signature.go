// Package wanted_signature answers what a place wants of the function that stands there, by what somebody wrote and
// nothing else (#90sahcq).
//
// TypeScript's own answer, the contextual type, isn't always written anywhere. In `call(() => (flag ? mine : theirs))`
// it's worked out from the functions themselves. Where two of them could stand for each other, TypeScript keeps the one
// declared first, so moving a declaration, or adding a file that nothing imports, changes the answer. Here the place is
// followed outwards from the function to the first of two things that say what it wants:
//
//   - a written type: a variable's, a field's, a parameter's, a return's, an `as`, or what is assigned to;
//   - a call, a `new` or a JSX element, whose declaration says what it takes there.
//
// Whatever is written further out than a call says nothing of what is inside it: `const step: Step = keep(mine)` hands
// `mine` to keep. A `satisfies` checks a function and hands it nowhere, so it's asked only where nothing further out
// answers.
//
// The answer is empty wherever none of this is seen, so a rule that goes quiet by it goes quiet too seldom.
package wanted_signature

import (
	"slices"
	"strconv"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// DeclarationsOf are the declarations of the signatures wanted where function stands: a function expression, an arrow,
// an object's method, or a name for a function. A place that takes one of several has them all, in no order that means
// anything: TypeScript sorts them by where they're declared.
func DeclarationsOf(typeChecker *checker.Checker, function *ast.Node) []*ast.Node {
	place := wantedPlace{typeChecker: typeChecker, function: function}
	return place.declarations()
}

// wantedPlace is the place a function stands in, followed outwards.
type wantedPlace struct {
	typeChecker *checker.Checker
	function    *ast.Node

	// path is the way in from what the walk has reached to the function, the innermost step first.
	path []wantedStep

	// isChecked is whether a `satisfies` was passed on the way.
	isChecked bool
}

// wantedStep is one step on the way in to a function.
type wantedStep struct {
	kind wantedStepKind

	// name is a property's name, or the position of a list's element. It's empty where that is worked out as the
	// program runs.
	name string
}

type wantedStepKind string

const (
	propertyStep wantedStepKind = "Property"
	elementStep  wantedStepKind = "Element"
	returnedStep wantedStepKind = "Returned"
)

func (place *wantedPlace) declarations() []*ast.Node {
	node := place.function
	if ast.IsObjectLiteralMethod(node) {
		node = place.outOfMethod(node)
	}
	for node.Parent != nil {
		around := node.Parent
		switch around.Kind {
		case ast.KindCallExpression, ast.KindNewExpression:
			return place.orChecked(place.declaredByCall(around, slices.Index(around.Arguments(), node), 0))
		case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement:
			return place.orChecked(place.declaredAt(around, 0))
		case ast.KindSpreadElement:
			if call := around.Parent; ast.IsCallOrNewExpression(call) {
				return place.orChecked(place.declaredByCallOfSpread(call, around))
			}
		case ast.KindAsExpression, ast.KindTypeAssertionExpression:
			if !ast.IsConstAssertion(around) {
				return place.wanted()
			}
		case ast.KindSatisfiesExpression:
			place.isChecked = true
		case ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertyDeclaration:
			if around.Type() != nil {
				return place.wanted()
			}
			return place.orChecked(nil)
		case ast.KindBinaryExpression:
			if isWritten, goesOn := place.isWrittenOperand(around, node); isWritten {
				return place.wanted()
			} else if !goesOn {
				return place.orChecked(nil)
			}
		}
		next := place.stepOut(node)
		if next == nil {
			return place.orChecked(nil)
		}
		if ast.IsFunctionLike(next) && next.Type() != nil {
			return place.wanted()
		}
		node = next
	}
	return place.orChecked(nil)
}

// stepOut goes from node to what holds it, and notes the step. It's nil where node goes nowhere that can be followed.
func (place *wantedPlace) stepOut(node *ast.Node) *ast.Node {
	around := node.Parent
	switch around.Kind {
	case ast.KindParenthesizedExpression, ast.KindNonNullExpression, ast.KindAsExpression,
		ast.KindTypeAssertionExpression, ast.KindSatisfiesExpression, ast.KindBinaryExpression, ast.KindSpreadElement,
		ast.KindJsxExpression, ast.KindJsxAttributes, ast.KindBindingElement, ast.KindObjectBindingPattern,
		ast.KindArrayBindingPattern:
		return around
	case ast.KindConditionalExpression:
		if node != around.AsConditionalExpression().Condition {
			return around
		}
	case ast.KindSpreadAssignment:
		return around.Parent
	case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment:
		return place.outOfMethod(around)
	case ast.KindJsxAttribute:
		place.path = append(place.path, wantedStep{kind: propertyStep, name: around.Name().Text()})
		return around.Parent
	case ast.KindArrayLiteralExpression:
		if node.Kind != ast.KindSpreadElement {
			place.path = append(place.path, wantedStep{kind: elementStep, name: positionIn(around.Elements(), node)})
			return around
		}
		// What a list spread in here holds is an element of this one, at a position of its own.
		if last := len(place.path) - 1; last >= 0 && place.path[last].kind == elementStep {
			place.path[last].name = ""
			return around
		}
	case ast.KindArrowFunction:
		if node == around.Body() {
			return place.outOfFunction(around)
		}
	case ast.KindReturnStatement:
		if function := ast.GetContainingFunction(around); function != nil {
			return place.outOfFunction(function)
		}
	}
	return nil
}

// outOfMethod goes from a member of an object to the object.
func (place *wantedPlace) outOfMethod(member *ast.Node) *ast.Node {
	name, _ := ast.TryGetTextOfPropertyName(member.Name())
	place.path = append(place.path, wantedStep{kind: propertyStep, name: name})
	return member.Parent
}

// outOfFunction goes from what a function gives back to the function. An `async` one and a generator give back
// something around it, which is followed only where the function's own return type is written.
func (place *wantedPlace) outOfFunction(function *ast.Node) *ast.Node {
	if function.Type() != nil {
		return function
	}
	if ast.GetFunctionFlags(function) != ast.FunctionFlagsNormal {
		return nil
	}
	place.path = append(place.path, wantedStep{kind: returnedStep})
	switch {
	case ast.IsObjectLiteralMethod(function):
		return place.outOfMethod(function)
	case ast.IsFunctionExpressionOrArrowFunction(function):
		return function
	}
	return nil
}

// isWrittenOperand says of an operand whether what it's assigned to has a written type, and whether the operation may
// give it back, so that the way goes on.
func (place *wantedPlace) isWrittenOperand(operation *ast.Node, operand *ast.Node) (isWritten bool, goesOn bool) {
	binary := operation.AsBinaryExpression()
	switch binary.OperatorToken.Kind {
	case ast.KindEqualsToken, ast.KindBarBarEqualsToken, ast.KindAmpersandAmpersandEqualsToken,
		ast.KindQuestionQuestionEqualsToken:
		return operand == binary.Right && place.hasWrittenType(binary.Left), false
	case ast.KindBarBarToken, ast.KindQuestionQuestionToken:
		return false, true
	case ast.KindAmpersandAmpersandToken, ast.KindCommaToken:
		return false, operand == binary.Right
	}
	return false, false
}

// hasWrittenType is whether somebody wrote a type for what is assigned to: on the variable or the field, or on what
// holds it where that names no field of the kind, `const steps: Record<string, Step>`.
func (place *wantedPlace) hasWrittenType(target *ast.Node) bool {
	name := target
	if target.Kind == ast.KindPropertyAccessExpression {
		name = target.Name()
	}
	if target.Kind != ast.KindElementAccessExpression {
		symbol := place.typeChecker.GetSymbolAtLocation(name)
		if symbol != nil && len(symbol.Declarations()) != 0 {
			return slices.ContainsFunc(symbol.Declarations(), func(declaration *ast.Node) bool {
				switch declaration.Kind {
				case ast.KindVariableDeclaration, ast.KindParameter, ast.KindPropertyDeclaration,
					ast.KindPropertySignature:
					return declaration.Type() != nil
				}
				return false
			})
		}
	}
	return ast.IsAccessExpression(target) && place.hasWrittenType(target.Expression())
}

// wanted are the declarations of what TypeScript says the place wants, asked only where a written type decides that.
func (place *wantedPlace) wanted() []*ast.Node {
	if ast.IsObjectLiteralMethod(place.function) {
		return place.signaturesOf(
			place.typeChecker.GetContextualTypeForObjectLiteralElement(place.function, checker.ContextFlagsNone))
	}
	return place.signaturesOf(
		checker.CheckerGetContextualType(place.typeChecker, place.function, checker.ContextFlagsNone))
}

// orChecked is declared, or what a `satisfies` on the way wants where that is empty.
func (place *wantedPlace) orChecked(declared []*ast.Node) []*ast.Node {
	if len(declared) == 0 && place.isChecked {
		return place.wanted()
	}
	return declared
}

// declaredByCallOfSpread is declaredByCall for a list written out and spread into the arguments, `run(...[mine])`.
func (place *wantedPlace) declaredByCallOfSpread(call *ast.Node, spread *ast.Node) []*ast.Node {
	last := len(place.path) - 1
	if last < 0 || place.path[last].kind != elementStep {
		return nil
	}
	within, conversionError := strconv.Atoi(place.path[last].name)
	if conversionError != nil {
		return nil
	}
	place.path = place.path[:last]
	return place.declaredByCall(call, slices.Index(call.Arguments(), spread), within)
}

// declaredByCall is what the declaration of a call wants of the function, which lies in the argument at a position, or
// so many past it in a list spread there. A list spread in before it counts for as many arguments as it's sure to have.
func (place *wantedPlace) declaredByCall(call *ast.Node, position int, within int) []*ast.Node {
	if position < 0 {
		return nil
	}
	for _, argument := range call.Arguments()[:position] {
		if argument.Kind != ast.KindSpreadElement {
			continue
		}
		given := place.typeChecker.GetTypeAtLocation(argument.Expression())
		if !checker.IsTupleType(given) ||
			given.TargetTupleType().FixedLength() != len(given.TargetTupleType().ElementFlags()) {
			return nil
		}
		position += given.TargetTupleType().FixedLength() - 1
	}
	return place.declaredAt(call, position+within)
}

// declaredAt is what the declaration of a call, or of a JSX element, wants of the function in the argument at a
// position. The declaration is read as it's written, with its type parameters left open.
func (place *wantedPlace) declaredAt(call *ast.Node, position int) []*ast.Node {
	resolved := checker.CheckerGetResolvedSignature(place.typeChecker, call, nil, checker.CheckModeNormal)
	if resolved == nil || resolved.Declaration() == nil {
		return nil
	}
	declared := checker.CheckerGetSignatureFromDeclaration(place.typeChecker, resolved.Declaration())
	if declared == nil || len(declared.Parameters()) == 0 {
		return nil
	}
	parameters, path := declared.Parameters(), place.path
	if last := len(parameters) - 1; declared.HasRestParameter() && position >= last {
		path = append(slices.Clip(path), wantedStep{kind: elementStep, name: strconv.Itoa(position - last)})
		position = last
	}
	if position >= len(parameters) || !isTypeWritten(parameters[position]) {
		return nil
	}
	wanted := []*checker.Type{checker.CheckerGetTypeOfSymbol(place.typeChecker, parameters[position])}
	for _, step := range slices.Backward(path) {
		var within []*checker.Type
		for _, holder := range wanted {
			for _, part := range partsOf(holder) {
				for _, member := range place.membersOf(part, step) {
					if !slices.Contains(within, member) {
						within = append(within, member)
					}
				}
			}
		}
		wanted = within
	}
	var declarations []*ast.Node
	for _, function := range wanted {
		declarations = append(declarations, place.signaturesOf(function)...)
	}
	return declarations
}

// membersOf are the types of what lies one step in a type, none where it declares nothing there.
func (place *wantedPlace) membersOf(holder *checker.Type, step wantedStep) []*checker.Type {
	if step.kind == returnedStep {
		var given []*checker.Type
		for _, signature := range type_checking.GetCallSignatures(place.typeChecker, holder) {
			if declaration := signature.Declaration(); declaration != nil && declaration.Type() != nil {
				given = append(given, checker.CheckerGetReturnTypeOfSignature(place.typeChecker, signature))
			}
		}
		return given
	}
	var member *checker.Type
	symbol := checker.CheckerGetPropertyOfType(place.typeChecker, holder, step.name)
	if step.name != "" && symbol != nil {
		member = checker.CheckerGetTypeOfSymbol(place.typeChecker, symbol)
	} else if step.kind == elementStep {
		member = type_checking.GetNumberIndexType(place.typeChecker, holder)
	} else if step.name != "" {
		member = place.typeChecker.GetStringIndexType(holder)
	}
	if member == nil {
		return nil
	}
	return []*checker.Type{member}
}

// signaturesOf are the declarations of every signature a wanted type has.
func (place *wantedPlace) signaturesOf(wanted *checker.Type) []*ast.Node {
	var declarations []*ast.Node
	for _, part := range partsOf(wanted) {
		for _, signature := range type_checking.GetCallSignatures(place.typeChecker, part) {
			if declaration := signature.Declaration(); declaration != nil && ast.IsFunctionLike(declaration) {
				declarations = append(declarations, declaration)
			}
		}
	}
	return declarations
}

// partsOf are the types a wanted type is made of: each part of a union or an intersection, or itself.
func partsOf(wanted *checker.Type) []*checker.Type {
	var parts []*checker.Type
	if wanted != nil {
		type_checking.TypeRecurser(wanted, func(part *checker.Type) bool {
			parts = append(parts, part)
			return false
		})
	}
	return parts
}

// isTypeWritten is whether a parameter's declaration has a type of its own. Without one, TypeScript works it out.
func isTypeWritten(parameter *ast.Symbol) bool {
	return slices.ContainsFunc(parameter.Declarations(), func(declaration *ast.Node) bool {
		return declaration.Type() != nil
	})
}

// positionIn is where an element stands in a list, empty where a spread before it leaves that open.
func positionIn(elements []*ast.Node, element *ast.Node) string {
	position := slices.Index(elements, element)
	if slices.ContainsFunc(elements[:max(position, 0)], func(each *ast.Node) bool {
		return each.Kind == ast.KindSpreadElement
	}) {
		return ""
	}
	return strconv.Itoa(position)
}

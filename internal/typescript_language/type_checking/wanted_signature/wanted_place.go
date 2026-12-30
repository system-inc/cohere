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

// DeclarationsThrough are DeclarationsOf for a function that a variable holds (VariableHolding), where that is named:
// for `added` in `const steps = { added(state) { ... } }`, what `run({ steps })` wants of it.
func DeclarationsThrough(typeChecker *checker.Checker, function *ast.Node, mention *ast.Node) []*ast.Node {
	place := wantedPlace{typeChecker: typeChecker, function: function, mention: mention}
	return place.declarations()
}

// DeclarationsOfOverloads are what the other overloads want where a function stands in a call. The one that TypeScript
// chose decides, so this is for a caller that found it to say nothing, as one that takes any function does:
// `on<Run extends (...given: any[]) => any>(run: Run)`.
func DeclarationsOfOverloads(typeChecker *checker.Checker, function *ast.Node) []*ast.Node {
	place := wantedPlace{typeChecker: typeChecker, function: function, isOfOthers: true}
	return place.declarations()
}

// VariableHolding is the `const` that has a function somewhere in what it starts as, `const steps = { added() {} }`,
// where no type and no call on the way says what is wanted of it. It's nil for a function that is itself the value.
func VariableHolding(function *ast.Node) *ast.Node {
	place := wantedPlace{function: function}
	for node := place.start(); node != nil && node.Parent != nil; node = place.stepOut(node) {
		around := node.Parent
		switch around.Kind {
		case ast.KindVariableDeclaration:
			if len(place.path) != 0 && around.Type() == nil && ast.IsIdentifier(around.Name()) &&
				ast.IsVarConst(around) {
				return around
			}
			return nil
		case ast.KindAsExpression, ast.KindTypeAssertionExpression:
			if !ast.IsConstAssertion(around) {
				return nil
			}
		}
	}
	return nil
}

// wantedPlace is the place a function stands in, followed outwards.
type wantedPlace struct {
	typeChecker *checker.Checker
	function    *ast.Node

	// path is the way in from what the walk has reached to the function, the innermost step first.
	path []wantedStep

	// isChecked is whether a `satisfies` was passed on the way.
	isChecked bool

	// mention is where a variable that holds the function is named, for the way to go on from there. Once it has, named
	// is that place, and held the way in from what the variable starts as.
	mention *ast.Node
	named   *ast.Node
	held    []wantedStep

	// isOfOthers is whether the overloads that TypeScript didn't choose are asked for.
	isOfOthers bool
}

// wantedStep is one step on the way in to a function.
type wantedStep struct {
	kind wantedStepKind

	// name is a property's name, empty where that is worked out as the program runs. An element has none: a place in a
	// list takes whatever any of its elements may be.
	name string
}

type wantedStepKind string

const (
	propertyStep wantedStepKind = "Property"
	elementStep  wantedStepKind = "Element"
	returnedStep wantedStepKind = "Returned"
)

// start is where the way out begins: at the function, or at the object that it's a method of.
func (place *wantedPlace) start() *ast.Node {
	if ast.IsObjectLiteralMethod(place.function) {
		return place.outOfMethod(place.function)
	}
	return place.function
}

func (place *wantedPlace) declarations() []*ast.Node {
	node := place.start()
	for node.Parent != nil {
		around := node.Parent
		switch around.Kind {
		case ast.KindCallExpression, ast.KindNewExpression:
			return place.orChecked(place.declaredByCall(around, node))
		case ast.KindJsxOpeningElement, ast.KindJsxSelfClosingElement:
			return place.orChecked(place.declaredAt(around, 0))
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
			if place.mention != nil && node == around.Initializer() {
				node, place.named, place.mention = place.mention, place.mention, nil
				place.held, place.isChecked = place.path, false
				continue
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
		// What a list spread in here holds is an element of this one, and that step is noted already.
		if node.Kind != ast.KindSpreadElement {
			place.path = append(place.path, wantedStep{kind: elementStep})
		}
		return around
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
	if place.named != nil {
		wanted := checker.CheckerGetContextualType(place.typeChecker, place.named, checker.ContextFlagsNone)
		return place.declarationsWithin(wanted, place.held)
	}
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

// declaredByCall is what the declaration of a call wants of the function in one of its arguments. Which parameter that
// argument goes to can't be told where one is a spread, `run(...given, mine)`, up to the function's own.
func (place *wantedPlace) declaredByCall(call *ast.Node, argument *ast.Node) []*ast.Node {
	position := slices.Index(call.Arguments(), argument)
	if position < 0 || slices.ContainsFunc(call.Arguments()[:position+1], func(each *ast.Node) bool {
		return each.Kind == ast.KindSpreadElement
	}) {
		return nil
	}
	return place.declaredAt(call, position)
}

// declaredAt is what the declaration of a call, or of a JSX element, wants of the function in the argument at a
// position. The declaration is read as it's written, with its type parameters left open. Where that leads to no
// function, `keep<T>(value: T)`, the types written at the call are put in, `keep<Step>(mine)`, and never ones that
// TypeScript worked out.
func (place *wantedPlace) declaredAt(call *ast.Node, position int) []*ast.Node {
	called := call.TagName
	if ast.IsCallOrNewExpression(call) {
		called = call.Expression
	}
	if place.isChosen(called()) {
		return nil
	}
	resolved := checker.CheckerGetResolvedSignature(place.typeChecker, call, nil, checker.CheckModeNormal)
	if resolved == nil || resolved.Declaration() == nil {
		return nil
	}
	if place.isOfOthers {
		return place.takenByOthers(call, resolved, position)
	}
	declared := place.takenBy(
		checker.CheckerGetSignatureFromDeclaration(place.typeChecker, resolved.Declaration()), position)
	if len(declared) == 0 && len(call.TypeArguments()) != 0 {
		return place.takenBy(resolved, position)
	}
	return declared
}

// takenByOthers is what the overloads of a call that weren't chosen want of the function in the argument at a position.
func (place *wantedPlace) takenByOthers(call *ast.Node, chosen *checker.Signature, position int) []*ast.Node {
	if !ast.IsCallExpression(call) {
		return nil
	}
	var declarations []*ast.Node
	called := place.typeChecker.GetTypeAtLocation(call.Expression())
	for _, overload := range type_checking.GetCallSignatures(place.typeChecker, called) {
		if declaration := overload.Declaration(); declaration != nil && declaration != chosen.Declaration() {
			declarations = append(declarations, place.takenBy(overload, position)...)
		}
	}
	return declarations
}

// isChosen is whether what is called is seen to be one of several, `(flag ? ours : theirs).run(mine)`. Where two of
// them could stand for each other, TypeScript keeps the one declared first, so which declaration is the call's rests on
// where they stand. A choice is seen where it's written, and through a variable that has it for its value and no type
// of its own. `getOurs().run(mine)` may give back a choice as well, and isn't looked into.
func (place *wantedPlace) isChosen(called *ast.Node) bool {
	seen := map[*ast.Node]bool{}
	for value := called; value != nil && !seen[value]; {
		seen[value] = true
		switch value.Kind {
		case ast.KindParenthesizedExpression, ast.KindNonNullExpression, ast.KindSatisfiesExpression,
			ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
			value = value.Expression()
		case ast.KindIdentifier:
			value = place.valueOf(value)
		case ast.KindConditionalExpression:
			return true
		case ast.KindBinaryExpression:
			operator := value.AsBinaryExpression().OperatorToken.Kind
			return operator == ast.KindBarBarToken || operator == ast.KindQuestionQuestionToken ||
				operator == ast.KindAmpersandAmpersandToken
		default:
			return false
		}
	}
	return false
}

// valueOf is what a variable starts as, a parameter is when nothing is given, or a pattern takes either from, where no
// type is written on it. It's nil for any other name.
func (place *wantedPlace) valueOf(name *ast.Node) *ast.Node {
	symbol := place.typeChecker.GetSymbolAtLocation(name)
	if symbol != nil && symbol.Flags()&ast.SymbolFlagsAlias != 0 {
		symbol = checker.SkipAlias(symbol, place.typeChecker)
	}
	if symbol == nil || symbol.ValueDeclaration() == nil {
		return nil
	}
	variable := ast.GetRootDeclaration(symbol.ValueDeclaration())
	if !ast.IsVariableDeclaration(variable) && !ast.IsParameterDeclaration(variable) || variable.Type() != nil {
		return nil
	}
	return variable.Initializer()
}

// takenBy is what a signature wants of the function in the argument at a position.
func (place *wantedPlace) takenBy(called *checker.Signature, position int) []*ast.Node {
	if called == nil || len(called.Parameters()) == 0 {
		return nil
	}
	parameters, path := called.Parameters(), place.path
	taking := position
	if last := len(parameters) - 1; called.HasRestParameter() && position >= last {
		path = append(slices.Clip(path), wantedStep{kind: elementStep})
		taking = last
	}
	if taking >= len(parameters) || !isTypeWritten(parameters[taking]) {
		return nil
	}
	return place.declarationsWithin(checker.CheckerGetTypeOfSymbol(place.typeChecker, parameters[taking]), path)
}

// declarationsWithin are the declarations of the signatures wanted at the end of a way into a type.
func (place *wantedPlace) declarationsWithin(whole *checker.Type, path []wantedStep) []*ast.Node {
	wanted := []*checker.Type{whole}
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
	if step.kind == elementStep {
		member = type_checking.GetNumberIndexType(place.typeChecker, holder)
	} else if step.name != "" {
		symbol := checker.CheckerGetPropertyOfType(place.typeChecker, holder, step.name)
		if symbol != nil {
			member = checker.CheckerGetTypeOfSymbol(place.typeChecker, symbol)
		} else {
			member = place.typeChecker.GetStringIndexType(holder)
		}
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

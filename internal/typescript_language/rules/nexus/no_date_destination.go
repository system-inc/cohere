package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// Where a Date made for a library goes, for nexus/correctness-no-date (#2vs583n).
//
// Two questions decide it, and neither reads how the library spelled its types, so an alias of Date, a union told
// apart by its tag and a column type an ORM works out are each a Date's place:
//
//   - Does the place take a Date? Its contextual type is asked.
//   - Is it a library that asks? The value is followed outward through what is written around it to the library's
//     property it fills, or to a call of a function a package declares. A place the library writes as a type
//     parameter of the function called, `keep<Value>(value: Value)`, would take anything, so nobody asks for a Date
//     there, `useState(day)` included, unless the library bounds the parameter by Date. In a test, a
//     package's function that keeps nothing takes any (keepsNothing), since a matcher says what a library was given.

// dateAsker is who asks for a value.
type dateAsker int

const (
	noDateAsker          dateAsker = iota // Our own code, or nobody.
	writtenDateAsker                      // A property a library writes a Date for.
	packageAsker                          // A function a package declares, handed the value or what holds it.
	libraryPropertyAsker                  // A property a library declares.
	narrowAsker                           // Either of them, where a Date counts and `any` doesn't.
	testAsker                             // A function a package declares that keeps nothing, called in a test.
)

// propertyOwnership is who declares the property a literal's key fills.
type propertyOwnership int

const (
	literalProperty propertyOwnership = iota // Nothing declares it but a literal, as an ORM's table is written.
	ourProperty                              // A type of ours declares it.
	libraryProperty                          // Only libraries declare it.
)

// placeStep is one step from a place into what is written in it.
type placeStep struct {
	kind placeStepKind
	// name is the property a propertyStep takes.
	name string
}

// placeStepKind is what a step takes of the place around it.
type placeStepKind int

const (
	propertyStep placeStepKind = iota // The property of that name.
	heldStep                          // What a list, or a promise, holds.
	returnedStep                      // What a function returns.
	awaitedStep                       // What a promise holds, or the place itself where it is none.
)

// placeWriting is how a library wrote the place a value stands in.
type placeWriting int

const (
	settledPlace   placeWriting = iota // As a type that says what it takes.
	parameterPlace                     // As the type parameter of a type, which whoever made a value of it chose.
	anyonesPlace                       // As a type parameter the call itself takes from the value, so anything will do.
)

// noDateDestination is one Date's value while who asks for it is followed outward from it.
type noDateDestination struct {
	judgment *noDateJudgment
	// steps lead from the value out to where the search is.
	steps []placeStep
	// found is a library's property that asks, held while the search goes on for the call that says what it holds.
	found dateAsker
}

// isAsked says whether the Date node gives goes to a library that asks for one. A place typed `any`
// asks for one where the library wrote `any` itself, as a database's list of values is: `useRef<any>(null)` is `any`
// by our choice, and what is read back from it is `any` too, so nothing later would show the Date kept.
func (destination *noDateDestination) isAsked(node *ast.Node) bool {
	asker := destination.askerOf(node)
	switch asker {
	case noDateAsker:
		return false
	case writtenDateAsker, testAsker:
		return true
	}
	return slices.ContainsFunc(destination.contextualTypes(outermost(node)), func(contextual *checker.Type) bool {
		return destination.takesDate(contextual, asker != narrowAsker, map[*checker.Type]bool{})
	})
}

// contextualTypes are what the place node stands in takes. The checker says it for every place but one: a list spread
// into another, `[...(maybe ? [day] : [])]`, which takes what the list around it takes.
func (destination *noDateDestination) contextualTypes(node *ast.Node) []*checker.Type {
	contextual := destination.judgment.ruleContext.TypeChecker.GetContextualType(node, checker.ContextFlagsNone)
	if contextual != nil {
		return []*checker.Type{contextual}
	}
	parent := chosenInto(node).Parent
	switch {
	case parent == nil:
	case parent.Kind == ast.KindSpreadElement && parent.Parent.Kind == ast.KindArrayLiteralExpression:
		return destination.contextualTypes(parent.Parent)
	case parent.Kind == ast.KindArrayLiteralExpression:
		var held []*checker.Type
		for _, list := range destination.contextualTypes(parent) {
			for _, each := range type_checking.ContextualUnionAlternatives(
				destination.judgment.ruleContext.TypeChecker, list) {
				held = append(held, destination.heldBy(each)...)
			}
		}
		return held
	}
	return nil
}

// isWrittenDate says whether a library writes a Date for one of a property's declarations. It holds where a type
// around the property rebuilds what it takes, as an assertion's readonly copy of a value's type rebuilds a Date's.
func (destination *noDateDestination) isWrittenDate(declarations []*ast.Node) bool {
	return slices.ContainsFunc(declarations, func(declaration *ast.Node) bool {
		written := declaration.Type()
		return written != nil && destination.takesDate(
			destination.judgment.ruleContext.TypeChecker.GetTypeAtLocation(written), false, map[*checker.Type]bool{})
	})
}

// fillsMemberOf says whether value fills a property a library writes a Date for in what a call of the language's own
// is asked for: `instants.map((instant) => ({ date: value }))` returned as a library's `Item[]`, or
// `Promise.resolve({ date: value })` as its `Promise<Item>`. The checker types those literals by the call and not by
// what it's returned as, so the member of the list or the promise is read here.
func (destination *noDateDestination) fillsMemberOf(call *ast.Node, value *ast.Node) bool {
	assignment := chosenInto(value).Parent
	if assignment == nil || assignment.Kind != ast.KindPropertyAssignment {
		return false
	}
	text, isNamed := propertyNameText(assignment.Name())
	member := chosenInto(assignment.Parent).Parent
	if member != nil && member.Kind == ast.KindReturnStatement {
		member = ast.GetContainingFunction(member)
	}
	if member != nil && member.Kind != ast.KindCallExpression {
		member = chosenInto(member).Parent
	}
	if !isNamed || member != call {
		return false
	}
	typeChecker := destination.judgment.ruleContext.TypeChecker
	contextual := typeChecker.GetContextualType(call, checker.ContextFlagsNone)
	if spread := chosenInto(call).Parent; spread != nil && spread.Kind == ast.KindSpreadElement &&
		ast.IsCallOrNewExpression(spread.Parent) {
		// The checker gives a list spread over arguments no type of its own: it's the rest parameter's list.
		if signature := destination.signatureTaking(spread.Parent, spread); signature != nil {
			if parameter := parameterTaking(spread.Parent, spread, signature); parameter != nil {
				contextual = typeChecker.GetTypeOfSymbol(parameter)
			}
		}
	}
	for _, alternative := range type_checking.ContextualUnionAlternatives(typeChecker, contextual) {
		for _, held := range destination.heldBy(alternative) {
			for _, each := range type_checking.ContextualUnionAlternatives(typeChecker, held) {
				property := typeChecker.GetPropertyOfType(each, text)
				if destination.ownerOf(property) == libraryProperty &&
					destination.isWrittenDate(property.Declarations()) {
					return true
				}
			}
		}
	}
	return false
}

// takesDate says whether a place of type contextual takes a Date: the global Date, an alternative of a union, or a
// type parameter bounded by it. takesAny says whether `any` counts.
// Mutates: seen holds the types already read, so a type reached through itself is read once
func (destination *noDateDestination) takesDate(
	contextual *checker.Type,
	takesAny bool,
	seen map[*checker.Type]bool,
) bool {
	if contextual == nil || seen[contextual] {
		return false
	}
	seen[contextual] = true
	if contextual.Flags()&checker.TypeFlagsAny != 0 {
		return takesAny
	}
	read := type_checking.ContextualReading(destination.judgment.ruleContext.TypeChecker, contextual)
	if read != contextual {
		return destination.takesDate(read, takesAny, seen)
	}
	if contextual.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		for _, member := range contextual.Types() {
			if destination.takesDate(member, takesAny, seen) {
				return true
			}
		}
		return false
	}
	return destination.judgment.date.isType(contextual)
}

// askerOf is who asks for a value, followed outward from it through the choices, literals, spreads and functions it is
// written in, and through a call of the language's own that hands it on, `instants.map(...)` or `Promise.resolve(...)`.
func (destination *noDateDestination) askerOf(value *ast.Node) dateAsker {
	for current := value; current != nil; {
		outer := chosenInto(current)
		parent := outer.Parent
		if parent == nil {
			return destination.found
		}
		if parent.Kind == ast.KindSpreadElement && ast.IsCallOrNewExpression(parent.Parent) {
			outer, parent = parent, parent.Parent
		}
		switch parent.Kind {
		case ast.KindCallExpression, ast.KindNewExpression:
			signature := destination.signatureTaking(parent, outer)
			if signature == nil || destination.judgment.isDatesOwnSignature(signature) {
				return destination.found
			}
			if destination.isInPackage(signature.Declaration()) {
				return destination.askedByCall(parent, signature, parameterTaking(parent, outer, signature),
					outer.Kind == ast.KindSpreadElement)
			}
			if destination.found != noDateAsker || !destination.isInDefaultLibrary(signature.Declaration()) {
				return destination.found
			}
			if outer == chosenInto(value) && destination.isLibraryDateParameter(parent, outer, signature) {
				return packageAsker
			}
			if destination.fillsMemberOf(parent, value) {
				return writtenDateAsker
			}
			made := destination.judgment.ruleContext.TypeChecker.GetTypeAtLocation(parent)
			if made.Flags()&checker.TypeFlagsPrimitive != 0 {
				// A number, a text or nothing: whatever became of the Date, it isn't handed on.
				return noDateAsker
			}
			destination.steps = []placeStep{{kind: heldStep}}
			current = parent
		case ast.KindPropertyAccessExpression:
			next := destination.chainedCall(parent, outer)
			if next == nil {
				return destination.found
			}
			current = next
		case ast.KindTemplateSpan:
			tagged := parent.Parent.Parent
			if tagged == nil || tagged.Kind != ast.KindTaggedTemplateExpression {
				return destination.found
			}
			signature := destination.judgment.ruleContext.TypeChecker.GetResolvedSignature(tagged)
			if signature == nil || signature.Declaration() == nil || !destination.isInPackage(signature.Declaration()) {
				return destination.found
			}
			// The tag's first parameter takes the text around the values.
			position := 1 + slices.Index(tagged.AsTaggedTemplateExpression().Template.AsTemplateExpression().
				TemplateSpans.Nodes, parent)
			return destination.askedByCall(tagged, signature, parameterAt(signature, position), false)
		case ast.KindPropertyAssignment:
			text, isNamed := propertyNameText(parent.Name())
			if destination.isSettledBy(destination.propertyOwner(parent.Parent, text, isNamed)) {
				return destination.found
			}
			destination.steps = append(destination.steps, placeStep{kind: propertyStep, name: text})
			current = parent.Parent
		case ast.KindSpreadAssignment, ast.KindSpreadElement:
			current = parent.Parent
		case ast.KindArrayLiteralExpression:
			destination.steps = append(destination.steps, placeStep{kind: heldStep})
			current = parent
		case ast.KindJsxExpression:
			attributes, text, isNamed := jsxPropertyFilledBy(parent)
			if attributes == nil {
				return destination.found
			}
			if destination.isSettledBy(destination.propertyOwner(attributes, text, isNamed)) {
				return destination.found
			}
			destination.steps = append(destination.steps, placeStep{kind: propertyStep, name: text})
			signature := destination.judgment.ruleContext.TypeChecker.GetResolvedSignature(attributes.Parent)
			if signature == nil || signature.Declaration() == nil || !destination.isInPackage(signature.Declaration()) {
				return destination.found
			}
			return destination.askedByCall(attributes.Parent, signature, parameterAt(signature, 0), false)
		case ast.KindArrowFunction:
			destination.returnedFrom(parent)
			current = parent
		case ast.KindReturnStatement:
			made := ast.GetContainingFunction(parent)
			if made == nil {
				return destination.found
			}
			destination.returnedFrom(made)
			if made.Kind == ast.KindMethodDeclaration && made.Parent.Kind == ast.KindObjectLiteralExpression {
				text, isNamed := propertyNameText(made.Name())
				if destination.isSettledBy(destination.propertyOwner(made.Parent, text, isNamed)) {
					return destination.found
				}
				destination.steps = append(destination.steps, placeStep{kind: propertyStep, name: text})
				made = made.Parent
			} else if made.Kind != ast.KindFunctionExpression && made.Kind != ast.KindArrowFunction {
				return destination.found
			}
			current = made
		case ast.KindVariableDeclaration:
			destination.isSettledBy(destination.functionTypeOwner(parent, outer))
			return destination.found
		case ast.KindBinaryExpression:
			destination.isSettledBy(destination.setPropertyOwner(parent, outer))
			return destination.found
		default:
			return destination.found
		}
	}
	return destination.found
}

// isSettledBy says whether a property's owner answers who asks, which found then holds. A property a library writes as
// its own type's parameter, `initialState: State`, is found and not settled, since the call around it may take
// State from the value itself.
func (destination *noDateDestination) isSettledBy(owner propertyOwnership, declarations []*ast.Node) bool {
	if destination.found != noDateAsker {
		return false
	}
	if owner != libraryProperty {
		return owner == ourProperty
	}
	if len(destination.steps) == 0 && destination.isWrittenDate(declarations) {
		destination.found = writtenDateAsker
		return true
	}
	if destination.writtenPlace(declarations, destination.steps, nil) != settledPlace {
		destination.found = narrowAsker
		return false
	}
	destination.found = libraryPropertyAsker
	return true
}

// askedByCall is who asks for a value a call of a package's function takes in parameter. A value past the function's
// last parameter, which TypeScript rejects, has none and is asked for by what was found before it.
func (destination *noDateDestination) askedByCall(
	call *ast.Node,
	signature *checker.Signature,
	parameter *ast.Symbol,
	isSpread bool,
) dateAsker {
	if parameter == nil {
		return destination.found
	}
	if destination.judgment.isTest && destination.keepsNothing(call, parameter) {
		return testAsker
	}
	steps := destination.steps
	if isRestParameter(parameter) && !isSpread {
		steps = append(slices.Clone(steps), placeStep{kind: heldStep})
	}
	var constructed *ast.Node
	if call.Kind == ast.KindNewExpression {
		constructed = signature.Declaration().Parent
	}
	place := destination.writtenPlace(parameter.Declarations(), steps, constructed)
	switch {
	case place == anyonesPlace:
		return noDateAsker
	case destination.found != noDateAsker:
		return destination.found
	case place == parameterPlace:
		return narrowAsker
	}
	return packageAsker
}

// keepsNothing says whether a call gives nothing back a Date could be read from, as a matcher does,
// `expect(sent).toEqual({ Expires: day })`, or takes `any` by the library's own word, as a mock takes its answer. A
// store made in a test gives itself back, and our own code would be handed the Date it keeps.
func (destination *noDateDestination) keepsNothing(call *ast.Node, parameter *ast.Symbol) bool {
	typeChecker := destination.judgment.ruleContext.TypeChecker
	const nothing = checker.TypeFlagsVoidLike | checker.TypeFlagsNever | checker.TypeFlagsAny
	given := []*checker.Type{typeChecker.GetTypeAtLocation(call)}
	if promised := destination.stepInto(given[0], placeStep{kind: awaitedStep}); len(promised) > 0 {
		given = promised
	}
	if !slices.ContainsFunc(given, func(each *checker.Type) bool { return each.Flags()&nothing == 0 }) {
		return true
	}
	return len(parameter.Declarations()) > 0 &&
		typeChecker.GetTypeOfSymbol(parameter).Flags()&checker.TypeFlagsAny != 0 &&
		destination.writtenPlace(parameter.Declarations(), nil, nil) == settledPlace
}

// returnedFrom notes that the value is what a function returns, in a promise where the function is async.
func (destination *noDateDestination) returnedFrom(function *ast.Node) {
	if ast.HasSyntacticModifier(function, ast.ModifierFlagsAsync) {
		destination.steps = append(destination.steps, placeStep{kind: awaitedStep})
	}
	destination.steps = append(destination.steps, placeStep{kind: returnedStep})
}

// chainedCall is the call of the language's own that list is the receiver of and that gives a list of the same type,
// `days.slice(0, 3)`, and nil for any other. `days.map((day) => day.getTime())` reads the Dates and hands on numbers.
func (destination *noDateDestination) chainedCall(access *ast.Node, list *ast.Node) *ast.Node {
	callee := outermost(access)
	call := callee.Parent
	if access.Expression() != list || call == nil || call.Kind != ast.KindCallExpression ||
		call.Expression() != callee {
		return nil
	}
	typeChecker := destination.judgment.ruleContext.TypeChecker
	signature := typeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil || !destination.isInDefaultLibrary(signature.Declaration()) ||
		typeChecker.GetTypeAtLocation(call) != typeChecker.GetTypeAtLocation(list) {
		return nil
	}
	return call
}

// jsxPropertyFilledBy is the property an expression in braces fills, by its element's attributes and its name:
// `month={day}`, or `children` for one written between the element's tags. It is nil where the element has no
// attributes to ask, as a fragment.
func jsxPropertyFilledBy(expression *ast.Node) (*ast.Node, string, bool) {
	parent := expression.Parent
	switch {
	case parent == nil:
	case parent.Kind == ast.KindJsxAttribute:
		text, isNamed := propertyNameText(parent.Name())
		return parent.Parent, text, isNamed
	case parent.Kind == ast.KindJsxElement:
		return parent.AsJsxElement().OpeningElement.Attributes(), "children", true
	}
	return nil, "", false
}

// chosenInto is an expression with whatever passes its value on as it is around it: parentheses, assertions of its
// type, and the choices it is one value of, `?:`, `??`, `||` and the right of `&&`.
func chosenInto(node *ast.Node) *ast.Node {
	for current := node; ; {
		outer := outermost(current)
		parent := outer.Parent
		if parent == nil {
			return outer
		}
		switch parent.Kind {
		case ast.KindAsExpression, ast.KindSatisfiesExpression:
		case ast.KindConditionalExpression:
			if parent.AsConditionalExpression().Condition == outer {
				return outer
			}
		case ast.KindBinaryExpression:
			choice := parent.AsBinaryExpression()
			switch choice.OperatorToken.Kind {
			case ast.KindQuestionQuestionToken, ast.KindBarBarToken:
			case ast.KindAmpersandAmpersandToken:
				if choice.Right != outer {
					return outer
				}
			default:
				return outer
			}
		default:
			return outer
		}
		current = parent
	}
}

// signatureTaking is the signature of a call or a `new` that argument is one of the arguments of, and nil where it is
// the callee or nothing says which signature is called.
func (destination *noDateDestination) signatureTaking(call *ast.Node, argument *ast.Node) *checker.Signature {
	if call.Expression() == argument {
		return nil
	}
	signature := destination.judgment.ruleContext.TypeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return nil
	}
	return signature
}

// writtenPlace is how a library wrote the place a value stands in. declarations are the library's of the parameter or
// the property around the value, steps lead from the value out to it, and constructed is the class a `new` around it
// makes, whose type parameters that `new` takes from the value as a function takes its own.
func (destination *noDateDestination) writtenPlace(
	declarations []*ast.Node,
	steps []placeStep,
	constructed *ast.Node,
) placeWriting {
	typeChecker := destination.judgment.ruleContext.TypeChecker
	written := settledPlace
	for _, declaration := range declarations {
		if declaration.Type() == nil {
			continue
		}
		places := []*checker.Type{typeChecker.GetTypeAtLocation(declaration.Type())}
		for left := len(steps); ; left-- {
			var alternatives []*checker.Type
			for _, place := range places {
				if place != nil && place.Flags()&checker.TypeFlagsUnion != 0 {
					alternatives = append(alternatives, place.Types()...)
				} else if place != nil {
					alternatives = append(alternatives, place)
				}
			}
			for _, alternative := range alternatives {
				written = max(written, destination.parameterWriting(alternative, constructed))
			}
			if left == 0 {
				break
			}
			places = nil
			for _, alternative := range alternatives {
				places = append(places, destination.stepInto(alternative, steps[left-1])...)
			}
		}
	}
	return written
}

// parameterWriting is how a place written as candidate alone is written, settled where candidate is no type parameter
// or one the library bounds by Date.
func (destination *noDateDestination) parameterWriting(candidate *checker.Type, constructed *ast.Node) placeWriting {
	if candidate.Flags()&checker.TypeFlagsTypeParameter == 0 || candidate.Symbol() == nil ||
		destination.takesDate(candidate, false, map[*checker.Type]bool{}) {
		return settledPlace
	}
	for _, declaration := range candidate.Symbol().Declarations() {
		if declaration.Parent != nil &&
			(ast.IsFunctionLike(declaration.Parent) || declaration.Parent == constructed) {
			return anyonesPlace
		}
	}
	return parameterPlace
}

// stepInto are the types one step into a place, none where the place has no such step.
func (destination *noDateDestination) stepInto(place *checker.Type, step placeStep) []*checker.Type {
	typeChecker := destination.judgment.ruleContext.TypeChecker
	switch step.kind {
	case propertyStep:
		if property := typeChecker.GetPropertyOfType(place, step.name); property != nil {
			return []*checker.Type{typeChecker.GetTypeOfSymbol(property)}
		}
	case heldStep:
		return destination.heldBy(place)
	case awaitedStep:
		if symbol := place.Symbol(); symbol != nil && (symbol.Name() == "Promise" || symbol.Name() == "PromiseLike") {
			return destination.heldBy(place)
		}
		return []*checker.Type{place}
	case returnedStep:
		var returned []*checker.Type
		for _, signature := range typeChecker.GetSignaturesOfType(place, checker.SignatureKindCall) {
			returned = append(returned, typeChecker.GetReturnTypeOfSignature(signature))
		}
		return returned
	}
	return nil
}

// heldBy are what a type is written over, `Item` for a list or a promise of items.
func (destination *noDateDestination) heldBy(holder *checker.Type) []*checker.Type {
	if checker.ObjectFlagsOfType(holder)&checker.ObjectFlagsReference == 0 {
		return nil
	}
	return destination.judgment.ruleContext.TypeChecker.GetTypeArguments(holder)
}

// isRestParameter says whether a parameter takes every argument past the others.
func isRestParameter(parameter *ast.Symbol) bool {
	return slices.ContainsFunc(parameter.Declarations(), func(declaration *ast.Node) bool {
		return declaration.Kind == ast.KindParameter && declaration.AsParameterDeclaration().DotDotDotToken != nil
	})
}

// propertyOwner is who declares the property text names in an object literal or an element's attributes, looked for in
// each type a union of what the place takes offers. R2 takes its metadata as an object or as `Headers`, so their union
// has no such property and the object has. One of ours among them makes it ours. With a library's come its
// declarations.
func (destination *noDateDestination) propertyOwner(
	literal *ast.Node,
	text string,
	isNamed bool,
) (propertyOwnership, []*ast.Node) {
	if !isNamed {
		return literalProperty, nil
	}
	typeChecker := destination.judgment.ruleContext.TypeChecker
	var alternatives []*checker.Type
	for _, contextual := range destination.contextualTypes(literal) {
		alternatives = append(alternatives, type_checking.ContextualUnionAlternatives(typeChecker, contextual)...)
	}
	owner := literalProperty
	var declarations []*ast.Node
	for _, alternative := range alternatives {
		property := typeChecker.GetPropertyOfType(alternative, text)
		switch destination.ownerOf(property) {
		case ourProperty:
			return ourProperty, nil
		case libraryProperty:
			owner = libraryProperty
			declarations = append(declarations, property.Declarations()...)
		}
	}
	return owner, declarations
}

// ownerOf is who declares a property. A key of a literal of ours declares nothing, so a type a library works out from
// one, as an ORM works a row out from the table we wrote, is not ours.
func (destination *noDateDestination) ownerOf(property *ast.Symbol) propertyOwnership {
	if property == nil {
		return literalProperty
	}
	owner := literalProperty
	for _, declaration := range property.Declarations() {
		switch {
		case destination.isInPackage(declaration) || destination.isInDefaultLibrary(declaration):
			owner = libraryProperty
		case ast.IsObjectLiteralElement(declaration):
		default:
			return ourProperty
		}
	}
	return owner
}

// functionTypeOwner is who declares what the function a variable is given returns, where the variable is written with a
// library's function type: `const getNow: CalendarProps['getNow'] = () => day`. The type is the library's word on what
// the function gives, so its signatures are the declarations.
func (destination *noDateDestination) functionTypeOwner(
	variable *ast.Node,
	initializer *ast.Node,
) (propertyOwnership, []*ast.Node) {
	made := ast.SkipParentheses(initializer)
	if variable.Type() == nil || (made.Kind != ast.KindArrowFunction && made.Kind != ast.KindFunctionExpression) {
		return literalProperty, nil
	}
	typeChecker := destination.judgment.ruleContext.TypeChecker
	contextual := typeChecker.GetContextualType(made, checker.ContextFlagsNone)
	var declarations []*ast.Node
	for _, alternative := range type_checking.ContextualUnionAlternatives(typeChecker, contextual) {
		for _, signature := range typeChecker.GetSignaturesOfType(alternative, checker.SignatureKindCall) {
			if signature.Declaration() == nil || !destination.isInPackage(signature.Declaration()) {
				return ourProperty, nil
			}
			declarations = append(declarations, signature.Declaration())
		}
	}
	if len(declarations) == 0 {
		return literalProperty, nil
	}
	return libraryProperty, declarations
}

// setPropertyOwner is who declares the property an assignment sets, `input.Expires = value`, or the record it sets an
// element of, `writer.row['paid_at'] = value`, where value is what it is set to or the target itself.
func (destination *noDateDestination) setPropertyOwner(
	assignment *ast.Node,
	value *ast.Node,
) (propertyOwnership, []*ast.Node) {
	if assignment.Kind != ast.KindBinaryExpression {
		return literalProperty, nil
	}
	binary := assignment.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken || (binary.Left != value && binary.Right != value) {
		return literalProperty, nil
	}
	target := ast.SkipParentheses(binary.Left)
	isElement := target.Kind == ast.KindElementAccessExpression
	if isElement {
		target = ast.SkipParentheses(target.Expression())
	}
	if target.Kind != ast.KindPropertyAccessExpression {
		return literalProperty, nil
	}
	property := destination.judgment.ruleContext.TypeChecker.GetSymbolAtLocation(target.Name())
	owner := destination.ownerOf(property)
	if owner != libraryProperty {
		return owner, nil
	}
	if isElement && destination.writtenPlace(property.Declarations(), nil, nil) != settledPlace {
		// `reference.current['a']`: the record is one of ours that a library keeps.
		return ourProperty, nil
	}
	return owner, property.Declarations()
}

// isInPackage says whether a declaration sits in a file the compiler found by searching node_modules.
func (destination *noDateDestination) isInPackage(declaration *ast.Node) bool {
	file := ast.GetSourceFileOfNode(declaration)
	return file != nil && destination.judgment.program.IsSourceFileFromExternalLibrary(file)
}

// isInDefaultLibrary says whether a declaration sits in the language's own library.
func (destination *noDateDestination) isInDefaultLibrary(declaration *ast.Node) bool {
	file := ast.GetSourceFileOfNode(declaration)
	return file != nil && rule.IsSourceFileDefaultLibrary(destination.judgment.program, file)
}

// parameterTaking is the parameter of a call's signature that takes argument, and nil where none does.
func parameterTaking(call *ast.Node, argument *ast.Node, signature *checker.Signature) *ast.Symbol {
	return parameterAt(signature, slices.Index(call.Arguments(), argument))
}

// parameterAt is the parameter that takes the argument at position, a rest one for each argument past the others, and
// nil where none does.
func parameterAt(signature *checker.Signature, position int) *ast.Symbol {
	parameters := signature.Parameters()
	switch {
	case position < 0:
	case position < len(parameters):
		return parameters[position]
	case signature.HasRestParameter():
		return parameters[len(parameters)-1]
	}
	return nil
}

// isLibraryDateParameter says whether the parameter of the language's own function that argument is handed to is
// written with the global Date, as Intl's `format` is. A list's `push` is written with its type parameter, so
// `ourDates.push(day)` is none though ours are Dates.
func (destination *noDateDestination) isLibraryDateParameter(
	call *ast.Node,
	argument *ast.Node,
	signature *checker.Signature,
) bool {
	parameter := parameterTaking(call, argument, signature)
	if parameter == nil {
		return false
	}
	declarations := parameter.Declarations()
	for _, declaration := range declarations {
		if !destination.judgment.namesDate(declaration.Type()) {
			return false
		}
	}
	return len(declarations) > 0
}

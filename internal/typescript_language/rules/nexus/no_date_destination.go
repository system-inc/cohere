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
//     there, `useState(day)` included, unless the library bounds the parameter by Date.

// dateAsker is who asks for a value.
type dateAsker int

const (
	noDateAsker          dateAsker = iota // Our own code, or nobody.
	writtenDateAsker                      // A property a library writes a Date for.
	packageAsker                          // A function a package declares, handed the value or what holds it.
	libraryPropertyAsker                  // A property a library declares.
	carriedAsker                          // Either of them, given what a function of the language made of the value.
)

// isLibraryDateDestination says whether a Date's value goes to a library that asks for a Date. A place typed `any`
// asks for one only of the value itself, as a database's list of values does: `JSON.stringify` takes `any` too, and
// what it makes of a Date is no Date.
func (judgment *noDateJudgment) isLibraryDateDestination(node *ast.Node) bool {
	asker := judgment.askerOf(node)
	if asker == noDateAsker || asker == writtenDateAsker {
		return asker == writtenDateAsker
	}
	contextual := judgment.ruleContext.TypeChecker.GetContextualType(outermost(node), checker.ContextFlagsNone)
	return judgment.takesDate(contextual, asker != carriedAsker, map[*checker.Type]bool{})
}

// isWrittenDate says whether a library writes a Date for one of a property's declarations. It holds where a type
// around the property rebuilds what it takes, as an assertion's readonly copy of a value's type rebuilds a Date's.
func (judgment *noDateJudgment) isWrittenDate(declarations []*ast.Node) bool {
	return slices.ContainsFunc(declarations, func(declaration *ast.Node) bool {
		written := declaration.Type()
		return written != nil && judgment.takesDate(
			judgment.ruleContext.TypeChecker.GetTypeAtLocation(written), false, map[*checker.Type]bool{})
	})
}

// fillsMemberOf says whether value fills a property a library writes a Date for in what a call of the language's own
// is asked for: `instants.map((instant) => ({ date: value }))` returned as a library's `Item[]`, or
// `Promise.resolve({ date: value })` as its `Promise<Item>`. The checker types those literals by the call and not by
// what it's returned as, so the member of the list or the promise is read here.
func (judgment *noDateJudgment) fillsMemberOf(call *ast.Node, value *ast.Node) bool {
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
	typeChecker := judgment.ruleContext.TypeChecker
	contextual := typeChecker.GetContextualType(call, checker.ContextFlagsNone)
	for _, alternative := range type_checking.ContextualUnionAlternatives(typeChecker, contextual) {
		for _, held := range judgment.heldBy(alternative) {
			for _, each := range type_checking.ContextualUnionAlternatives(typeChecker, held) {
				property := typeChecker.GetPropertyOfType(each, text)
				if judgment.ownerOf(property) == libraryProperty && judgment.isWrittenDate(property.Declarations()) {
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
func (judgment *noDateJudgment) takesDate(contextual *checker.Type, takesAny bool, seen map[*checker.Type]bool) bool {
	if contextual == nil || seen[contextual] {
		return false
	}
	seen[contextual] = true
	if contextual.Flags()&checker.TypeFlagsAny != 0 {
		return takesAny
	}
	if read := type_checking.ContextualReading(judgment.ruleContext.TypeChecker, contextual); read != contextual {
		return judgment.takesDate(read, takesAny, seen)
	}
	if contextual.Flags()&checker.TypeFlagsUnionOrIntersection != 0 {
		for _, member := range contextual.Types() {
			if judgment.takesDate(member, takesAny, seen) {
				return true
			}
		}
		return false
	}
	return judgment.date.isType(contextual)
}

// askerOf is who asks for a value, followed outward from it through the choices, literals, spreads and functions it is
// written in, and through a call of the language's own that hands it on, `instants.map(...)` or `Promise.resolve(...)`.
func (judgment *noDateJudgment) askerOf(value *ast.Node) dateAsker {
	isCarried := false
	var steps []placeStep
	asked := func(asker dateAsker, declarations []*ast.Node) dateAsker {
		if asker == libraryPropertyAsker && len(steps) == 0 && judgment.isWrittenDate(declarations) {
			return writtenDateAsker
		}
		if judgment.takesAnything(declarations, steps) {
			return noDateAsker
		}
		if isCarried {
			return carriedAsker
		}
		return asker
	}
	for current := value; current != nil; {
		outer := chosenInto(current)
		parent := outer.Parent
		if parent == nil {
			return noDateAsker
		}
		switch parent.Kind {
		case ast.KindCallExpression, ast.KindNewExpression:
			signature := judgment.signatureTaking(parent, outer)
			if signature == nil || judgment.isDatesOwnSignature(signature) {
				return noDateAsker
			}
			switch {
			case judgment.isInPackage(signature.Declaration()):
				parameter := parameterTaking(parent, outer, signature)
				if isRestParameter(parameter) && outer.Kind != ast.KindSpreadElement {
					steps = append(steps, placeStep{kind: heldStep})
				}
				return asked(packageAsker, parameter.Declarations())
			case !judgment.isInDefaultLibrary(signature.Declaration()):
				return noDateAsker
			case outer == chosenInto(value) && judgment.isLibraryDateParameter(parent, outer, signature):
				return packageAsker
			}
			if judgment.fillsMemberOf(parent, value) {
				return writtenDateAsker
			}
			isCarried = true
			steps = []placeStep{{kind: heldStep}}
			current = parent
		case ast.KindPropertyAssignment:
			owner, declarations := judgment.propertyOwner(parent.Parent, parent.Name())
			if owner != literalProperty {
				return askerOfOwner(owner, declarations, asked)
			}
			text, _ := propertyNameText(parent.Name())
			steps = append(steps, placeStep{kind: propertyStep, name: text})
			current = parent.Parent
		case ast.KindSpreadAssignment:
			current = parent.Parent
		case ast.KindArrayLiteralExpression:
			steps = append(steps, placeStep{kind: heldStep})
			current = parent
		case ast.KindJsxExpression:
			attribute := parent.Parent
			if attribute == nil || attribute.Kind != ast.KindJsxAttribute {
				return noDateAsker
			}
			owner, declarations := judgment.propertyOwner(attribute.Parent, attribute.Name())
			return askerOfOwner(owner, declarations, asked)
		case ast.KindArrowFunction:
			steps = append(steps, placeStep{kind: returnedStep})
			current = parent
		case ast.KindReturnStatement:
			made := ast.GetContainingFunction(parent)
			if made == nil {
				return noDateAsker
			}
			steps = append(steps, placeStep{kind: returnedStep})
			if made.Kind == ast.KindMethodDeclaration && made.Parent.Kind == ast.KindObjectLiteralExpression {
				owner, declarations := judgment.propertyOwner(made.Parent, made.Name())
				if owner != literalProperty {
					return askerOfOwner(owner, declarations, asked)
				}
				text, _ := propertyNameText(made.Name())
				steps = append(steps, placeStep{kind: propertyStep, name: text})
				made = made.Parent
			} else if made.Kind != ast.KindFunctionExpression && made.Kind != ast.KindArrowFunction {
				return noDateAsker
			}
			current = made
		case ast.KindBinaryExpression:
			if judgment.isLibraryPropertySet(parent, outer) {
				return asked(libraryPropertyAsker, nil)
			}
			return noDateAsker
		default:
			return noDateAsker
		}
	}
	return noDateAsker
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
func (judgment *noDateJudgment) signatureTaking(call *ast.Node, argument *ast.Node) *checker.Signature {
	if call.Expression() == argument {
		return nil
	}
	signature := judgment.ruleContext.TypeChecker.GetResolvedSignature(call)
	if signature == nil || signature.Declaration() == nil {
		return nil
	}
	return signature
}

// propertyOwnership is who declares the property a literal's key fills.
type propertyOwnership int

const (
	literalProperty propertyOwnership = iota // Nothing declares it but a literal, as an ORM's table is written.
	ourProperty                              // A type of ours declares it.
	libraryProperty                          // Only libraries declare it.
)

// askerOfOwner is who asks for the value of a property whose owner is known, with the libraries' declarations of it.
func askerOfOwner(
	owner propertyOwnership,
	declarations []*ast.Node,
	asked func(asker dateAsker, declarations []*ast.Node) dateAsker,
) dateAsker {
	if owner == libraryProperty {
		return asked(libraryPropertyAsker, declarations)
	}
	return noDateAsker
}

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
)

// takesAnything says whether the place a value stands in is written as a type parameter of a function's own that
// nothing bounds by Date, so the value types its place and not the other way round. declarations are the library's of
// the parameter or the property around the value, and steps lead from the value out to it.
func (judgment *noDateJudgment) takesAnything(declarations []*ast.Node, steps []placeStep) bool {
	typeChecker := judgment.ruleContext.TypeChecker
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
			if slices.ContainsFunc(alternatives, judgment.isFreeTypeParameter) {
				return true
			}
			if left == 0 {
				break
			}
			places = nil
			for _, alternative := range alternatives {
				places = append(places, judgment.stepInto(alternative, steps[left-1])...)
			}
		}
	}
	return false
}

// isFreeTypeParameter says whether a type is a function's own type parameter that nothing bounds by Date. A class's or
// an interface's is settled where a value of it was made, so it says what it takes.
func (judgment *noDateJudgment) isFreeTypeParameter(candidate *checker.Type) bool {
	if candidate.Flags()&checker.TypeFlagsTypeParameter == 0 || candidate.Symbol() == nil ||
		judgment.takesDate(candidate, false, map[*checker.Type]bool{}) {
		return false
	}
	for _, declaration := range candidate.Symbol().Declarations() {
		if declaration.Parent != nil && ast.IsFunctionLike(declaration.Parent) {
			return true
		}
	}
	return false
}

// stepInto are the types one step into a place, none where the place has no such step.
func (judgment *noDateJudgment) stepInto(place *checker.Type, step placeStep) []*checker.Type {
	typeChecker := judgment.ruleContext.TypeChecker
	switch step.kind {
	case propertyStep:
		if property := typeChecker.GetPropertyOfType(place, step.name); property != nil {
			return []*checker.Type{typeChecker.GetTypeOfSymbol(property)}
		}
	case heldStep:
		return judgment.heldBy(place)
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
func (judgment *noDateJudgment) heldBy(holder *checker.Type) []*checker.Type {
	if checker.ObjectFlagsOfType(holder)&checker.ObjectFlagsReference == 0 {
		return nil
	}
	return judgment.ruleContext.TypeChecker.GetTypeArguments(holder)
}

// isRestParameter says whether a parameter takes every argument past the others.
func isRestParameter(parameter *ast.Symbol) bool {
	return slices.ContainsFunc(parameter.Declarations(), func(declaration *ast.Node) bool {
		return declaration.Kind == ast.KindParameter && declaration.AsParameterDeclaration().DotDotDotToken != nil
	})
}

// propertyOwner is who declares the property name fills in an object literal or an element's attributes, looked for in
// each type a union of what the place takes offers. R2 takes its metadata as an object or as `Headers`, so their union
// has no such property and the object has. One of ours among them makes it ours. With a library's come its
// declarations.
func (judgment *noDateJudgment) propertyOwner(literal *ast.Node, name *ast.Node) (propertyOwnership, []*ast.Node) {
	text, isNamed := propertyNameText(name)
	if !isNamed {
		return literalProperty, nil
	}
	typeChecker := judgment.ruleContext.TypeChecker
	contextual := typeChecker.GetContextualType(literal, checker.ContextFlagsNone)
	owner := literalProperty
	var declarations []*ast.Node
	for _, alternative := range type_checking.ContextualUnionAlternatives(typeChecker, contextual) {
		property := typeChecker.GetPropertyOfType(alternative, text)
		switch judgment.ownerOf(property) {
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
func (judgment *noDateJudgment) ownerOf(property *ast.Symbol) propertyOwnership {
	if property == nil {
		return literalProperty
	}
	owner := literalProperty
	for _, declaration := range property.Declarations() {
		switch {
		case judgment.isInPackage(declaration) || judgment.isInDefaultLibrary(declaration):
			owner = libraryProperty
		case ast.IsObjectLiteralElement(declaration):
		default:
			return ourProperty
		}
	}
	return owner
}

// isLibraryPropertySet says whether an assignment sets a property only libraries declare, `input.Expires = value`, and
// value is what it is set to or the property itself.
func (judgment *noDateJudgment) isLibraryPropertySet(assignment *ast.Node, value *ast.Node) bool {
	if assignment.Kind != ast.KindBinaryExpression {
		return false
	}
	binary := assignment.AsBinaryExpression()
	if binary.OperatorToken.Kind != ast.KindEqualsToken || (binary.Left != value && binary.Right != value) {
		return false
	}
	target := ast.SkipParentheses(binary.Left)
	if target.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	return judgment.ownerOf(judgment.ruleContext.TypeChecker.GetSymbolAtLocation(target.Name())) == libraryProperty
}

// isInPackage says whether a declaration sits in a file the compiler found by searching node_modules.
func (judgment *noDateJudgment) isInPackage(declaration *ast.Node) bool {
	file := ast.GetSourceFileOfNode(declaration)
	return file != nil && judgment.program.IsSourceFileFromExternalLibrary(file)
}

// isInDefaultLibrary says whether a declaration sits in the language's own library.
func (judgment *noDateJudgment) isInDefaultLibrary(declaration *ast.Node) bool {
	file := ast.GetSourceFileOfNode(declaration)
	return file != nil && rule.IsSourceFileDefaultLibrary(judgment.program, file)
}

// parameterTaking is the parameter of a call's signature that takes argument, a rest one for each argument past the
// others, and the empty symbol where none does.
func parameterTaking(call *ast.Node, argument *ast.Node, signature *checker.Signature) *ast.Symbol {
	parameters := signature.Parameters()
	for position, each := range call.Arguments() {
		switch {
		case each != argument:
		case position < len(parameters):
			return parameters[position]
		case signature.HasRestParameter():
			return parameters[len(parameters)-1]
		}
	}
	return &ast.Symbol{}
}

// isLibraryDateParameter says whether the parameter of the language's own function that argument is handed to is
// written with the global Date, as Intl's `format` is. A list's `push` is written with its type parameter, so
// `ourDates.push(day)` is none though ours are Dates.
func (judgment *noDateJudgment) isLibraryDateParameter(
	call *ast.Node,
	argument *ast.Node,
	signature *checker.Signature,
) bool {
	declarations := parameterTaking(call, argument, signature).Declarations()
	for _, declaration := range declarations {
		if !judgment.namesDate(declaration.Type()) {
			return false
		}
	}
	return len(declarations) > 0
}

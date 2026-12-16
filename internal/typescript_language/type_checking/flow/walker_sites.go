// Package flow finds every place a value of one type is put into a slot of another, and relates the two
// part by part.
//
// Three soundness rules ask the same question at the same places (#drbrp8c): adamic/invariant-mutable,
// adamic/nominal-class and adamic/no-optional-widening. tsc accepts `Dog[]` where `Animal[]` is wanted,
// a `DogShelter` where an `AnimalShelter` is, and `{ x }` where `{ x; y?: number }` is, and each is a
// runtime TypeError once the wider name is written through or read from. The places are the ones
// no-unsafe-assignment, -argument and -return already enumerate, so they live here once rather than
// three times with three opinions about what a site is.
package flow

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// Site is one place a value flows into a slot: Node is the expression whose value it is, and where a
// finding is reported; Source is that expression's type and Target the slot's.
type Site struct {
	Node   *ast.Node
	Source *checker.Type
	Target *checker.Type

	// Fresh is a source nobody else holds: an object or array literal, written in place, or a conditional
	// choosing between them. Nothing can write into it through another name, so it is no hole at its own
	// level (probe h11), and its parts are sites of their own (each property and element), so a rule judges
	// its top and does not descend.
	Fresh bool

	// NewContainer is a source made by this expression whose parts were not: `new Map()`, `items.map(...)`,
	// `Object.values(...)`. Nobody else holds the container, so its own slots are no hole, and what it holds
	// may still be shared, so the walk goes on into it with the container's slots read-only. Measured on our
	// four consumers, most of what invariant-mutable reported before this was an array a `.map` had just
	// built, seen as a wider array (#drbrp8c).
	NewContainer bool

	// Overridden are the target's own properties the value does not reach: a spread's, written again after it
	// in the literal (`{ ...holder, pets: [] }`), whose value is the later one's. The walk does not pair them at
	// the top.
	Overridden []string

	// FreshElements is a NewContainer whose elements were made here too: a `.map` whose callback returns only
	// fresh literals. The elements' own slots are no one else's either, and what they hold may still be shared.
	FreshElements bool

	// Method is an object literal's method (offerMethod). Like Spread, it is invariant-mutable's alone.
	Method bool

	// Spread is a spread into a literal (offerSpread). It is invariant-mutable's: no-optional-widening and
	// nominal-class read a target's properties whole, past Overridden, and whether a spread is a hole of theirs
	// is not measured yet, so they pass it by.
	Spread bool

	// Awaited is a return in an async function (offerAwaited), handed only to a rule that asks for it
	// (ListenOptions.AwaitedReturns).
	Awaited bool

	// Generator is a return in a generator, async or not (offerGeneratorReturn), handed only to a rule that asks for
	// it (ListenOptions.GeneratorReturns).
	Generator bool
}

// siteFinders is, by node kind, what offers the sites at a node of that kind into the walker's sites.
var siteFinders = map[ast.Kind]func(walker *Walker, node *ast.Node){
	ast.KindVariableDeclaration: func(walker *Walker, node *ast.Node) {
		declaration := node.AsVariableDeclaration()
		walker.annotated(declaration.Type, declaration.Initializer)
	},
	ast.KindPropertyDeclaration: func(walker *Walker, node *ast.Node) {
		declaration := node.AsPropertyDeclaration()
		walker.annotated(declaration.Type, declaration.Initializer)
	},
	ast.KindParameter: func(walker *Walker, node *ast.Node) {
		parameter := node.AsParameterDeclaration()
		walker.annotated(parameter.Type, parameter.Initializer)
	},
	ast.KindBinaryExpression: func(walker *Walker, node *ast.Node) {
		binary := node.AsBinaryExpression()
		if binary.OperatorToken == nil || binary.OperatorToken.Kind != ast.KindEqualsToken || binary.Left == nil {
			return
		}
		left := ast.SkipParentheses(binary.Left)
		// A literal on the left is a destructuring pattern: each target in it is a slot of its own.
		if left.Kind == ast.KindObjectLiteralExpression || left.Kind == ast.KindArrayLiteralExpression {
			walker.destructured(left, binary.Right, walker.typeChecker.GetTypeAtLocation(binary.Right))
			return
		}
		walker.offer(binary.Right, walker.typeChecker.GetTypeAtLocation(binary.Left))
	},
	ast.KindCallExpression: (*Walker).arguments,
	ast.KindNewExpression: func(walker *Walker, node *ast.Node) {
		if node.AsNewExpression().Arguments == nil {
			return
		}
		walker.arguments(node)
	},
	ast.KindReturnStatement: func(walker *Walker, node *ast.Node) {
		expression := node.AsReturnStatement().Expression
		if expression == nil {
			return
		}
		walker.returned(type_checking.GetParentFunctionNode(node), expression)
	},
	ast.KindArrowFunction: func(walker *Walker, node *ast.Node) {
		body := node.AsArrowFunction().Body
		if body == nil || ast.IsBlock(body) {
			return
		}
		walker.returned(node, body)
	},
	ast.KindPropertyAssignment: func(walker *Walker, node *ast.Node) {
		if IsDestructuringTarget(node.Parent) {
			return
		}
		walker.contextual(node.AsPropertyAssignment().Initializer)
	},
	ast.KindShorthandPropertyAssignment: func(walker *Walker, node *ast.Node) {
		if IsDestructuringTarget(node.Parent) ||
			node.AsShorthandPropertyAssignment().ObjectAssignmentInitializer != nil {
			return
		}
		name := node.Name()
		if name == nil {
			return
		}
		// The key and the value are one identifier: its contextual type is the property's slot and
		// its type is the value put there, which no-unsafe-assignment reads the same way.
		walker.offer(name, checker.CheckerGetContextualType(walker.typeChecker, name, checker.ContextFlagsNone))
	},
	ast.KindArrayLiteralExpression: func(walker *Walker, node *ast.Node) {
		if IsDestructuringTarget(node) {
			return
		}
		for _, element := range node.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind == ast.KindSpreadElement || element.Kind == ast.KindOmittedExpression {
				continue
			}
			walker.contextual(element)
		}
	},
	ast.KindMethodDeclaration:       (*Walker).offerMethod,
	ast.KindSpreadAssignment:        (*Walker).offerSpread,
	ast.KindSpreadElement:           (*Walker).offerSpread,
	ast.KindAsExpression:            (*Walker).offerUpcast,
	ast.KindTypeAssertionExpression: (*Walker).offerUpcast,
}

// Listeners returns the listeners that find every site in the walker's file and hand each to visit.
//
// The sites:
//
//	const x: T = e            the annotation
//	x = e                     the assigned-to expression's type
//	[a, { b }] = e            each target of the pattern, with the part of e it receives
//	class { p: T = e }        the annotation
//	f(x: T = e)               the annotation, and a defaulted binding element likewise
//	f(e), new C(e)            the argument's contextual type: the resolved parameter, instantiated
//	return e, (): T => e      the function's annotated return type; an unannotated function has no
//	                          slot to compare against, an async one's is the awaited type of its
//	                          annotation, and a generator's is its annotation's TReturn, each
//	                          handed only to a rule that asks (ListenOptions)
//	{ p: e }, { p }, [e]      the contextual type of the property or element
//	{ ...e }, [...e]          the literal's contextual type, as a new container: the literal's own slots are
//	                          new, and what they hold is e's
//	e as T, <T>e              an upcast: e's type is assignable to T and not T itself
//
// A site whose source and target are the same type is never handed over: nothing below can differ, and
// it is the overwhelmingly common case. JSX attributes are not sites yet, since JSX is no part of Adamic
// 0.1; their contextual type is the same question and the obvious next listener.
//
// Every rule listening shares the file's walker (WalkerFor), and every listener reaching a node is called
// before the walk moves on, so the first rule there finds the node's sites and the others read them. Each
// rule finding them again asked the checker for every source three times, and an object literal's type is
// built anew on every ask (#m6tyg79). One listener serves every kind, so a rule costs a file one closure.
func (walker *Walker) Listeners(visit func(Site)) rule.Listeners {
	return walker.ListenersWith(ListenOptions{}, visit)
}

// ListenOptions widens the sites one rule is handed past what every rule's listeners hand.
type ListenOptions struct {
	// AwaitedReturns hands over a return in an async function, against the awaited type of the function's
	// annotated return (offerAwaited): `async (): Promise<Result> => ({ success: true })` puts a plain object
	// where a Result is promised, as the sync form does (#smy9zjy). nominal-class asks for it, and so do
	// invariant-mutable, whose `async (): Promise<Animal[]> => dogs` hands a caller the dogs array as a wider one, and
	// no-optional-widening, whose narrow value returned as a promise of a wider type hides its keys, and
	// no-indexed-access-write, whose `Promise<T['value']>` hands a caller a concrete number (#12qds7t). A rule that
	// doesn't is one whose hole through the promise is not measured yet.
	AwaitedReturns bool

	// GeneratorReturns hands over a return in a generator, against the TReturn of the function's annotated return
	// (offerGeneratorReturn): `function* steps(): Generator<number, Result> { return { success: true }; }` puts a
	// plain object where a Result is named, the hole AwaitedReturns closes for an async function (#1qjnv19). A
	// separate option, since a sync generator's slot is no awaited type. nominal-class asks for it, and the other rules
	// don't yet, for AwaitedReturns' reason.
	GeneratorReturns bool
}

// ListenersWith is Listeners with options.
func (walker *Walker) ListenersWith(options ListenOptions, visit func(Site)) rule.Listeners {
	if walker.typeChecker == nil {
		return nil
	}
	listener := func(node *ast.Node) {
		if walker.sitesNode != node {
			walker.sites = walker.sites[:0]
			siteFinders[node.Kind](walker, node)
			walker.sitesNode = node
		}
		for _, site := range walker.sites {
			if site.Awaited && !options.AwaitedReturns || site.Generator && !options.GeneratorReturns {
				continue
			}
			visit(site)
		}
	}
	listeners := make(rule.Listeners, len(siteFinders))
	for kind := range siteFinders {
		listeners[kind] = listener
	}
	return listeners
}

// offer adds the site of expression flowing into target, unless the two are one type or the target has no
// object part or generic indexed access, where no judge can rule (see Judge). The target is read first so such a site
// never asks the checker for its source.
func (walker *Walker) offer(expression *ast.Node, target *checker.Type) {
	if expression == nil || target == nil || !walker.hasObjectPart(target) {
		return
	}
	source := walker.typeChecker.GetTypeAtLocation(expression)
	if source == nil || source == target {
		return
	}
	walker.sites = append(
		walker.sites,
		Site{Node: expression, Source: source, Target: target, Fresh: isFresh(expression),
			NewContainer: isNewContainer(expression)},
	)
}

// offerPart adds the site of a part of node's value flowing into target, when the part has no expression of its
// own: `[animals] = pair` puts pair's first element into animals, reported at pair.
func (walker *Walker) offerPart(node *ast.Node, source *checker.Type, target *checker.Type) {
	if node == nil || source == nil || target == nil || source == target || !walker.hasObjectPart(target) {
		return
	}
	walker.sites = append(walker.sites, Site{Node: node, Source: source, Target: target})
}

/*
 * destructured offers each target of an assignment pattern with the part of the value it receives (#gvzdft9):
 * `[all] = pair` puts pair's first element into all as surely as `all = pair[0]` does, and pushing a cat through
 * all then fills the dogs pair held (a TypeError in Node). An element pairs by position and a property by name,
 * read off the value's type, and the site is reported at the value.
 *
 * Only a value that is no literal. A literal's own elements and properties are contextually typed by the pattern,
 * so the ArrayLiteralExpression and PropertyAssignment finders already offer each of them, with everything below
 * it and past a spread too: `[all] = [dogs]` was always reported. A rest element or spread takes an array or
 * object of what is left, no one part, and is not paired. A default (`[a = d] = ...`) is an assignment of its
 * own, which the BinaryExpression finder offers.
 */
func (walker *Walker) destructured(pattern *ast.Node, value *ast.Node, valueType *checker.Type) {
	if kind := ast.SkipParentheses(
		value,
	).Kind; kind == ast.KindArrayLiteralExpression || kind == ast.KindObjectLiteralExpression {
		return
	}
	walker.destructuredParts(pattern, value, valueType)
}

// destructuredParts offers the targets of pattern with the parts of valueType, reported at value.
func (walker *Walker) destructuredParts(pattern *ast.Node, value *ast.Node, valueType *checker.Type) {
	unwrapped := ast.SkipParentheses(pattern)
	switch unwrapped.Kind {
	case ast.KindArrayLiteralExpression:
		for index, element := range unwrapped.AsArrayLiteralExpression().Elements.Nodes {
			if element.Kind == ast.KindSpreadElement {
				return
			}
			if element.Kind != ast.KindOmittedExpression {
				walker.destructuredTarget(element, value, walker.destructuredElement(valueType, index))
			}
		}
	case ast.KindObjectLiteralExpression:
		for _, property := range unwrapped.AsObjectLiteralExpression().Properties.Nodes {
			var name *ast.Node
			var target *ast.Node
			switch property.Kind {
			case ast.KindPropertyAssignment:
				name, target = property.Name(), property.AsPropertyAssignment().Initializer
			case ast.KindShorthandPropertyAssignment:
				name, target = property.Name(), property.Name()
			default:
				// A spread assignment takes the rest, no one property.
				continue
			}
			if name == nil || name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral {
				continue
			}
			walker.destructuredTarget(target, value, walker.destructuredProperty(valueType, name.Text()))
		}
	}
}

// destructuredTarget offers one target of a pattern: a nested pattern is destructured again with its part's
// type, and anything else is a slot the part is put into.
func (walker *Walker) destructuredTarget(target *ast.Node, value *ast.Node, partType *checker.Type) {
	// The target without its parentheses or its default.
	unwrapped := ast.SkipParentheses(target)
	if unwrapped.Kind == ast.KindBinaryExpression &&
		unwrapped.AsBinaryExpression().OperatorToken.Kind == ast.KindEqualsToken {
		unwrapped = ast.SkipParentheses(unwrapped.AsBinaryExpression().Left)
	}
	if unwrapped.Kind == ast.KindArrayLiteralExpression || unwrapped.Kind == ast.KindObjectLiteralExpression {
		walker.destructuredParts(unwrapped, value, partType)
		return
	}
	walker.offerPart(value, partType, walker.typeChecker.GetTypeAtLocation(unwrapped))
}

// destructuredElement is the element at index of an array or tuple value's type.
func (walker *Walker) destructuredElement(valueType *checker.Type, index int) *checker.Type {
	switch {
	case valueType == nil:
		return nil
	case checker.IsTupleType(valueType):
		return walker.typeArgument(valueType, index)
	case checker.CheckerIsArrayType(walker.typeChecker, valueType):
		return walker.typeArgument(valueType, 0)
	}
	return nil
}

// destructuredProperty is the type of the property name of an object value's type.
func (walker *Walker) destructuredProperty(valueType *checker.Type, name string) *checker.Type {
	if valueType == nil || valueType.Flags()&checker.TypeFlagsObject == 0 {
		return nil
	}
	property := checker.CheckerGetPropertyOfType(walker.typeChecker, valueType, name)
	if property == nil {
		return nil
	}
	return checker.CheckerGetTypeOfSymbol(walker.typeChecker, property)
}

func (walker *Walker) annotated(typeNode *ast.Node, expression *ast.Node) {
	if typeNode == nil || expression == nil {
		return
	}
	walker.offer(expression, checker.CheckerGetTypeFromTypeNode(walker.typeChecker, typeNode))
}

func (walker *Walker) contextual(expression *ast.Node) {
	walker.offer(
		expression,
		checker.CheckerGetContextualType(walker.typeChecker, expression, checker.ContextFlagsNone),
	)
}

func (walker *Walker) returned(function *ast.Node, expression *ast.Node) {
	if function == nil || function.Type() == nil {
		return
	}
	flags := ast.GetFunctionFlags(function)
	annotated := checker.CheckerGetReturnTypeFromAnnotation(walker.typeChecker, function)
	switch {
	case flags&ast.FunctionFlagsGenerator != 0:
		walker.offerGeneratorReturn(expression, annotated, flags)
	case flags&ast.FunctionFlagsAsync != 0:
		walker.offerAwaited(expression, annotated)
	default:
		walker.offer(expression, annotated)
	}
}

/*
 * offerAwaited adds the site of a return in an async function, as tsc checks it: the awaited type of the returned
 * value put into the awaited type of the annotated return (unwrapReturnType), each the checker's own awaited type, so
 * a `Promise<Result>` is a Result slot however the promise is spelled or aliased, and `return await value` and
 * `return value` are the same site. A value's awaited type is the value's own when it is no thenable, and `await` of
 * a literal is as fresh as the literal. A target the checker can't await, a thenable whose `then` takes no callback,
 * is no site.
 */
func (walker *Walker) offerAwaited(expression *ast.Node, annotated *checker.Type) {
	if expression == nil || annotated == nil {
		return
	}
	target := checker.CheckerGetAwaitedType(walker.typeChecker, annotated)
	walker.offerReturned(expression, target, true, Site{Awaited: true})
}

/*
 * offerGeneratorReturn adds the site of a return in a generator, as tsc checks it (unwrapReturnType): the returned
 * value put into the TReturn the checker reads from the annotation's iteration types, so `Generator<number, Result>`,
 * `Iterator<number, Result>` and an alias of either are one Result slot, and nothing matches the name `Generator`. An
 * async generator's TReturn is awaited, and so is its returned value, as an async function's is. An annotation the
 * checker reads no iteration types from is its error type, which has no object part, and is no site. A `yield` is a
 * slot of its own, which no site reads yet.
 */
func (walker *Walker) offerGeneratorReturn(expression *ast.Node, annotated *checker.Type, flags ast.FunctionFlags) {
	if expression == nil || annotated == nil {
		return
	}
	target := checker.CheckerUnwrapReturnType(walker.typeChecker, annotated, flags)
	walker.offerReturned(expression, target, flags&ast.FunctionFlagsAsync != 0, Site{Generator: true})
}

// offerReturned adds the site of a returned value flowing into target, the slot its function's annotation gives
// it, with the value awaited first when awaited is set. marks is the site's Awaited or Generator, which say which
// rules it is handed to.
func (walker *Walker) offerReturned(expression *ast.Node, target *checker.Type, awaited bool, marks Site) {
	if target == nil || !walker.hasObjectPart(target) {
		return
	}
	source := walker.typeChecker.GetTypeAtLocation(expression)
	if source != nil && awaited {
		source = checker.CheckerGetAwaitedType(walker.typeChecker, source)
	}
	if source == nil || source == target {
		return
	}
	operand := ast.SkipParentheses(expression)
	if operand.Kind == ast.KindAwaitExpression {
		operand = operand.Expression()
	}
	walker.sites = append(
		walker.sites,
		Site{Node: expression, Source: source, Target: target, Fresh: isFresh(operand),
			NewContainer: isNewContainer(operand), Awaited: marks.Awaited, Generator: marks.Generator},
	)
}

func (walker *Walker) arguments(call *ast.Node) {
	for index, argument := range call.Arguments() {
		if argument.Kind == ast.KindSpreadElement {
			continue
		}
		walker.offer(argument, checker.CheckerGetContextualTypeForArgumentAtIndex(walker.typeChecker, call, index))
	}
}

/*
 * offerMethod hands over an object literal's method against the property the literal's contextual type gives
 * it (#gvzdft9 shape 5): `const sink: Sink = { put(dog: Dog) { ... } }` is a fresh literal, judged at its top
 * only, so its method was never related to Sink's `put(animal: Animal)`. A method written as a property
 * (`put: (dog) => ...`) is a PropertyAssignment the contextual finder already offers.
 */
func (walker *Walker) offerMethod(node *ast.Node) {
	literal, name := node.Parent, node.Name()
	if literal == nil ||
		literal.Kind != ast.KindObjectLiteralExpression ||
		name == nil ||
		IsDestructuringTarget(literal) {
		return
	}
	if name.Kind != ast.KindIdentifier && name.Kind != ast.KindStringLiteral {
		return
	}
	contextual := checker.CheckerGetContextualType(walker.typeChecker, literal, checker.ContextFlagsNone)
	if contextual == nil || contextual.Flags()&checker.TypeFlagsObject == 0 {
		return
	}
	property := checker.CheckerGetPropertyOfType(walker.typeChecker, contextual, name.Text())
	if property == nil {
		return
	}
	target := checker.CheckerGetTypeOfSymbol(walker.typeChecker, property)
	source := walker.typeChecker.GetTypeAtLocation(node)
	if source == nil || target == nil || source == target || !walker.hasObjectPart(target) {
		return
	}
	walker.sites = append(walker.sites, Site{Node: name, Source: source, Target: target, Method: true})
}

/*
 * offerSpread hands over a spread into an object or array literal (#gvzdft9): `{ ...holder }` copies holder's
 * properties, not what they hold, so `view.pets` is holder's own array, and a Cat pushed through a wider view
 * fills it (six-interface.tgz's s3; `[...pens]` shares pens' inner arrays the same way, s3b). The literal was
 * judged at its top only, as fresh, so nothing below a spread was. The spread's value is related to the literal's
 * contextual type as a new container: the literal's own slots are new, and the walk goes on into what they hold.
 * A property written again after an object spread holds the later value, so it is not paired (s3c: sound in
 * Node). A spread in a call's arguments or in a destructuring pattern is no literal's.
 */
func (walker *Walker) offerSpread(node *ast.Node) {
	literal := node.Parent
	if literal == nil ||
		literal.Kind != ast.KindObjectLiteralExpression && literal.Kind != ast.KindArrayLiteralExpression ||
		IsDestructuringTarget(literal) {
		return
	}
	expression := node.Expression()
	target := checker.CheckerGetContextualType(walker.typeChecker, literal, checker.ContextFlagsNone)
	if expression == nil || target == nil || !walker.hasObjectPart(target) || isFresh(expression) {
		return
	}
	source := walker.typeChecker.GetTypeAtLocation(expression)
	if source == nil || source == target {
		return
	}
	var overridden []string
	if literal.Kind == ast.KindObjectLiteralExpression {
		overridden = walker.writtenAfter(literal, node)
	}
	walker.sites = append(walker.sites, Site{Node: expression, Source: source, Target: target, NewContainer: true,
		FreshElements: mapsToFresh(expression), Overridden: overridden, Spread: true})
}

/*
 * mapsToFresh is a `.map` whose callback returns only fresh literals, so the array it builds holds objects
 * nobody else does: `[...rows.map((row) => ({ section: 'doctrine' }))]` seen as a wider row type writes into a
 * row made a moment ago. Measured on the consumers, 10 of the first 30 spread findings were this shape. A
 * callback returning anything else may return what someone holds (`.map((row) => row)`, any `.filter`).
 */
func mapsToFresh(expression *ast.Node) bool {
	returned := mapReturns(expression)
	if len(returned) == 0 {
		return false
	}
	for _, expression := range returned {
		if !isFresh(expression) {
			return false
		}
	}
	return true
}

// mapReturns is what a `.map` call's inline callback returns, each return's expression, or nil when expression is no
// such call or a return has none. A callback with no return returns nothing it could share, but builds no element.
func mapReturns(expression *ast.Node) []*ast.Node {
	unwrapped := ast.SkipParentheses(expression)
	if unwrapped.Kind != ast.KindCallExpression {
		return nil
	}
	callee := ast.SkipParentheses(unwrapped.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression || callee.AsPropertyAccessExpression().Name().Text() != "map" {
		return nil
	}
	arguments := unwrapped.Arguments()
	if len(arguments) == 0 {
		return nil
	}
	callback := ast.SkipParentheses(arguments[0])
	if callback.Kind != ast.KindArrowFunction && callback.Kind != ast.KindFunctionExpression {
		return nil
	}
	body := callback.Body()
	if body == nil {
		return nil
	}
	if !ast.IsBlock(body) {
		return []*ast.Node{body}
	}
	var returned []*ast.Node
	complete := true
	ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
		expression := statement.AsReturnStatement().Expression
		if expression == nil {
			complete = false
		}
		returned = append(returned, expression)
		return !complete
	})
	if !complete {
		return nil
	}
	return returned
}

// writtenAfter is the names an object literal writes after spread: its own properties by name, and a later
// spread's properties that are not optional, which surely overwrite.
func (walker *Walker) writtenAfter(literal *ast.Node, spread *ast.Node) []string {
	properties := literal.AsObjectLiteralExpression().Properties.Nodes
	var names []string
	for _, property := range properties[slices.Index(properties, spread)+1:] {
		if property.Kind == ast.KindSpreadAssignment {
			if later := walker.typeChecker.GetTypeAtLocation(
				property.Expression(),
			); later != nil && later.Flags()&checker.TypeFlagsObject != 0 {
				for _, symbol := range checker.CheckerGetPropertiesOfType(walker.typeChecker, later) {
					if symbol.Flags()&ast.SymbolFlagsOptional == 0 {
						names = append(names, symbol.Name())
					}
				}
			}
			continue
		}
		if name := property.Name(); name != nil &&
			(name.Kind == ast.KindIdentifier || name.Kind == ast.KindStringLiteral) {
			names = append(names, name.Text())
		}
	}
	return names
}

// offerUpcast hands over a cast that only widens. A downcast is no flow at all, since the value is not
// being put anywhere wider, and adamic/no-unchecked-cast judges it. `as const` names no slot.
func (walker *Walker) offerUpcast(node *ast.Node) {
	typeNode := node.Type()
	if typeNode == nil || ast.IsConstTypeReference(typeNode) {
		return
	}
	expression := node.Expression()
	target := checker.CheckerGetTypeFromTypeNode(walker.typeChecker, typeNode)
	if target == nil || !walker.hasObjectPart(target) {
		return
	}
	source := walker.typeChecker.GetTypeAtLocation(expression)
	if source == nil || !walker.IsAssignable(source, target) {
		return
	}
	walker.offer(expression, target)
}

// hasObjectPart is a type the walk can relate parts of: an object type, a union with one among its
// members, a generic indexed access, an intersection with an array, tuple or container member, or a type parameter
// whose constraint has one (#53w68gt). A union's members are never
// unions, and a type parameter's base constraint is never a type parameter, so this goes at most two deep.
func (walker *Walker) hasObjectPart(subjectType *checker.Type) bool {
	switch {
	case subjectType.Flags()&checker.TypeFlagsObject != 0:
		return true
	case IsTypeParameterIndexedAccess(subjectType):
		// A generic indexed slot can hold a primitive and still vary with the caller (#xzpba0r).
		return true
	case subjectType.Flags()&checker.TypeFlagsUnion != 0:
		return slices.ContainsFunc(subjectType.Types(), walker.hasObjectPart)
	case subjectType.Flags()&checker.TypeFlagsIntersection != 0:
		// Only the members a walk pairs; see relate. An object member counts unless a primitive one makes it
		// a brand (#b9a0wgy).
		return slices.ContainsFunc(subjectType.Types(), walker.isSlotContainer) ||
			(!hasPrimitiveMember(subjectType) &&
				slices.ContainsFunc(subjectType.Types(), func(member *checker.Type) bool {
					return member.Flags()&checker.TypeFlagsObject != 0
				}))
	case subjectType.Flags()&checker.TypeFlagsTypeParameter != 0:
		constraint := checker.CheckerGetBaseConstraintOfType(walker.typeChecker, subjectType)
		return constraint != nil && constraint != subjectType && walker.hasObjectPart(constraint)
	}
	return false
}

// isFresh is an expression whose value is made right here: an object or array literal, parenthesized or
// not, or a conditional whose branches each are one or are nothing (`undefined`, `null`).
func isFresh(expression *ast.Node) bool {
	unwrapped := ast.SkipParentheses(expression)
	switch unwrapped.Kind {
	case ast.KindObjectLiteralExpression, ast.KindArrayLiteralExpression:
		return true
	case ast.KindConditionalExpression:
		conditional := unwrapped.AsConditionalExpression()
		return isFreshOrNothing(conditional.WhenTrue) && isFreshOrNothing(conditional.WhenFalse)
	}
	return false
}

func isFreshOrNothing(expression *ast.Node) bool {
	unwrapped := ast.SkipParentheses(expression)
	switch {
	case unwrapped.Kind == ast.KindNullKeyword:
		return true
	case unwrapped.Kind == ast.KindIdentifier && unwrapped.Text() == "undefined":
		return true
	}
	return isFresh(unwrapped)
}

// newArrayMethods are the library methods that return an array they just built, never the receiver or
// anything else already held. `sort` and `reverse` return the receiver and are not here.
var newArrayMethods = map[string]bool{
	"map": true, "filter": true, "slice": true, "concat": true, "flat": true, "flatMap": true,
	"toSorted": true, "toReversed": true, "toSpliced": true, "with": true,
}

// newArrayFunctions are the library calls on a global that return a container they just built.
var newArrayFunctions = map[string]map[string]bool{
	"Array":  {"from": true, "of": true},
	"Object": {"keys": true, "values": true, "entries": true, "fromEntries": true},
}

// isNewContainer is an expression that builds a container its parts were not built with: a `new`, or a
// call to a library method or function that returns a new array. Judged by name, so a user method named
// `map` that returns something it holds would read as new; the names are the library's, and a project
// that reuses them for a shared value is the rare case this accepts.
func isNewContainer(expression *ast.Node) bool {
	unwrapped := ast.SkipParentheses(expression)
	switch unwrapped.Kind {
	case ast.KindNewExpression:
		return true
	case ast.KindCallExpression:
		callee := ast.SkipParentheses(unwrapped.Expression())
		if callee.Kind != ast.KindPropertyAccessExpression {
			return false
		}
		access := callee.AsPropertyAccessExpression()
		name := access.Name().Text()
		if receiver := ast.SkipParentheses(access.Expression); receiver.Kind == ast.KindIdentifier {
			if functions, isGlobal := newArrayFunctions[receiver.Text()]; isGlobal {
				return functions[name]
			}
		}
		return newArrayMethods[name]
	}
	return false
}

// IsDestructuringTarget is a literal standing for a destructuring pattern on the left of an `=`, directly
// or nested inside another literal that is. Its properties and elements are targets a value is put into, not
// values of their own, so destructured offers them rather than the literal finders.
func IsDestructuringTarget(node *ast.Node) bool {
	for current := node; current != nil; {
		parent := current.Parent
		if parent == nil {
			return false
		}
		switch parent.Kind {
		case ast.KindBinaryExpression:
			binary := parent.AsBinaryExpression()
			return binary.OperatorToken != nil && binary.OperatorToken.Kind == ast.KindEqualsToken &&
				binary.Left == current
		case ast.KindPropertyAssignment, ast.KindShorthandPropertyAssignment, ast.KindParenthesizedExpression,
			ast.KindArrayLiteralExpression, ast.KindObjectLiteralExpression, ast.KindSpreadElement,
			ast.KindSpreadAssignment:
			current = parent
		case ast.KindForOfStatement, ast.KindForInStatement:
			return parent.Initializer() == current
		default:
			return false
		}
	}
	return false
}

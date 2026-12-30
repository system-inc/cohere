package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// A name a pattern takes is judged as its dotted form is: `const { stops } = route` as `const stops =
// route.stops`, `const [first] = list` as `list[0]`, `const [, ...others] = list` as `list.slice(1)`. Where that form
// isn't followed, the name isn't either.

// callerDataMutationUnpatterned is where one element of a pattern takes its value from, for what lies depth elements
// down in it by way of property: the whole its pattern takes apart, which is the variable or an element around it, or
// what is written out in its place. The whole may be a callback's parameter too, for a value that is handed to a helper
// (callerDataMutationTakenFrom). A pattern in any other parameter never comes here, since the names in it are the
// parameter's own (correctnessNoCallerDataMutationParameterOf).
//
// Empty where nothing says that it's the caller's: a host's property is no data, and the list or the object `...rest`
// makes is new. A value that is handed to a helper is followed by more ways than one written where it stands, as
// callerDataMutationHandedSource has it: by a default too, by what `...rest` still shares out of an object, and by an
// element of anything that gives them one by one, such as a Set.
func callerDataMutationUnpatterned(
	ruleContext rule.Context,
	program rule.Program,
	element *ast.Node,
	depth int,
	property string,
	isHandedOver bool,
) []callerDataMutationHanded {
	var sources []callerDataMutationHanded
	if usual := element.Initializer(); usual != nil {
		if !isHandedOver {
			return nil
		}
		sources = callerDataMutationOneOf(depth, property, usual)
	}
	if places := callerDataMutationKnownPlaces(ruleContext, element); len(places) != 0 {
		return append(sources, callerDataMutationOneOf(depth, property, places...)...)
	}
	whole := element.Parent.Parent
	isInList := element.Parent.Kind == ast.KindArrayBindingPattern
	if isInList && !isHandedOver && !callerDataMutationTakesListApart(ruleContext, element.Parent) {
		return nil
	}
	if element.AsBindingElement().DotDotDotToken != nil {
		if depth == 0 && (isInList || property == "") || !isInList && !isHandedOver {
			return nil
		}
		return []callerDataMutationHanded{callerDataMutationCopyOf(whole, depth, property)}
	}
	if isInList {
		return append(sources, callerDataMutationPartOf(whole, depth+1, ""))
	}
	if !callerDataMutationTakesData(ruleContext, program, element) {
		return sources
	}
	if taken, isNamed := ast.TryGetTextOfPropertyName(element.PropertyNameOrName()); isNamed {
		return append(sources, callerDataMutationPartOf(whole, depth, taken))
	}
	return append(sources, callerDataMutationPartOf(whole, depth+1, ""))
}

// callerDataMutationIsRestItself says whether what lies depth elements down in a name by way of property is the list or
// the object that `...rest` makes, and nothing of what's in it, which the caller has as well. It's as new in a
// parameter's own pattern, `function deal([first, ...rest]: CardType[])`, as in any other, and so is the list of a
// parameter that takes every argument, `function newest(...cards: CardType[])`.
func callerDataMutationIsRestItself(ruleContext rule.Context, symbol *ast.Symbol, depth int, property string) bool {
	return depth == 0 && property == "" && slices.ContainsFunc(
		rule.DeclarationsIn(ruleContext.SourceFile, symbol),
		func(declaration *ast.Node) bool {
			return type_checking.IsRestParameterDeclaration(declaration) ||
				declaration.Kind == ast.KindBindingElement && declaration.AsBindingElement().DotDotDotToken != nil
		},
	)
}

// callerDataMutationLoopedOver is what a `for...of` goes through where a variable stands in its head, nil for any other
// variable.
func callerDataMutationLoopedOver(variable *ast.Node) *ast.Node {
	if loop := variable.Parent.Parent; loop != nil && loop.Kind == ast.KindForOfStatement {
		return loop.AsForInOrOfStatement().Expression
	}
	return nil
}

// callerDataMutationKnownPlaces are the expressions a name in an array pattern stands for, where each is written out:
// one for a variable's own list, `const [first, second] = [made, route.tail]`, and one of each list a loop goes
// through, `for(const [into, from] of [[made, route.tail]])`. Empty where any of them isn't known, as none is in a list
// that may be a default, a parameter's among them. The name's own default is its asker's to follow.
func callerDataMutationKnownPlaces(ruleContext rule.Context, element *ast.Node) []*ast.Node {
	holder := element.Parent.Parent
	if element.Parent.Kind != ast.KindArrayBindingPattern || element.AsBindingElement().DotDotDotToken != nil ||
		holder.Kind == ast.KindParameter {
		return nil
	}
	var lists []*ast.Node
	if holder.Kind == ast.KindBindingElement {
		if holder.Initializer() == nil {
			lists = callerDataMutationKnownPlaces(ruleContext, holder)
		}
	} else if initializer := holder.Initializer(); initializer != nil {
		lists = []*ast.Node{initializer}
	} else if elements := callerDataMutationLoopedOver(holder); elements != nil {
		lists = correctnessNoCallerDataMutationKnownSlots(ruleContext, elements, 0, map[*ast.Node][]*ast.Node{})
	}
	index := slices.Index(element.Parent.Elements(), element)
	var places []*ast.Node
	for _, list := range lists {
		place := correctnessNoCallerDataMutationKnownElement(ruleContext, list, index)
		if place == nil {
			return nil
		}
		places = append(places, place)
	}
	return places
}

// callerDataMutationTakesListApart says whether what a pattern takes apart is a list. A Map gives pairs it makes, a
// generator whatever it likes, and `useState` a value of React's.
func callerDataMutationTakesListApart(ruleContext rule.Context, pattern *ast.Node) bool {
	typeChecker := ruleContext.TypeChecker
	given := checker.CheckerGetApparentType(typeChecker, typeChecker.GetTypeAtLocation(pattern))
	for part := range type_checking.UnionTypePartsSequence(given) {
		if !checker.CheckerIsArrayOrTupleType(typeChecker, part) {
			return false
		}
	}
	return true
}

// callerDataMutationTakesData is correctnessNoCallerDataMutationWritesData for the part an object pattern takes under a
// name or a key: a property a source file declares, or a member that no property is declared for, in a list, a table or
// a type a source file declares. `const { dataset } = element` takes a host's. Whose the thing taken apart is, the way
// on to it says.
//
// Any name but a plain one, `{ [key]: stop }` or `{ 'ada': stop }`, stands in brackets in its dotted form, and those
// are followed whatever they're put to. So it takes data out of the language's own types as well, a
// `Readonly<Record<string, StopType>>`, and only a host's object keeps what it holds.
func callerDataMutationTakesData(ruleContext rule.Context, program rule.Program, element *ast.Node) bool {
	held := ruleContext.TypeChecker.GetTypeAtLocation(element.Parent)
	taken := element.PropertyNameOrName()
	if name, isNamed := ast.TryGetTextOfPropertyName(taken); isNamed {
		property := checker.CheckerGetPropertyOfType(ruleContext.TypeChecker, held, name)
		if property != nil && len(property.Declarations()) > 0 {
			return correctnessNoCallerDataMutationIsDataProperty(ruleContext.TypeChecker, property)
		}
	}
	isInBrackets := taken.Kind != ast.KindIdentifier
	return correctnessNoCallerDataMutationIsDataHolder(ruleContext, held) ||
		isInBrackets && rule.IsDeclaredByTheLanguage(program, checker.SymbolOfType(held))
}

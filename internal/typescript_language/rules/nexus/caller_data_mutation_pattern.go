package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// A name a variable's pattern takes is judged as its dotted form is: `const { stops } = route` as `const stops =
// route.stops`, `const [first] = list` as `list[0]`, `const [, ...others] = list` as `list.slice(1)`. Where that form
// isn't followed, the name isn't either. This is for a value that is written where it stands. One handed to a helper
// is followed by callerDataMutationTakenFrom.

// callerDataMutationUnpatterned is where a name that a variable's pattern takes has its value from, for what lies depth
// elements down in it by way of property. A pattern in a parameter itself never comes here, since the names in it are
// the parameter's own (correctnessNoCallerDataMutationParameterOf). Empty where that may not be the caller's: a default
// on the way may be what the name holds, what `...rest` takes is new, a host's property is no data, and a pattern of
// elements can go through anything that gives them one by one.
func callerDataMutationUnpatterned(
	ruleContext rule.Context,
	name *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	depthInHolder, firstStep := depth, property
	holder := name
	for ; holder.Kind == ast.KindBindingElement; holder = holder.Parent.Parent {
		if holder.Initializer() != nil {
			return nil
		}
		if places := callerDataMutationKnownPlaces(ruleContext, holder); len(places) != 0 {
			return callerDataMutationOneOf(depthInHolder, firstStep, places...)
		}
		isRest := holder.AsBindingElement().DotDotDotToken != nil
		if holder.Parent.Kind == ast.KindArrayBindingPattern {
			if !callerDataMutationTakesListApart(ruleContext, holder.Parent) || isRest && depthInHolder == 0 {
				return nil
			}
			if !isRest {
				depthInHolder, firstStep = depthInHolder+1, ""
			}
			continue
		}
		if isRest || !callerDataMutationTakesData(ruleContext, holder) {
			return nil
		}
		if taken, isNamed := ast.TryGetTextOfPropertyName(holder.PropertyNameOrName()); isNamed {
			firstStep = taken
		} else {
			depthInHolder, firstStep = depthInHolder+1, ""
		}
	}
	if initializer := holder.Initializer(); initializer != nil {
		return []callerDataMutationHanded{callerDataMutationPartOf(initializer, depthInHolder, firstStep)}
	}
	if elements := callerDataMutationLoopedOver(holder); elements != nil {
		return []callerDataMutationHanded{callerDataMutationPartOf(elements, depthInHolder+1, "")}
	}
	return nil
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
// through, `for(const [into, from] of [[made, route.tail]])`. Empty where any of them isn't known.
func callerDataMutationKnownPlaces(ruleContext rule.Context, element *ast.Node) []*ast.Node {
	if element.Parent.Kind != ast.KindArrayBindingPattern || element.AsBindingElement().DotDotDotToken != nil ||
		element.Initializer() != nil {
		return nil
	}
	var lists []*ast.Node
	if holder := element.Parent.Parent; holder.Kind == ast.KindBindingElement {
		lists = callerDataMutationKnownPlaces(ruleContext, holder)
	} else if initializer := holder.Initializer(); initializer != nil {
		lists = []*ast.Node{initializer}
	} else if elements := callerDataMutationLoopedOver(holder); elements != nil {
		lists = correctnessNoCallerDataMutationKnownSlots(ruleContext, elements, map[*ast.Node]bool{})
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
func callerDataMutationTakesData(ruleContext rule.Context, element *ast.Node) bool {
	held := ruleContext.TypeChecker.GetTypeAtLocation(element.Parent)
	if name, isNamed := ast.TryGetTextOfPropertyName(element.PropertyNameOrName()); isNamed {
		property := checker.CheckerGetPropertyOfType(ruleContext.TypeChecker, held, name)
		if property != nil && len(property.Declarations()) > 0 {
			return correctnessNoCallerDataMutationIsDataProperty(property)
		}
	}
	return correctnessNoCallerDataMutationIsDataHolder(ruleContext, held)
}

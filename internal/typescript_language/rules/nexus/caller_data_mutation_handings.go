package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// callerDataMutationHandings are what the calls of a function hand it for one parameter, read once for the file.
type callerDataMutationHandings struct {
	// isKept says that nobody can see the value but by those calls: the file keeps the function to itself, the value
	// doesn't leave it, and each call can be read. Nothing else is known of one that isn't kept.
	isKept bool
	// isCalled says that a call stands outside the ring the function is in.
	isCalled bool
	// outers are the parameters of the ring whose value a call hands on.
	outers []callerDataMutationChange
	// handed is everything the calls hand over, those values among them.
	handed []callerDataMutationHandedIn
}

// callerDataMutationHandedIn is a value handed over at a place: the argument of a call, or a default at its own place.
// usual is the parameter's default, which comes in where the argument turns out to be missing, nil where it has none.
type callerDataMutationHandedIn struct {
	expression *ast.Node
	place      *ast.Node
	usual      *ast.Node
}

// callerDataMutationHandingsOf is what the calls of a function hand it for the parameter a change is made through.
//
// Mutates: helpers what's read is kept there for the file, and what is followed on the way
func callerDataMutationHandingsOf(
	ruleContext rule.Context,
	helpers *callerDataMutationHelpers,
	change callerDataMutationChange,
) callerDataMutationHandings {
	handings, isKnown := helpers.handings[change]
	if !isKnown {
		handings = callerDataMutationReadHandings(ruleContext, helpers, change)
		helpers.handings[change] = handings
	}
	return handings
}

// callerDataMutationReadHandings is callerDataMutationHandingsOf's answer, worked out.
func callerDataMutationReadHandings(
	ruleContext rule.Context,
	helpers *callerDataMutationHelpers,
	change callerDataMutationChange,
) callerDataMutationHandings {
	unknown := callerDataMutationHandings{}
	if !callerDataMutationIsKeptInFile(ruleContext, helpers.graph, change.helper) ||
		callerDataMutationFollow(ruleContext, helpers, change) {
		return unknown
	}
	handings := callerDataMutationHandings{isKept: true}
	ring := callerDataMutationRingOf(helpers, change.helper)
	usual := callerDataMutationParameterOf(change).Initializer()
	for _, call := range helpers.graph.callers[change.helper] {
		handings.isCalled = handings.isCalled || !ring[helpers.graph.caller[call]]
		everything := callerDataMutationHandedOver(call, change)
		if len(everything) == 0 && usual != nil {
			// A call that leaves the argument out hands over the parameter's default.
			handings.handed = append(handings.handed, callerDataMutationHandedIn{expression: usual, place: usual})
		}
		for _, handed := range everything {
			if handed.depth != 0 {
				return unknown
			}
			handings.handed = append(handings.handed, callerDataMutationHandedIn{handed.expression, call, usual})
			reached := handed.origin(ruleContext, callerDataMutationNewWalk(helpers.program, helpers.markers, true))
			if reached == nil {
				continue
			}
			outer, isRead := helpers.changeOf(ruleContext, reached)
			if !isRead || !ring[outer.helper] || !callerDataMutationIsToTheValueItself(outer) {
				return unknown
			}
			handings.outers = append(handings.outers, outer)
		}
	}
	return handings
}

// callerDataMutationParameterOf is the parameter a change is made through.
func callerDataMutationParameterOf(change callerDataMutationChange) *ast.Node {
	return change.helper.Parameters()[change.position]
}

// callerDataMutationIsKeptInFile says whether every call of a function can be seen here: it's exported in no way, it's
// no method another file can call, nothing in the file reaches it in a way the call graph doesn't read, and the file is
// a module, whose names no other file has. Another file can still call a `private` method by its name in quotes,
// `hand['add'](items)`, and is taken not to.
func callerDataMutationIsKeptInFile(
	ruleContext rule.Context,
	graph *callerDataMutationCallGraph,
	function *ast.Node,
) bool {
	if graph.exported[function] || !ast.IsExternalOrCommonJSModule(ruleContext.SourceFile) {
		return false
	}
	if variable := callerDataMutationConstHolding(function); variable != nil {
		return ast.GetCombinedModifierFlags(variable)&ast.ModifierFlagsExport == 0
	}
	return !callerDataMutationIsCallableFromElsewhere(function) && (function.Kind != ast.KindMethodDeclaration ||
		function.Name().Kind == ast.KindPrivateIdentifier ||
		!callerDataMutationIsReachedAnotherWay(ruleContext, function))
}

// callerDataMutationRingOf are the functions that call each other round in a ring with a function, itself among them,
// and nil where no call comes back to it.
//
// Mutates: helpers a ring is worked out once for all its members, and kept there
func callerDataMutationRingOf(helpers *callerDataMutationHelpers, function *ast.Node) map[*ast.Node]bool {
	ring, isKnown := helpers.rings[function]
	if isKnown {
		return ring
	}
	members := helpers.graph.cycle(function)
	if members == nil {
		helpers.rings[function] = nil
		return nil
	}
	ring = map[*ast.Node]bool{}
	for _, member := range members {
		ring[member] = true
		helpers.rings[member] = ring
	}
	return ring
}

package nexus

import (
	"slices"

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
	// isAnswered says that the function is handed what it last answered as well, as a reducer is.
	isAnswered bool
}

// callerDataMutationHandedIn is a value handed over at a place: the argument of a call, or a default at its own place.
type callerDataMutationHandedIn struct {
	expression *ast.Node
	place      *ast.Node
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
	// A function written where it's handed to a `reduce` is called by nothing else.
	isNamed := helpers.graph.holds(change.helper)
	if isNamed && !callerDataMutationIsKeptInFile(ruleContext, helpers.graph, change.helper) ||
		callerDataMutationFollow(ruleContext, helpers, change) {
		return unknown
	}
	handings := callerDataMutationHandings{isKept: true}
	ring := callerDataMutationRingOf(helpers, change.helper)
	// isIn says that a function is one of the ring, or the one that's asked about, which a reducer is with no call.
	isIn := func(function *ast.Node) bool { return ring[function] || function == change.helper }
	// takes notes a value that is handed over at a place, and says whether it can be read.
	takes := func(handed callerDataMutationHanded, place *ast.Node) bool {
		if handed.depth != 0 {
			return false
		}
		handings.handed = append(handings.handed, callerDataMutationHandedIn{handed.expression, place})
		reached := handed.origin(ruleContext, callerDataMutationNewWalk(helpers.program, true))
		if reached == nil {
			return true
		}
		outer, isRead := helpers.changeOf(ruleContext, reached)
		if !isRead {
			total, isTotal := helpers.totalOf(ruleContext, reached)
			if isTotal && !isIn(total.helper) {
				// Whether another reducer's running total is new is asked of the value itself (isTotalNew).
				return true
			}
			outer, isRead = total, isTotal
		}
		if !isRead || !isIn(outer.helper) || !callerDataMutationIsToTheValueItself(outer) {
			return false
		}
		handings.outers = append(handings.outers, outer)
		return true
	}
	for _, call := range helpers.graph.callers[change.helper] {
		handings.isCalled = handings.isCalled || !isIn(helpers.graph.caller[call])
		everything := callerDataMutationHandedOver(call, change)
		if usual := callerDataMutationDefaultFor(
			ruleContext,
			helpers.program,
			callerDataMutationParameterOf(change),
			everything,
		); usual != nil {
			handings.handed = append(handings.handed, callerDataMutationHandedIn{usual, usual})
		}
		for _, handed := range everything {
			if !takes(handed, call) {
				return unknown
			}
		}
	}
	for _, reduce := range callerDataMutationReducesOf(helpers.graph, change.helper) {
		start := callerDataMutationStartOf(ruleContext, helpers.program, reduce)
		if start == nil || !takes(callerDataMutationHanded{expression: start}, reduce) {
			return unknown
		}
		handings.isCalled = handings.isCalled || !isNamed || !isIn(helpers.graph.caller[reduce])
		handings.isAnswered = true
	}
	return handings
}

// callerDataMutationDefaultFor is the default a parameter takes where a call leaves its argument out, or hands over
// what may be `undefined`, as `fill(found)` does where found is an answer of a function that may give none. Nil where
// the parameter has no default, or no type says that the call may hand over nothing.
func callerDataMutationDefaultFor(
	ruleContext rule.Context,
	program rule.Program,
	parameter *ast.Node,
	handed []callerDataMutationHanded,
) *ast.Node {
	usual := parameter.Initializer()
	mayBeMissing := func(each callerDataMutationHanded) bool {
		return !callerDataMutationIsNeverMissing(program, ruleContext.TypeChecker.GetTypeAtLocation(each.expression))
	}
	if usual == nil || len(handed) != 0 &&
		(!callerDataMutationTypesShowMissing(program) || !slices.ContainsFunc(handed, mayBeMissing)) {
		return nil
	}
	return usual
}

// callerDataMutationParameterOf is the parameter a change is made through.
func callerDataMutationParameterOf(change callerDataMutationChange) *ast.Node {
	return change.helper.Parameters()[change.position]
}

// callerDataMutationIsKeptInFile says whether every call of a function can be seen here: it's exported in no way, it's
// no method another file can call, and the file is a module, whose names no other file has.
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
	return !callerDataMutationIsCallableFromElsewhere(function)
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

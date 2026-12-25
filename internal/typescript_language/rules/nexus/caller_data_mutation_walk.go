package nexus

import (
	"maps"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationWalk is one walk from a value back to whose data it is (correctnessNoCallerDataMutationOrigin), and
// what it has passed on the way.
type callerDataMutationWalk struct {
	program rule.Program
	// markers reads what a callback's parameter says of itself (isOutParameter), for a value that is handed over. Nil
	// for one that isn't, which no walk follows into a callback.
	markers *type_checking.ContractMarkers
	// isHandedOver says the value is handed to a helper, so it's also followed by the ways
	// callerDataMutationHandedSource knows, and through a name that is written again.
	isHandedOver bool
	// isStateAsked says the walk ends at React's state (callerDataMutationIsStateCall) and not at a parameter. It asks
	// only of a value that is handed over.
	isStateAsked bool
	// call is the call that hands the value over, nil for a value that isn't. What a name is given only after it runs
	// doesn't count (isYetToRun).
	call *ast.Node
	// expressions are the ones between the value and where the walk is, which bounds its cycles.
	expressions map[*ast.Node]bool
	// names are the names written again that are being asked about, and met those of them that came up once more since
	// the value asked about last.
	names map[*ast.Symbol]bool
	met   map[*ast.Symbol]bool
	// answers are what was found of such names on this walk while others were still being asked about, so one that many
	// are written from is asked about once.
	answers map[callerDataMutationAskedName]callerDataMutationNameAnswer
}

// callerDataMutationAskedName is a name written again and the place in its value a change lies, as
// callerDataMutationReached has it, which of the two a walk ends at was asked, and of which call.
type callerDataMutationAskedName struct {
	symbol       *ast.Symbol
	depth        int
	property     string
	isStateAsked bool
	call         *ast.Node
}

// callerDataMutationNameAnswer is whose data a name written again holds, nil for none that is known, and the names
// still being asked about that the answer rests on. A nil that rests on some is open, and one that rests on none says
// the name may hold something that isn't the caller's.
type callerDataMutationNameAnswer struct {
	origin *callerDataMutationReached
	met    map[*ast.Symbol]bool
}

// callerDataMutationNewWalk is a walk from a value handed to a helper, or from one that is written where it stands.
func callerDataMutationNewWalk(
	program rule.Program,
	markers *type_checking.ContractMarkers,
	isHandedOver bool,
) *callerDataMutationWalk {
	return &callerDataMutationWalk{
		program:      program,
		markers:      markers,
		isHandedOver: isHandedOver,
		expressions:  map[*ast.Node]bool{},
		names:        map[*ast.Symbol]bool{},
		met:          map[*ast.Symbol]bool{},
		answers:      map[callerDataMutationAskedName]callerDataMutationNameAnswer{},
	}
}

// isYetToRun says whether a value given to a name comes after the walk's call has run, so the name can't hold it by
// then: the call stands in the value itself, `lines = expand(lines)`, or before it, `strip(lines); lines = [];`, and no
// loop goes round between the two. All of it has to be in one function, the name's declaration too, since a name that
// outlives the function may hold what an earlier run gave it.
func (walk *callerDataMutationWalk) isYetToRun(
	given correctnessNoCallerDataMutationGiven,
	declaration *ast.Node,
) bool {
	if walk.call == nil || ast.GetContainingFunction(declaration) != ast.GetContainingFunction(walk.call) ||
		ast.GetContainingFunction(given.name) != ast.GetContainingFunction(walk.call) {
		return false
	}
	if given.value != nil && ast.IsNodeDescendantOf(walk.call, given.value) {
		return true
	}
	return given.by.End() > walk.call.End() && ast.FindAncestor(walk.call, func(around *ast.Node) bool {
		return ast.IsIterationStatement(around, false) && ast.IsNodeDescendantOf(given.name, around) &&
			!ast.IsNodeDescendantOf(declaration, around)
	}) == nil
}

// isOutParameter says whether a callback's parameter is annotated MutatedType, `rows.forEach((row:
// MutatedType<RowType>) => strip(row))`. The callback is there to change what it takes then, so the walk goes no
// further back. React's state is never a callback's to change, whatever its updater says of it.
func (walk *callerDataMutationWalk) isOutParameter(parameter *ast.Node) bool {
	if walk.markers == nil || walk.isStateAsked {
		return false
	}
	isMarked, _ := walk.markers.Annotates(parameter.Type(), type_checking.MutatedMarker)
	return isMarked
}

// originOfWrittenAgain is the caller's data a name that is written again holds, where every value it's ever given is
// the caller's: `let stop = first; while(stop) { visit(stop); stop = stop.next; }`. Where one of them is something
// else, `row = { ...row }`, which of them it holds at the call isn't known, so it's nobody's. A value it's only given
// once the call has run doesn't count (isYetToRun).
//
// A name written from itself, `stop = stop.next`, is asked about while it's being asked about. That value adds nothing
// either way, so the others answer for it.
//
// What no longer rests on a name being asked about is kept for the file, since a function that hands on many such names
// would walk through all of them for each. That is also every answer left when a walk has come back to where it
// started, since a name found to be nobody's takes those that may rest on it along.
func (walk *callerDataMutationWalk) originOfWrittenAgain(
	ruleContext rule.Context,
	symbol *ast.Symbol,
	depth int,
	property string,
) *callerDataMutationReached {
	if walk.names[symbol] {
		walk.met[symbol] = true
		return nil
	}
	settled := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/written-again",
		func() map[callerDataMutationAskedName]*callerDataMutationReached {
			return map[callerDataMutationAskedName]*callerDataMutationReached{}
		})
	asked := callerDataMutationAskedName{symbol, depth, property, walk.isStateAsked, walk.call}
	if origin, known := settled[asked]; known {
		return origin
	}
	if answer, known := walk.answers[asked]; known {
		maps.Copy(walk.met, answer.met)
		return answer.origin
	}
	metBefore := walk.met
	walk.met = map[*ast.Symbol]bool{}
	walk.names[symbol] = true
	origin, isNobodys := walk.originOfEveryValue(ruleContext, symbol, depth, property)
	delete(walk.names, symbol)
	delete(walk.met, symbol)
	if isNobodys {
		clear(walk.met)
	}
	if len(walk.met) != 0 {
		walk.answers[asked] = callerDataMutationNameAnswer{origin, walk.met}
	} else {
		settled[asked] = origin
		if origin == nil {
			// An answer that took this name to add nothing may be another one now.
			clear(walk.answers)
		}
	}
	if len(walk.names) == 0 {
		for passed, answer := range walk.answers {
			if answer.origin != nil {
				settled[passed] = answer.origin
			}
		}
	}
	maps.Copy(metBefore, walk.met)
	walk.met = metBefore
	return origin
}

// originOfEveryValue is the caller's data that every value a name is given holds, the one it's declared with first.
// isNobodys says one of them holds something else, or isn't known. `null`, `undefined` and no value at all have nothing
// in them to change.
func (walk *callerDataMutationWalk) originOfEveryValue(
	ruleContext rule.Context,
	symbol *ast.Symbol,
	depth int,
	property string,
) (origin *callerDataMutationReached, isNobodys bool) {
	declarations := rule.DeclarationsIn(ruleContext.SourceFile, symbol)
	if len(declarations) != 1 ||
		correctnessNoCallerDataMutationIsPropertyWritten(ruleContext, symbol, depth, property) {
		return nil, true
	}
	origin, values, isKnown := callerDataMutationDeclaredWith(ruleContext, symbol, depth, property)
	if !isKnown || origin != nil && walk.isStateAsked {
		return nil, true
	}
	// One at a time, since the first that is nobody's settles it, and a name may be given hundreds.
	everyValue := func(yield func(callerDataMutationHanded) bool) {
		for _, value := range values {
			if !yield(value) {
				return
			}
		}
		for _, given := range correctnessNoCallerDataMutationWritesTo(ruleContext, symbol, "") {
			value := callerDataMutationHanded{expression: given.value, depth: depth, property: property}
			if !walk.isYetToRun(given, declarations[0]) && !yield(value) {
				return
			}
		}
	}
	for value := range everyValue {
		if value.expression == nil {
			return nil, true
		}
		if callerDataMutationHoldsNothing(value.expression) {
			continue
		}
		metBefore := walk.met
		walk.met = map[*ast.Symbol]bool{}
		reached := value.origin(ruleContext, walk)
		isOpen := len(walk.met) != 0
		maps.Copy(metBefore, walk.met)
		walk.met = metBefore
		if reached == nil {
			if isOpen {
				continue
			}
			return nil, true
		}
		// The name outlives a parameter of a function it isn't declared in, so what it holds at the call may be from
		// another call of that function: `const keep = (row: RowType) => { last = row; }`, or a module's `last`.
		if !walk.isStateAsked {
			function := correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter).Parent
			if ast.FindAncestor(declarations[0], func(around *ast.Node) bool { return around == function }) == nil {
				return nil, true
			}
		}
		if origin == nil {
			origin = reached
		}
	}
	return origin, false
}

// callerDataMutationDeclaredWith is what a name written again holds before anything is written to it: the parameter it
// is, or the values it's declared with, none for a bare `let stop;`. isKnown is false for one whose first value isn't
// read, an error caught, or is new, the list a `...rest` makes.
func callerDataMutationDeclaredWith(
	ruleContext rule.Context,
	symbol *ast.Symbol,
	depth int,
	property string,
) (parameter *callerDataMutationReached, values []callerDataMutationHanded, isKnown bool) {
	declared := correctnessNoCallerDataMutationParameterOf(ruleContext, symbol)
	if declared != nil && !correctnessNoCallerDataMutationIsCallback(ruleContext, declared.Parent) {
		return &callerDataMutationReached{parameter: symbol, depth: depth, property: property}, nil,
			!callerDataMutationIsRestItself(ruleContext, symbol, depth, property)
	}
	declaration := rule.DeclarationsIn(ruleContext.SourceFile, symbol)[0]
	if declaration.Kind != ast.KindVariableDeclaration {
		// A callback's parameter, or a name in a pattern, stands for what it takes.
		return nil, callerDataMutationOneOf(depth, property, declaration), true
	}
	list := declaration.Parent
	switch {
	case list.Kind != ast.KindVariableDeclarationList || list.Parent.Kind == ast.KindForInStatement:
		return nil, nil, false
	case list.Parent.Kind == ast.KindForOfStatement:
		elements := list.Parent.AsForInOrOfStatement().Expression
		return nil, []callerDataMutationHanded{callerDataMutationPartOf(elements, depth+1, "")}, true
	case declaration.Initializer() != nil:
		return nil, callerDataMutationOneOf(depth, property, declaration.Initializer()), true
	}
	return nil, nil, true
}

// callerDataMutationHoldsNothing says whether an expression is `null` or `undefined`.
func callerDataMutationHoldsNothing(expression *ast.Node) bool {
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	return value.Kind == ast.KindNullKeyword || value.Kind == ast.KindIdentifier && value.Text() == "undefined"
}

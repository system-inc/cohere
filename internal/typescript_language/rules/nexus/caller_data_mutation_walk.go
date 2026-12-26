package nexus

import (
	"maps"

	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationWalk is one walk from a value back to whose data it is (correctnessNoCallerDataMutationOrigins),
// and what it has passed on the way. A value may come from more than one place, `[...home, ...away]`, and the walk
// finds them all. It asks about each place once (once), since a list made of two copies of another, made of two of a
// third, would double the work with every name.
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
	// underWay are the expressions and the names between the value and where the walk is, which bounds its cycles, and
	// met those of them that came up once more since the value asked about last, nil for none.
	underWay map[callerDataMutationAsked]bool
	met      map[callerDataMutationAsked]bool
	// answers are what was found at each place on this walk.
	answers map[callerDataMutationPlace]callerDataMutationAnswer
	// opened is how many times the walk had to work a place out.
	opened int
}

// callerDataMutationAsked is what a walk asks about: an expression, or a name that is written again.
type callerDataMutationAsked struct {
	expression *ast.Node
	symbol     *ast.Symbol
}

// callerDataMutationPlace is what is asked about, and where in its value a change lies, as callerDataMutationReached
// has it.
type callerDataMutationPlace struct {
	asked    callerDataMutationAsked
	depth    int
	property string
}

// callerDataMutationAnswer is what a value at a place is reached from, and what was still under way that the answer
// rests on. One that rests on something is open: what that adds isn't in it. One that is empty and rests on nothing
// says the value may be something that isn't the caller's.
type callerDataMutationAnswer struct {
	sources []callerDataMutationReached
	met     map[callerDataMutationAsked]bool
}

// callerDataMutationSettledName is a name written again at a place, which of the two a walk ends at was asked, and of
// which call.
type callerDataMutationSettledName struct {
	place        callerDataMutationPlace
	isStateAsked bool
	call         *ast.Node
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
		underWay:     map[callerDataMutationAsked]bool{},
		answers:      map[callerDataMutationPlace]callerDataMutationAnswer{},
	}
}

// once is what a value at a place is reached from, worked out by find the first time the walk comes there. find also
// says whether the value may be something that isn't the caller's, whatever else it may be, and so is nobody's.
//
// What is still under way adds nothing to itself, so coming back to it gives nothing. An answer that rests on it is
// good for the rest of the walk, since whatever it leaves out is found where that is worked out. Only where that turns
// out to be nobody's may the answer be another one, so every open one is asked for again then.
func (walk *callerDataMutationWalk) once(
	place callerDataMutationPlace,
	find func() (sources []callerDataMutationReached, isNobodys bool),
) []callerDataMutationReached {
	if walk.underWay[place.asked] {
		walk.restOn(map[callerDataMutationAsked]bool{place.asked: true})
		return nil
	}
	if answer, isKnown := walk.answers[place]; isKnown {
		walk.restOn(answer.met)
		return answer.sources
	}
	walk.opened++
	metBefore := walk.met
	walk.met = nil
	walk.underWay[place.asked] = true
	sources, isNobodys := find()
	delete(walk.underWay, place.asked)
	isMet := walk.met[place.asked]
	delete(walk.met, place.asked)
	if isNobodys {
		walk.met = nil
	}
	if isMet && len(sources) == 0 && len(walk.met) == 0 {
		maps.DeleteFunc(walk.answers, func(_ callerDataMutationPlace, answer callerDataMutationAnswer) bool {
			return len(answer.met) != 0
		})
	}
	answer := callerDataMutationAnswer{sources, walk.met}
	walk.answers[place] = answer
	walk.met = metBefore
	walk.restOn(answer.met)
	return sources
}

// restOn keeps that what is being worked out rests on what is still under way.
func (walk *callerDataMutationWalk) restOn(met map[callerDataMutationAsked]bool) {
	if walk.met == nil && len(met) != 0 {
		walk.met = map[callerDataMutationAsked]bool{}
	}
	maps.Copy(walk.met, met)
}

// callerDataMutationJoined is sources with those of more that aren't among them.
func callerDataMutationJoined(
	sources []callerDataMutationReached,
	more []callerDataMutationReached,
) []callerDataMutationReached {
	joined := sources
	for _, reached := range more {
		if !slices.Contains(joined, reached) {
			joined = append(joined, reached)
		}
	}
	return joined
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

// sourcesOfWrittenAgain is the caller's data a name that is written again holds, where every value it's ever given is
// the caller's: `let stop = first; while(stop) { visit(stop); stop = stop.next; }`. Where one of them is something
// else, `row = { ...row }`, which of them it holds at the call isn't known, so it's nobody's. A value it's only given
// once the call has run doesn't count (isYetToRun).
//
// A name written from itself, `stop = stop.next`, is asked about while it's being asked about. That value adds nothing
// either way, so the others answer for it.
//
// An answer that rests on nothing still being asked about is kept for the file, since a call may hand over one such
// name many times. An open one isn't, since what's missing from it is known on this walk alone.
func (walk *callerDataMutationWalk) sourcesOfWrittenAgain(
	ruleContext rule.Context,
	symbol *ast.Symbol,
	depth int,
	property string,
) []callerDataMutationReached {
	place := callerDataMutationPlace{callerDataMutationAsked{symbol: symbol}, depth, property}
	settled := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/written-again",
		func() map[callerDataMutationSettledName][]callerDataMutationReached {
			return map[callerDataMutationSettledName][]callerDataMutationReached{}
		})
	name := callerDataMutationSettledName{place, walk.isStateAsked, walk.call}
	isUnderWay := walk.underWay[place.asked]
	if sources, isKnown := settled[name]; isKnown && !isUnderWay {
		return sources
	}
	sources := walk.once(place, func() ([]callerDataMutationReached, bool) {
		return walk.sourcesOfEveryValue(ruleContext, symbol, depth, property)
	})
	if !isUnderWay && len(walk.answers[place].met) == 0 {
		settled[name] = sources
	}
	return sources
}

// sourcesOfEveryValue is the caller's data that the values a name is given hold, the one it's declared with first,
// where each of them holds some. isNobodys says one of them holds none, or isn't known. `null`, `undefined` and no
// value at all have nothing in them to change.
func (walk *callerDataMutationWalk) sourcesOfEveryValue(
	ruleContext rule.Context,
	symbol *ast.Symbol,
	depth int,
	property string,
) (sources []callerDataMutationReached, isNobodys bool) {
	declarations := rule.DeclarationsIn(ruleContext.SourceFile, symbol)
	if len(declarations) != 1 ||
		correctnessNoCallerDataMutationIsPropertyWritten(ruleContext, symbol, depth, property) {
		return nil, true
	}
	parameter, values, isKnown := callerDataMutationDeclaredWith(ruleContext, symbol, depth, property)
	if !isKnown || parameter != nil && walk.isStateAsked {
		return nil, true
	}
	if parameter != nil {
		sources = append(sources, *parameter)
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
		walk.met = nil
		held := value.origins(ruleContext, walk)
		met := walk.met
		walk.met = metBefore
		walk.restOn(met)
		if len(held) == 0 && len(met) != 0 {
			continue
		}
		// The name outlives a parameter of a function it isn't declared in, so what it holds at the call may be from
		// another call of that function: `const keep = (row: RowType) => { last = row; }`, or a module's `last`.
		if !walk.isStateAsked {
			held = slices.DeleteFunc(slices.Clone(held), func(reached callerDataMutationReached) bool {
				function := correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter).Parent
				return ast.FindAncestor(declarations[0], func(around *ast.Node) bool {
					return around == function
				}) == nil
			})
		}
		if len(held) == 0 {
			return nil, true
		}
		sources = callerDataMutationJoined(sources, held)
	}
	return sources, false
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

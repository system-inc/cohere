package nexus

import (
	"maps"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// Can anybody outside a helper see that it changed what it was handed? Where the file keeps the helper to itself, only
// ever hands it something new, `shuffle([...cards])`, and the helper lets nobody else have that
// (callerDataMutationLeaving), nobody is left to be surprised, and nexus/correctness-no-caller-data-mutation is quiet.
// What else the helper does, and whether it gives the value back, has no part in it.
//
// Something new that has a name counts only where nothing else reads the name. In `const kept = [...cards]; const dealt
// = shuffle(kept); compare(kept, dealt)` the surprise is whole, though nobody's caller is in it. Putting something in
// it first, `chain.push(folder);`, is no reading.

// callerDataMutationMakers are the default library's methods that give back a new list or object, by the interface that
// declares them.
var callerDataMutationMakers = map[string]map[string]bool{
	"Array": {"filter": true, "slice": true, "splice": true, "map": true, "flatMap": true, "flat": true,
		"concat": true, "toSorted": true, "toReversed": true, "toSpliced": true, "with": true},
	"ReadonlyArray": {"filter": true, "slice": true, "map": true, "flatMap": true, "flat": true, "concat": true,
		"toSorted": true, "toReversed": true, "toSpliced": true, "with": true},
	"ArrayConstructor":  {"from": true, "of": true},
	"ObjectConstructor": {"keys": true, "values": true, "entries": true, "fromEntries": true},
	"String":            {"split": true},
	"JSON":              {"parse": true},
}

// callerDataMutationCollections are the default library's classes whose `new` makes a collection of its own, whatever
// it's handed. `new Object(cards)` gives cards itself back, and what is written to `new Proxy(cards, {})` lands in
// cards, so neither is here.
var callerDataMutationCollections = map[string]bool{
	"Array": true, "Map": true, "Set": true, "WeakMap": true, "WeakSet": true,
}

// callerDataMutationGivingBack are the methods that change a collection and give the collection itself back.
var callerDataMutationGivingBack = map[string]bool{
	"sort": true, "reverse": true, "fill": true, "copyWithin": true, "set": true, "add": true,
}

// callerDataMutationOnlyNew asks whether a value is new: made where it's handed over, and held by nobody else.
type callerDataMutationOnlyNew struct {
	ruleContext rule.Context
	helpers     *callerDataMutationHelpers
	// taken are the parameters that are taken to hold something new while the question is open.
	taken map[*ast.Node]bool
	// isAnswering says that a function's answer is asked about, with what one call hands it taken to be new
	// (isAnswerTo).
	isAnswering bool
	// isThere says that a value has to be there as well as new, and never `undefined`, since a default that isn't new
	// would come in for it.
	isThere bool
	// ground is what the answer turns out to rest on (settle).
	ground *callerDataMutationGround
}

// callerDataMutationIsOnlyHandedNew says whether a change in a helper is only ever made to something new that nobody
// else gets to see. Only a change to the value itself counts: `items[0].isSeen = true` in a list just made is a change
// to the caller's own card.
//
// The value may come to the helper through others of a ring, which hand on what they were handed. All the parameters it
// can come through are gathered first, and then every one is taken to hold something new at once, while each call that
// hands something in is asked about. The answer is kept for the members of the ring that gather the very same
// parameters, and so ask the very same question, and for no others. So it's the same whichever is asked about first.
func callerDataMutationIsOnlyHandedNew(
	ruleContext rule.Context,
	helpers *callerDataMutationHelpers,
	change callerDataMutationChange,
) bool {
	if !callerDataMutationIsToTheValueItself(change) {
		return false
	}
	if found, asked := helpers.onlyHandedNew[change]; asked {
		return found
	}
	only := callerDataMutationOnlyNew{
		ruleContext: ruleContext,
		helpers:     helpers,
		taken:       map[*ast.Node]bool{callerDataMutationParameterOf(change): true},
		ground:      callerDataMutationNewGround(nil),
	}
	gathered := []callerDataMutationChange{change}
	handedTo := map[callerDataMutationChange][]callerDataMutationChange{}
	isCalled := false
	for index := 0; index < len(gathered); index++ {
		current := gathered[index]
		handings := callerDataMutationHandingsOf(ruleContext, helpers, current)
		if !handings.isKept || helpers.isExposed[current] {
			// The value change is made to may be one that current was handed. Code elsewhere can call current, or
			// current lets others see the value, so change is exposed, and so is all that change's value goes on to.
			helpers.isExposed[change] = true
			helpers.onlyHandedNew[change] = false
			return false
		}
		isCalled = isCalled || handings.isCalled
		for _, outer := range handings.outers {
			handedTo[outer] = append(handedTo[outer], current)
			if parameter := callerDataMutationParameterOf(outer); !only.taken[parameter] {
				only.taken[parameter] = true
				gathered = append(gathered, outer)
			}
		}
	}
	isNew := isCalled && !slices.ContainsFunc(gathered, func(current callerDataMutationChange) bool {
		return slices.ContainsFunc(helpers.handings[current].handed, func(handed callerDataMutationHandedIn) bool {
			return !only.isHandedNew(handed)
		})
	})
	// Of those gathered, the ones that are handed the value on from this one gather the same as it did.
	helpers.onlyHandedNew[change] = isNew
	for same := []callerDataMutationChange{change}; len(same) > 0; {
		current := same[len(same)-1]
		same = same[:len(same)-1]
		for _, inner := range handedTo[current] {
			if _, isKnown := helpers.onlyHandedNew[inner]; !isKnown {
				helpers.onlyHandedNew[inner] = isNew
				same = append(same, inner)
			}
		}
	}
	return isNew
}

// callerDataMutationIsToTheValueItself says whether a change is to the very value a helper is handed, and not to an
// element or a property's object inside it.
func callerDataMutationIsToTheValueItself(change callerDataMutationChange) bool {
	return change == callerDataMutationChange{helper: change.helper, position: change.position}
}

// givenBackBy is what a call of the library's changes and gives back, `items` in `items.sort(byName)` and `notices` in
// `notices.set(id, notice)`, nil for any other expression, and for one that may have an accessor by then.
func (only callerDataMutationOnlyNew) givenBackBy(value *ast.Node) *ast.Node {
	write, isWritten := callerDataMutationWriteAt(value)
	if value.Kind != ast.KindCallExpression || !isWritten || !write.isMade(only.ruleContext) ||
		write.mayAddAccessor() || !write.isHanded && !callerDataMutationGivingBack[write.method.Text()] {
		return nil
	}
	return write.holder
}

// settle answers a question that comes up again and again, whether a name's values are new or a function's answer is,
// by asking it once by itself: with no parameter taken to hold something new but those the question names.
//
// More may be taken to be new where the answer is used. A yes holds there as well, since taking more never makes less
// new. A no holds too, unless one of the parameters it came to is among those taken there. Then the question is asked
// again as it stands, and so it is where the answer rests on the place its value is used in. What becomes of an answer
// that rests on a question still open is callerDataMutationQuestions' to say.
//
// Mutates: seen the question asked as it stands goes on with the names that are being asked about
func (only callerDataMutationOnlyNew) settle(
	question callerDataMutationNewness,
	place *ast.Node,
	seen map[*ast.Node]bool,
	ask func(asking callerDataMutationOnlyNew, seen map[*ast.Node]bool) bool,
) bool {
	questions := &only.helpers.questions
	if asked, isOpen := questions.open[question]; isOpen {
		only.ground.open = min(only.ground.open, asked.opened)
		return true
	}
	settled, isKnown := questions.settled[question]
	if !isKnown {
		settled = questions.ask(question, place, func(ground *callerDataMutationGround) bool {
			alone := only
			alone.taken = map[*ast.Node]bool{}
			alone.ground = ground
			return ask(alone, map[*ast.Node]bool{question.declared: true})
		})
	}
	if isKnown && settled.ground.isPlaced || !settled.isNew && slices.ContainsFunc(
		settled.ground.parameters,
		func(parameter *ast.Node) bool { return only.taken[parameter] },
	) {
		return ask(only, seen)
	}
	if settled.isNew {
		only.ground.open = min(only.ground.open, settled.ground.open)
	} else {
		only.ground.parameters = append(only.ground.parameters, settled.ground.parameters...)
	}
	return settled.isNew
}

// isHandedNew says whether what a parameter ends up with is new. Its default comes in for a value that is missing, and
// where that isn't new, as in `function fill(table = held)`, the value has to be there each time.
func (only callerDataMutationOnlyNew) isHandedNew(handed callerDataMutationHandedIn) bool {
	only.isThere = handed.usual != nil && !only.isNew(handed.usual, handed.usual, map[*ast.Node]bool{})
	return only.isNew(handed.expression, handed.place, map[*ast.Node]bool{})
}

// isSaidToBeThere says whether an expression never gives `undefined`, by its own type. A cast or a `!` around it is
// somebody's word and proves nothing. An `any` may be anything, and so may a value of a type that is left open. Without
// strict null checks no type says that a value may be missing, so none says that one is there.
func (only callerDataMutationOnlyNew) isSaidToBeThere(expression *ast.Node) bool {
	const mayBeMissing = checker.TypeFlagsAnyOrUnknown | checker.TypeFlagsVoidLike | checker.TypeFlagsInstantiable
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	options := only.helpers.program.Options()
	if value.Parent.Kind == ast.KindNonNullExpression ||
		!type_checking.IsStrictCompilerOptionEnabled(options, options.StrictNullChecks) {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(only.ruleContext.TypeChecker.GetTypeAtLocation(value)) {
		if type_checking.IsTypeFlagSet(part, mayBeMissing) {
			return false
		}
	}
	return true
}

// isNew says whether an expression, handed over by call or given to a name that is, makes its value there, so that
// nothing else holds it. Anything that can't be told is not new.
//
// Mutates: seen the recursion keeps each name and each function it has asked about, so one that takes its own value
// back ends
func (only callerDataMutationOnlyNew) isNew(expression *ast.Node, call *ast.Node, seen map[*ast.Node]bool) bool {
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	switch value.Kind {
	case ast.KindArrayLiteralExpression:
		return true
	case ast.KindObjectLiteralExpression:
		return !slices.ContainsFunc(value.Properties(), callerDataMutationMayBringAccessor)
	case ast.KindNewExpression:
		return callerDataMutationIsCollection(only.ruleContext, only.helpers.program, value.Expression()) ||
			callerDataMutationMakesItsOwn(only.ruleContext, value.Expression())
	case ast.KindConditionalExpression:
		conditional := value.AsConditionalExpression()
		return only.isNew(conditional.WhenTrue, call, seen) && only.isNew(conditional.WhenFalse, call, seen)
	case ast.KindBinaryExpression:
		binary := value.AsBinaryExpression()
		left, seenOnTheLeft := only, seen
		if only.isThere && binary.OperatorToken.Kind != ast.KindAmpersandAmpersandToken {
			// The other side stands in for this one where it's missing. What is found of this one says nothing of
			// whether it's there.
			left.isThere, seenOnTheLeft = false, maps.Clone(seen)
		}
		return ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) &&
			left.isNew(binary.Left, call, seenOnTheLeft) && only.isNew(binary.Right, call, seen)
	case ast.KindIdentifier:
		return only.isNameNew(value, call, seen)
	case ast.KindCallExpression:
		return only.isResultNew(value, call, seen)
	}
	return false
}

// callerDataMutationMayBringAccessor says whether a member of an object literal or of a class is a getter or a setter,
// or the object's prototype, which may have one. What's written to such an object runs code that may change anything.
// Only `__proto__: base` gives a prototype, and a key in brackets or a name alone makes a plain property. In a class
// it's `__proto__ = base`, where fields are assigned and not defined.
func callerDataMutationMayBringAccessor(member *ast.Node) bool {
	switch member.Kind {
	case ast.KindGetAccessor, ast.KindSetAccessor:
		return true
	case ast.KindPropertyAssignment, ast.KindPropertyDeclaration:
		return ast.IsPropertyNameLiteral(member.Name()) && member.Name().Text() == "__proto__"
	}
	return false
}

// callerDataMutationIsCollection says whether a `new` is of one of callerDataMutationCollections, the language's own by
// who declares it, `new Map(notices)`.
func callerDataMutationIsCollection(ruleContext rule.Context, program rule.Program, class *ast.Node) bool {
	name := ast.SkipParentheses(class)
	return name.Kind == ast.KindIdentifier && callerDataMutationCollections[name.Text()] &&
		rule.IsDeclaredByTheLanguage(program, ruleContext.TypeChecker.GetSymbolAtLocation(name))
}

// callerDataMutationIsStructuredClone says whether a called name is the host's own `structuredClone`.
func callerDataMutationIsStructuredClone(ruleContext rule.Context, callee *ast.Node) bool {
	return callee.Text() == "structuredClone" &&
		rule.IsDeclaredOnlyInDeclarationFiles(ruleContext.TypeChecker.GetSymbolAtLocation(callee))
}

// isResultNew says whether what a call gives back is new: what a function of the file answers where that is, a list or
// an object the library makes, or one it changes and gives back.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isResultNew(result *ast.Node, call *ast.Node, seen map[*ast.Node]bool) bool {
	if only.isThere && ast.IsOptionalChain(result) {
		return false
	}
	if function := only.helpers.graph.callee[result]; function != nil {
		return only.isAnswerTo(function, result, seen)
	}
	if holder := only.givenBackBy(result); holder != nil {
		return only.isNew(holder, call, seen)
	}
	callee := ast.SkipParentheses(result.Expression())
	switch callee.Kind {
	case ast.KindPropertyAccessExpression:
		// `JSON.parse` gives back whatever a function it's handed puts in the place of what it made.
		return correctnessNoCallerDataMutationIsWriter(only.ruleContext, callee.Name(), callerDataMutationMakers) &&
			(callee.Name().Text() != "parse" || callerDataMutationHandsNoSecond(result))
	case ast.KindIdentifier:
		// The copy of nothing is nothing.
		return callerDataMutationIsStructuredClone(only.ruleContext, callee) && (!only.isThere ||
			len(result.Arguments()) > 0 && only.isSaidToBeThere(result.Arguments()[0]))
	}
	return false
}

// isAnswerTo says whether what a function of the file answers one call is new. Where the call hands over a name that's
// being asked about, as `lines = collapse(lines)` does while another helper changes lines, and the function keeps that
// inside, the answer may be that value. Neither a function that may call itself again, with something else, nor one it
// goes on to call is read this way, so a file whose functions all call each other is never walked road by road. Nor is
// a parameter with a default that isn't new, which may be what the function answers.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isAnswerTo(function *ast.Node, call *ast.Node, seen map[*ast.Node]bool) bool {
	question := callerDataMutationNewness{declared: function, isAnswering: true, isThere: only.isThere}
	var asked []*ast.Node
	for position, parameter := range function.Parameters() {
		taking := callerDataMutationChange{helper: function, position: position}
		handed := callerDataMutationHandedOver(call, taking)
		if only.isAnswering || only.taken[parameter] || len(handed) != 1 || handed[0].depth != 0 || position > 63 ||
			!only.isAsked(handed[0].expression, seen) || callerDataMutationRingOf(only.helpers, function) != nil ||
			callerDataMutationFollow(only.ruleContext, only.helpers, taking) {
			continue
		}
		if usual := parameter.Initializer(); usual != nil && !only.isNew(usual, usual, map[*ast.Node]bool{}) {
			continue
		}
		question.places |= 1 << position
		asked = append(asked, parameter)
	}
	if question.places == 0 {
		return only.isAnswerNew(function, seen)
	}
	isNew := only.settle(question, nil, nil, func(asking callerDataMutationOnlyNew, _ map[*ast.Node]bool) bool {
		asking.isAnswering = true
		asking.taken = maps.Clone(asking.taken)
		for _, parameter := range asked {
			asking.taken[parameter] = true
		}
		return asking.isAnswerNew(function, map[*ast.Node]bool{})
	})
	if !isNew {
		// Where these are taken to hold something new to begin with, the functions this one goes on to call are read.
		only.ground.parameters = append(only.ground.parameters, asked...)
	}
	return isNew
}

// isAsked says whether an expression is a name that is among those asked about.
func (only callerDataMutationOnlyNew) isAsked(expression *ast.Node, seen map[*ast.Node]bool) bool {
	name := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	return name.Kind == ast.KindIdentifier && slices.ContainsFunc(
		rule.DeclarationsIn(only.ruleContext.SourceFile, reference.ReadSymbol(only.ruleContext.TypeChecker, name)),
		func(declaration *ast.Node) bool { return seen[declaration] },
	)
}

// isAnswerNew says whether every answer of a function is new, `freshDeck()`. What the helper itself was handed counts,
// since each of its calls is asked for something new, and what any other function was handed doesn't. A way out that
// answers nothing only counts where the answer has to be there.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isAnswerNew(function *ast.Node, seen map[*ast.Node]bool) bool {
	if seen[function] {
		return true
	}
	seen[function] = true
	if !callerDataMutationRunsAsWritten(function) || ast.GetFunctionFlags(function) != ast.FunctionFlagsNormal ||
		only.isThere && checker.CheckerFunctionHasImplicitReturn(only.ruleContext.TypeChecker, function) {
		return false
	}
	body := function.Body()
	if body.Kind != ast.KindBlock {
		return only.isNew(body, body, seen)
	}
	isGiven, before := false, maps.Clone(seen)
	isAnother := ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
		// A name was new for the place the `return` before this one gave it back at, and this one asks for its own.
		// What a function answers is the same everywhere.
		maps.DeleteFunc(seen, func(asked *ast.Node, _ bool) bool {
			return !before[asked] && !ast.IsFunctionLike(asked)
		})
		given := statement.Expression()
		if given == nil {
			return only.isThere
		}
		isGiven = true
		return !only.isNew(given, given, seen)
	})
	return isGiven && !isAnother
}

// isNameNew says whether a name holds something new that only call reads: every value it's ever given is new, call runs
// once for each time it's made, and no other mention could show the change. One that takes the answer back, `deck =
// shuffle(deck)`, may be read afterwards, since what it holds then is the answer. Within the helper every use of what
// it's handed has been followed, so there only the values are asked about.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isNameNew(name *ast.Node, call *ast.Node, seen map[*ast.Node]bool) bool {
	symbol := reference.ReadSymbol(only.ruleContext.TypeChecker, name)
	declarations := rule.DeclarationsIn(only.ruleContext.SourceFile, symbol)
	if len(declarations) != 1 {
		return false
	}
	declared := declarations[0]
	if only.taken[declared] {
		return !only.isThere || only.isSaidToBeThere(name)
	}
	if seen[declared] {
		return true
	}
	if declared.Kind == ast.KindParameter {
		only.ground.parameters = append(only.ground.parameters, declared)
		return false
	}
	// How else this name is used is asked of the place the value is, so an answer about another name rests on it.
	only.ground.isPlaced = only.ground.isPlaced || call == only.ground.place
	seen[declared] = true
	// What `...rest` takes is a new list, or a new object.
	variable, isRest := declared, declared.Kind == ast.KindBindingElement &&
		declared.AsBindingElement().DotDotDotToken != nil
	if isRest {
		variable, _, _ = callerDataMutationPatternHolder(declared, 0, "")
	}
	if !isRest && variable.Kind != ast.KindVariableDeclaration ||
		ast.GetCombinedModifierFlags(variable)&ast.ModifierFlagsExport != 0 ||
		only.isThere && !isRest && !only.hasBeenGiven(variable, name) {
		return false
	}
	// The values are asked about first. Among those of a name that holds what a parameter took is the parameter, which
	// the answer then rests on.
	question := callerDataMutationNewness{
		declared: declared, isAnswering: only.isAnswering, isThere: only.isThere,
	}
	asked, isOpen := only.helpers.questions.open[question]
	if isOpen && asked.place == call && only.ground.place == call {
		// Whoever asked first asks after its other uses there, once its values are known.
		only.ground.open = min(only.ground.open, asked.opened)
		return true
	}
	return only.settle(question, call, seen, func(asking callerDataMutationOnlyNew, seen map[*ast.Node]bool) bool {
		return asking.areValuesNew(variable, symbol, isRest, call, seen)
	}) && (only.isInside(symbol) || callerDataMutationRunsOncePerMaking(variable, call) &&
		callerDataMutationMentionsIn(only, symbol).areHarmless(only, name, call))
}

// hasBeenGiven says whether a variable has been given a value wherever a name reads it. A `let` or a `const` declared
// with one has. For any other the type says so at that place, unless the declaration makes a promise of it, `let
// made!: TableType`.
func (only callerDataMutationOnlyNew) hasBeenGiven(variable *ast.Node, name *ast.Node) bool {
	return variable.Initializer() != nil && !callerDataMutationIsTheFunctions(variable) ||
		variable.AsVariableDeclaration().ExclamationToken == nil && only.isSaidToBeThere(name)
}

// isInside says whether a name may hold what a parameter took that is taken to be new. Every use of such a name has
// been followed.
func (only callerDataMutationOnlyNew) isInside(symbol *ast.Symbol) bool {
	return slices.ContainsFunc(only.helpers.holders[symbol], func(parameter *ast.Node) bool {
		return only.taken[parameter]
	})
}

// areValuesNew says whether every value a variable is ever given is new, of which there has to be one. isRest says that
// a pattern makes it one, by `...rest`.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) areValuesNew(
	variable *ast.Node,
	symbol *ast.Symbol,
	isRest bool,
	call *ast.Node,
	seen map[*ast.Node]bool,
) bool {
	isMade := isRest
	if initializer := variable.Initializer(); initializer != nil && !isMade {
		if !only.isNew(initializer, call, seen) {
			return false
		}
		isMade = true
	}
	for _, given := range correctnessNoCallerDataMutationWritesTo(only.ruleContext, symbol, "") {
		// An assignment that is itself a value, `other = kept = [...cards]`, gives two names one list.
		isStatement := ast.WalkUpParenthesizedExpressions(given.by.Parent).Kind == ast.KindExpressionStatement
		if given.value == nil || !isStatement || !only.isNew(given.value, call, seen) {
			return false
		}
		isMade = true
	}
	return isMade
}

// isHarmless says whether a mention that reads a name, other than the one call hands over, can't show anybody the
// change: it reads a number off it on the way into call, `sortRange(copy, 0, copy.length - 1)`, it only puts something
// in the value before call, the name is sure to hold an answer by then, call's own or before call another's, or the
// function goes out by call and never comes to it.
func (only callerDataMutationOnlyNew) isHarmless(mention *ast.Node, call *ast.Node, symbol *ast.Symbol) bool {
	// A function that stands between the two may run at any time.
	if ast.GetContainingFunction(mention) == ast.GetContainingFunction(call) {
		if ast.IsNodeDescendantOf(mention, call) {
			return only.isPrimitiveRead(mention)
		}
		if from, until := only.harmlessBetween(mention, symbol); from <= call.Pos() && call.End() <= until ||
			callerDataMutationIsReturned(call) && callerDataMutationIsPassedBy(mention, call) {
			return true
		}
	}
	// A function that is declared can be called above the line it stands on.
	return only.isTakenBack(call, symbol) && mention.Pos() >= call.End() &&
		mention.End() <= callerDataMutationAnsweredUntil(call) &&
		ast.FindAncestor(mention, func(around *ast.Node) bool {
			return around.Kind == ast.KindFunctionDeclaration && !ast.IsNodeDescendantOf(call, around)
		}) == nil
}

// callerDataMutationIsReturned says whether an expression is the whole of what a `return` gives back.
func callerDataMutationIsReturned(expression *ast.Node) bool {
	return callerDataMutationOutermost(expression).Parent.Kind == ast.KindReturnStatement
}

// callerDataMutationIsPassedBy says whether a mention is no use of the value where a function goes out by giving back
// an expression: it's what another `return` gives back, `if(!text) return made;`, or it stands further on. In a loop
// that one may have run on the turn before, and there a name that is made outside the loop isn't new
// (callerDataMutationRunsOncePerMaking).
//
// Within a `try` a `finally` runs all the same. And a call there may fail with its work half done, after which another
// `return` gives back what it left.
func callerDataMutationIsPassedBy(mention *ast.Node, returned *ast.Node) bool {
	isLast := ast.FindAncestorKind(returned, ast.KindTryStatement) == nil
	return callerDataMutationIsReturned(mention) && (isLast || returned.Kind == ast.KindIdentifier) ||
		isLast && mention.Pos() >= returned.End()
}

// isPrimitiveRead says whether a mention only reads a number, a word or the like off the value, which no later change
// shows in.
func (only callerDataMutationOnlyNew) isPrimitiveRead(mention *ast.Node) bool {
	read := mention.Parent
	return (read.Kind == ast.KindPropertyAccessExpression || read.Kind == ast.KindElementAccessExpression) &&
		read.Expression() == mention && callerDataMutationIsPrimitive(only.ruleContext.TypeChecker, read)
}

// harmlessBetween are the two places in the file between which a mention can't show what a call there changes, where
// both stand in one function. The first is callerDataMutationNever where there are none.
//
// After `lines = expand(lines);` the name holds that answer, for as far as the call has to have given one, and whether
// it's new is asked of each value a name is given. And a statement that does nothing but put something in the value,
// `chain.push(folder);` or `totals[key] = (totals[key] ?? 0) + 1;`, is done by its end. Where what such a statement
// gives is used, `const size = chain.push(folder);`, the value has been read.
func (only callerDataMutationOnlyNew) harmlessBetween(mention *ast.Node, symbol *ast.Symbol) (from int, until int) {
	if taking := callerDataMutationOutermost(mention).Parent; only.isTakenBack(taking, symbol) {
		return taking.End(), callerDataMutationAnsweredUntil(taking)
	}
	statement := ast.FindAncestorKind(mention, ast.KindExpressionStatement)
	if statement == nil {
		return callerDataMutationNever, callerDataMutationNever
	}
	filled := only.filledBy(ast.SkipParentheses(statement.Expression()))
	if filled == nil || reference.ReadSymbol(only.ruleContext.TypeChecker, filled) != symbol ||
		filled != mention && !only.isPrimitiveRead(mention) {
		return callerDataMutationNever, callerDataMutationNever
	}
	return statement.End(), callerDataMutationNever
}

// callerDataMutationAnsweredUntil is the place in the file up to which a call must have given its answer for the
// function to come there, going on from the call: the end of the block of a `try` it stands in, or of a `catch` with a
// `finally` behind it. A call that fails is followed by what stands beyond that block, and there a name that was to
// take the answer still holds what was handed over, half changed. It's callerDataMutationNever where the function goes
// out with a call that fails, and all its names with it. A `try` around the whole function makes no difference, since
// every place that reads one of its names stands in the same block.
func callerDataMutationAnsweredUntil(call *ast.Node) int {
	for node := call; node.Parent != nil; node = node.Parent {
		if node.Parent.Kind != ast.KindTryStatement {
			continue
		}
		statement := node.Parent.AsTryStatement()
		if node == statement.TryBlock || node == statement.CatchClause && statement.FinallyBlock != nil {
			return node.End()
		}
	}
	return callerDataMutationNever
}

// filledBy is the name whose value an expression changes and does nothing else with, nil where it does anything else or
// may put an accessor in it.
func (only callerDataMutationOnlyNew) filledBy(expression *ast.Node) *ast.Node {
	changing := expression
	switch expression.Kind {
	case ast.KindBinaryExpression:
		if !ast.IsAssignmentOperator(expression.AsBinaryExpression().OperatorToken.Kind) {
			return nil
		}
		changing = expression.AsBinaryExpression().Left
	case ast.KindPrefixUnaryExpression:
		changing = expression.AsPrefixUnaryExpression().Operand
	case ast.KindPostfixUnaryExpression:
		changing = expression.AsPostfixUnaryExpression().Operand
	case ast.KindDeleteExpression:
		changing = expression.Expression()
	}
	write, isWritten := callerDataMutationWriteAt(
		ast.SkipOuterExpressions(changing, ast.OEKParentheses|ast.OEKAssertions),
	)
	if !isWritten || !write.isMade(only.ruleContext) || write.mayAddAccessor() {
		return nil
	}
	filled := ast.SkipOuterExpressions(write.holder, ast.OEKParentheses|ast.OEKAssertions)
	if filled.Kind != ast.KindIdentifier {
		return nil
	}
	return filled
}

// isTakenBack says whether what a call gives back is assigned to the variable that was handed over.
func (only callerDataMutationOnlyNew) isTakenBack(call *ast.Node, symbol *ast.Symbol) bool {
	given := callerDataMutationOutermost(call)
	if given.Parent.Kind != ast.KindBinaryExpression {
		return false
	}
	target := ast.SkipParentheses(given.Parent.AsBinaryExpression().Left)
	return target.Kind == ast.KindIdentifier && type_checking.AssignedValue(target) == given &&
		reference.ReadSymbol(only.ruleContext.TypeChecker, target) == symbol
}

// callerDataMutationOutermost is an expression with the parentheses and the casts around it.
func callerDataMutationOutermost(expression *ast.Node) *ast.Node {
	outermost := expression
	for ast.IsOuterExpression(outermost.Parent, ast.OEKParentheses|ast.OEKAssertions) {
		outermost = outermost.Parent
	}
	return outermost
}

// callerDataMutationIsTheFunctions says whether a variable is a `var`, which belongs to its whole function.
func callerDataMutationIsTheFunctions(variable *ast.Node) bool {
	return variable.Parent.Kind == ast.KindVariableDeclarationList &&
		variable.Parent.Flags&ast.NodeFlagsBlockScoped == 0
}

// callerDataMutationRunsOncePerMaking says whether a call runs at most once each time a variable is declared: between
// the two stands no function, which may be run again, and no loop, whose second turn hands over what the first changed.
//
// A `var` belongs to its whole function, wherever it's written, and a turn may pass by the place that gives it a new
// value. So for one of those any loop in the function counts that the call stands in.
func callerDataMutationRunsOncePerMaking(variable *ast.Node, call *ast.Node) bool {
	isTheFunctions := callerDataMutationIsTheFunctions(variable)
	for node := call; node.Parent != nil; node = node.Parent {
		around := node.Parent
		isAroundBoth := ast.IsNodeDescendantOf(variable, around) && (!isTheFunctions ||
			ast.IsFunctionLikeOrClassStaticBlockDeclaration(around) || around.Kind == ast.KindSourceFile)
		switch around.Kind {
		case ast.KindForStatement:
			// What a `for` starts from is made once, for every turn.
			if node != around.Initializer() {
				return false
			}
		case ast.KindForOfStatement, ast.KindForInStatement:
			// A name in the head is declared anew each turn.
			if node != around.Expression() && !isAroundBoth {
				return false
			}
		case ast.KindWhileStatement, ast.KindDoStatement:
			return false
		}
		if isAroundBoth {
			return true
		}
		if ast.IsFunctionLike(around) || around.Kind == ast.KindPropertyDeclaration {
			return false
		}
	}
	return false
}

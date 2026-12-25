package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// A helper that gives nothing back and only changes what it was handed, `addItem(cart, item)` or `turn(game, heading)`,
// can be there for nothing but the change, so whoever calls it by name asked for it, and
// nexus/correctness-no-caller-data-mutation is quiet about its writes. The question moves to its callers: one in the
// same file that hands the helper data of its own caller's has changed that data as surely as if it had written it
// itself, and is judged the same way, at the call.
//
// One that also prints, sends, saves or gives an answer back may be there for that, and its change may be a slip, so
// its writes stay reported. What counts as doing something more is callerDataMutationActReader's to say. Whatever a
// helper does, it's quiet where nobody outside it can see the change (callerDataMutationOnlyNew).

// callerDataMutationHelpers is what the rule has worked out about a file's helpers, kept while the file is judged.
type callerDataMutationHelpers struct {
	program rule.Program
	graph   *callerDataMutationCallGraph
	// acts are what each function read so far does in its own body.
	acts map[*ast.Node]callerDataMutationActs
	// walked are the changes whose callers have been judged, and reported the calls found among them.
	walked   map[callerDataMutationChange]bool
	reported map[*ast.Node]bool
	// mayHoldState says the file may hold React's state, and changesState whether each change asked about is made to
	// it.
	mayHoldState bool
	changesState map[callerDataMutationChange]bool
	// onlyHandedNew says of each change asked about whether it's only ever made to something new
	// (callerDataMutationIsOnlyHandedNew).
	onlyHandedNew map[callerDataMutationChange]bool
	// leavings are what has been followed of the value a function takes by a parameter, uses what of them is still to
	// be asked about, and holders the parameters whose value each name may hold (callerDataMutationFollow).
	leavings map[callerDataMutationChange]*callerDataMutationLeaving
	uses     []callerDataMutationUse
	holders  map[*ast.Symbol][]*ast.Node
	// rings are the functions that call each other round in a ring with each function asked about, and handings what
	// the calls of one hand over.
	rings    map[*ast.Node]map[*ast.Node]bool
	handings map[callerDataMutationChange]callerDataMutationHandings
	// isExposed says of a change that the value it's made to may be one that code elsewhere handed in, or that others
	// see. mentions are the places that read a name, and questions what is known of whether an answer or a name's
	// values are new.
	isExposed map[callerDataMutationChange]bool
	mentions  map[*ast.Symbol]*callerDataMutationMentions
	questions callerDataMutationQuestions
}

// callerDataMutationChange is a change a quiet helper makes: to the parameter at a position, depth elements down in it
// and by way of property where one is the first step, as callerDataMutationReached has them.
type callerDataMutationChange struct {
	helper   *ast.Node
	position int
	depth    int
	property string
}

// callerDataMutationHelpersOf is the file's helpers, made on the first change that asks.
func callerDataMutationHelpersOf(ruleContext rule.Context, program rule.Program) *callerDataMutationHelpers {
	return rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/helpers",
		func() *callerDataMutationHelpers {
			return &callerDataMutationHelpers{
				program:       program,
				graph:         callerDataMutationHelperGraphOf(ruleContext),
				acts:          map[*ast.Node]callerDataMutationActs{},
				walked:        map[callerDataMutationChange]bool{},
				reported:      map[*ast.Node]bool{},
				mayHoldState:  callerDataMutationMayHoldState(ruleContext),
				changesState:  map[callerDataMutationChange]bool{},
				onlyHandedNew: map[callerDataMutationChange]bool{},
				leavings:      map[callerDataMutationChange]*callerDataMutationLeaving{},
				holders:       map[*ast.Symbol][]*ast.Node{},
				rings:         map[*ast.Node]map[*ast.Node]bool{},
				handings:      map[callerDataMutationChange]callerDataMutationHandings{},
				isExposed:     map[callerDataMutationChange]bool{},
				mentions:      map[*ast.Symbol]*callerDataMutationMentions{},
				questions: callerDataMutationQuestions{
					settled: map[callerDataMutationNewness]callerDataMutationSettled{},
					open:    map[callerDataMutationNewness]callerDataMutationOpen{},
				},
			}
		})
}

// callerDataMutationJudgeWrite judges a write through a parameter: exempt by what somebody stated, quiet in a helper
// whose callers are judged instead or whose every call hands over something new, or reported where it's written, as one
// is that changes React's state.
func callerDataMutationJudgeWrite(
	ruleContext rule.Context,
	program rule.Program,
	markers *type_checking.ContractMarkers,
	reached *callerDataMutationReached,
	write callerDataMutationWrite,
) {
	if note, exempt := correctnessNoCallerDataMutationExemption(ruleContext, markers, reached.parameter); exempt {
		ruleContext.Note(note)
		return
	}
	helpers := callerDataMutationHelpersOf(ruleContext, program)
	change, isRead := helpers.changeOf(ruleContext, reached)
	isInItsOwn := isRead && callerDataMutationIsInItsOwn(ruleContext, program, reached, write)
	if isInItsOwn {
		change, isRead = helpers.changeOf(ruleContext, &callerDataMutationReached{parameter: reached.parameter})
	}
	isQuiet := isRead && helpers.isQuiet(ruleContext, markers, change.helper)
	// What the helper put under a property may leave it where the parameter's own value doesn't, `held = cart.items`,
	// and callerDataMutationLeaving follows the parameter's alone.
	isOnlyHandedNew := isRead && !isQuiet && callerDataMutationIsOnlyHandedNew(ruleContext, helpers, change) &&
		!(isInItsOwn && helpers.doesMore(ruleContext, markers, change.helper))
	if isQuiet && helpers.isMadeToState(ruleContext, markers, change) || !isQuiet && !isOnlyHandedNew {
		ruleContext.ReportNode(write.at, correctnessNoCallerDataMutationMessage())
		return
	}
	ruleContext.Note("helper " + callerDataMutationHelperName(change.helper) + " in " +
		ruleContext.SourceFile.FileName().AsString())
	if isQuiet {
		helpers.judgeCalls(ruleContext, markers, change)
	}
}

// callerDataMutationIsInItsOwn says whether a write lands in a value its function has just put under a property of the
// parameter, `cart.items = [...cart.items]; cart.items.push(item);`. The parameter itself is changed, by the first of
// the two, and nothing inside it is, so a caller's `{ ...cart }` shares no list with it by then.
//
// Only a write to exactly `parameter.property` counts. The new value may be a copy one level deep, and an element of
// it, `cart.items[0].count`, or an object further in is still the caller's. It has to be there whenever the write runs,
// by a statement before it that no branch around it can pass by, and none given there may be the caller's own,
// `cart.items = cart.items ?? []`.
func callerDataMutationIsInItsOwn(
	ruleContext rule.Context,
	program rule.Program,
	reached *callerDataMutationReached,
	write callerDataMutationWrite,
) bool {
	const erased = ast.OEKParentheses | ast.OEKNonNullAssertions
	holder := ast.SkipOuterExpressions(write.holder, erased)
	if reached.property == "" || reached.depth != 0 || holder.Kind != ast.KindPropertyAccessExpression ||
		holder.Name().Text() != reached.property {
		return false
	}
	root := ast.SkipOuterExpressions(holder.Expression(), erased)
	if root.Kind != ast.KindIdentifier ||
		reference.ReadSymbol(ruleContext.TypeChecker, root) != reached.parameter {
		return false
	}
	isGivenBefore := false
	for _, given := range correctnessNoCallerDataMutationWritesTo(ruleContext, reached.parameter, reached.property) {
		if correctnessNoCallerDataMutationOrigin(
			ruleContext,
			given.value,
			0,
			"",
			callerDataMutationNewWalk(program, true),
		) != nil {
			return false
		}
		statement := ast.WalkUpParenthesizedExpressions(given.by.Parent)
		isGivenBefore = isGivenBefore || statement.Kind == ast.KindExpressionStatement &&
			statement.End() <= write.at.Pos() &&
			ast.FindAncestor(write.at, func(around *ast.Node) bool { return around == statement.Parent }) != nil
	}
	return isGivenBefore
}

// callerDataMutationHelperName is the name a helper is called by, `default` for one with none.
func callerDataMutationHelperName(helper *ast.Node) string {
	if name := callerDataMutationNameOf(helper); name != nil && callerDataMutationIsReferenceName(name) {
		return name.Text()
	}
	return "default"
}

// callerDataMutationDeepest is the depth a change is followed at when it's deeper. A walk down a tree hands on an
// element of what it was handed, so its own call puts the change one deeper each time round, without end. Only a list
// written inside a list inside a list, `strip([[[[entry]]]])`, tells depths past the first apart.
const callerDataMutationDeepest = 4

// quietChange is the change a write through a parameter makes, and whether the function that makes it is a quiet
// helper.
func (helpers *callerDataMutationHelpers) quietChange(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	reached *callerDataMutationReached,
) (callerDataMutationChange, bool) {
	change, isRead := helpers.changeOf(ruleContext, reached)
	return change, isRead && helpers.isQuiet(ruleContext, markers, change.helper)
}

// changeOf is the change a write through a parameter makes, and whether the calls of the function that makes it can be
// read from the file. They show whose data it gets: one handed on as a value, `members.forEach(strip)` or `{ strip }`,
// is called where nothing does, and so is a method written in an object, which goes wherever the object does. A
// decorator can put any other function in a method's place, so a decorated one can't be read.
//
// A name taken from an array pattern, `function strip([entry]: EntryInterface[])`, is an element of what the parameter
// was handed.
func (helpers *callerDataMutationHelpers) changeOf(
	ruleContext rule.Context,
	reached *callerDataMutationReached,
) (callerDataMutationChange, bool) {
	parameter := correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter)
	if parameter == nil || parameter.Parent == nil || !helpers.graph.holds(parameter.Parent) ||
		helpers.graph.escapes[parameter.Parent] || ast.HasDecorators(parameter.Parent) ||
		parameter.Parent.Parent.Kind == ast.KindObjectLiteralExpression {
		return callerDataMutationChange{}, false
	}
	depth, property := reached.depth, reached.property
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, reached.parameter) {
		_, depth, property = callerDataMutationPatternHolder(declaration, depth, property)
	}
	return callerDataMutationChange{
		helper:   parameter.Parent,
		position: slices.Index(parameter.Parent.Parameters(), parameter),
		depth:    min(depth, callerDataMutationDeepest),
		property: property,
	}, true
}

// callerDataMutationPatternHolder is the parameter or the variable whose pattern a name is declared in, and where in
// what that holds a change lies which is depth down in the name by way of property. Each array pattern on the way takes
// an element, and each name an object pattern takes is a property. A name declared by itself is its own holder.
func callerDataMutationPatternHolder(declaration *ast.Node, depth int, property string) (*ast.Node, int, string) {
	holder, depthInHolder, firstStep := declaration, depth, property
	for ; holder.Kind == ast.KindBindingElement; holder = holder.Parent.Parent {
		switch taken := holder.PropertyNameOrName(); {
		case holder.Parent.Kind == ast.KindArrayBindingPattern:
			depthInHolder, firstStep = depthInHolder+1, ""
		case holder.AsBindingElement().DotDotDotToken != nil:
			// `...rest` holds the properties that are left, under their own names.
		case ast.IsPropertyNameLiteral(taken):
			firstStep = taken.Text()
		default:
			firstStep = ""
		}
	}
	return holder, depthInHolder, firstStep
}

// isQuiet says whether a function whose calls can be read (changeOf) is a helper whose changes its callers answer for.
// An exported one counts by the calls in this file.
func (helpers *callerDataMutationHelpers) isQuiet(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	function *ast.Node,
) bool {
	return callerDataMutationGivesNothingBack(helpers.program, ruleContext.TypeChecker, function) &&
		!helpers.doesMore(ruleContext, markers, function)
}

// doesMore says whether a function, or any function of the file it reaches, does something more than work out values
// and change what it was handed. Lending a function a value that isn't its own to change, a table of the module's, is
// something more only where that function, or one it reaches, changes anything.
func (helpers *callerDataMutationHelpers) doesMore(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	function *ast.Node,
) bool {
	return helpers.anyReached(ruleContext, markers, function, func(acts callerDataMutationActs) bool {
		return acts.more || slices.ContainsFunc(acts.lends, func(borrower *ast.Node) bool {
			return helpers.anyReached(ruleContext, markers, borrower, func(borrowed callerDataMutationActs) bool {
				return borrowed.changes
			})
		})
	})
}

// anyReached says whether the acts of a function, or of any function of the file it reaches, are what is asked for.
func (helpers *callerDataMutationHelpers) anyReached(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	function *ast.Node,
	isAskedFor func(acts callerDataMutationActs) bool,
) bool {
	seen := map[*ast.Node]bool{function: true}
	pending := []*ast.Node{function}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		acts, read := helpers.acts[current]
		if !read {
			acts = callerDataMutationReadActs(ruleContext, helpers.program, markers, helpers.graph, current)
			helpers.acts[current] = acts
		}
		if isAskedFor(acts) {
			return true
		}
		for _, reached := range acts.reaches {
			if !seen[reached] {
				seen[reached] = true
				pending = append(pending, reached)
			}
		}
	}
	return false
}

// judgeCalls judges every call of a quiet helper in the file by what it hands over in the changed parameter's place. A
// call that hands on its own caller's data makes the change itself: it is exempt as a write would be, or quiet in a
// helper of its own, whose callers are judged in turn, or in one that is only ever handed something new, or reported.
func (helpers *callerDataMutationHelpers) judgeCalls(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	change callerDataMutationChange,
) {
	if helpers.walked[change] {
		return
	}
	helpers.walked[change] = true
	for _, call := range helpers.graph.callers[change.helper] {
		for _, handed := range callerDataMutationHandedOver(call, change) {
			reached := handed.origin(ruleContext, callerDataMutationNewWalk(helpers.program, true))
			if reached == nil {
				continue
			}
			if note, exempt := correctnessNoCallerDataMutationExemption(
				ruleContext,
				markers,
				reached.parameter,
			); exempt {
				ruleContext.Note(note)
				continue
			}
			outer, isRead := helpers.changeOf(ruleContext, reached)
			if isRead && helpers.isQuiet(ruleContext, markers, outer.helper) {
				helpers.judgeCalls(ruleContext, markers, outer)
				continue
			}
			if isRead && callerDataMutationIsOnlyHandedNew(ruleContext, helpers, outer) {
				continue
			}
			if !helpers.reported[call] {
				helpers.reported[call] = true
				ruleContext.ReportNode(call, callerDataMutationHandedMessage(change.helper, reached))
			}
		}
	}
}

// isMadeToState says whether a change a quiet helper makes is ever made to React's state: a call of it in the file
// hands the state over in the changed parameter's place, or a call that hands on its own caller's data stands in a
// helper whose change is. It follows the roads judgeCalls does and stops where that does, and it's asked before that
// says anything, so a write is reported where it stands or at its calls and never both.
func (helpers *callerDataMutationHelpers) isMadeToState(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	change callerDataMutationChange,
) bool {
	if !helpers.mayHoldState {
		return false
	}
	if found, asked := helpers.changesState[change]; asked {
		return found
	}
	// The changes the roads pass, each by the one it was come to from, and the first by itself.
	cameFrom := map[callerDataMutationChange]callerDataMutationChange{change: change}
	foundAt := func(last callerDataMutationChange) bool {
		for passed := last; ; passed = cameFrom[passed] {
			helpers.changesState[passed] = true
			if passed == change {
				return true
			}
		}
	}
	pending := []callerDataMutationChange{change}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if found, asked := helpers.changesState[current]; asked {
			if found {
				return foundAt(current)
			}
			continue
		}
		for _, call := range helpers.graph.callers[current.helper] {
			for _, handed := range callerDataMutationHandedOver(call, current) {
				toState := callerDataMutationNewWalk(helpers.program, true)
				toState.isStateAsked = true
				if handed.origin(ruleContext, toState) != nil {
					return foundAt(current)
				}
				reached := handed.origin(ruleContext, callerDataMutationNewWalk(helpers.program, true))
				if reached == nil {
					continue
				}
				_, exempt := correctnessNoCallerDataMutationExemption(ruleContext, markers, reached.parameter)
				if exempt {
					continue
				}
				outer, quiet := helpers.quietChange(ruleContext, markers, reached)
				if _, passed := cameFrom[outer]; quiet && !passed {
					cameFrom[outer] = current
					pending = append(pending, outer)
				}
			}
		}
	}
	for passed := range cameFrom {
		helpers.changesState[passed] = false
	}
	return false
}

// callerDataMutationHandedMessage is what's said at a call that hands a helper its own caller's data. One that hands
// over a copy has done half of what the plain words ask for, so it's told what the copy still shares.
func callerDataMutationHandedMessage(helper *ast.Node, reached *callerDataMutationReached) rule.Message {
	values := map[string]string{"helper": callerDataMutationHelperName(helper)}
	if !reached.isCopy {
		return rule.Message{
			Id:          correctnessNoCallerDataMutationHandedOn.Id,
			Description: correctnessNoCallerDataMutationHandedOn.Render(values),
		}
	}
	shared := correctnessNoCallerDataMutationSharedElements
	if reached.shared != "" {
		shared = correctnessNoCallerDataMutationSharedProperty
		values["property"] = reached.shared
	}
	return rule.Message{
		Id:          correctnessNoCallerDataMutationSharedInsideCopy.Id,
		Description: correctnessNoCallerDataMutationSharedInsideCopy.Render(values, shared),
	}
}

// callerDataMutationHandedSource is where an argument handed to a helper, or a part of one, takes its value from, by
// the ways a write isn't followed on its own: a callback's element, `members.forEach((member) => strip(member))`, a
// name taken from a pattern, a cast, a choice between two, what a Map or `Object.values` gives back, a copy made by a
// call or by `new`, and what an object literal holds or spreads. The write in the helper would be reported if nothing
// were quiet, so a way left out here is a change nobody hears of. Empty for an expression that is none of these.
func callerDataMutationHandedSource(
	ruleContext rule.Context,
	program rule.Program,
	expression *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	switch expression.Kind {
	case ast.KindAsExpression, ast.KindSatisfiesExpression, ast.KindTypeAssertionExpression:
		return callerDataMutationOneOf(depth, property, expression.Expression())
	case ast.KindConditionalExpression:
		conditional := expression.AsConditionalExpression()
		return callerDataMutationOneOf(depth, property, conditional.WhenTrue, conditional.WhenFalse)
	case ast.KindBinaryExpression:
		binary := expression.AsBinaryExpression()
		if ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) {
			return callerDataMutationOneOf(depth, property, binary.Left, binary.Right)
		}
	case ast.KindCallExpression:
		return callerDataMutationHeldBy(program, ruleContext.TypeChecker, expression, depth, property)
	case ast.KindNewExpression:
		return callerDataMutationCollectedFrom(program, ruleContext.TypeChecker, expression, depth)
	case ast.KindObjectLiteralExpression:
		return callerDataMutationPutUnder(ruleContext.TypeChecker, expression, depth, property)
	case ast.KindIdentifier:
		return callerDataMutationTakenFrom(ruleContext, program, expression, depth, property)
	}
	return nil
}

// callerDataMutationPutUnder is what an object literal may hold under property: what it's written with there, or what
// it spreads, whose own objects a copy shares, `{ ...member }`. A later member wins over an earlier one, so nothing is
// read before one that always sets the property: its own, or a spread whose type has it. A name worked out as it runs,
// `[key]: value`, may be any, and settles nothing. None where the change is to the literal itself, which is new.
//
// A table's member reached by a key in brackets, `members[id].name`, lies one deeper under no property that is named,
// and a copy of the table shares every one. One written after what is spread,
// `{ ...members, [id]: { ...members[id] } }`, is taken for the one that is changed.
func callerDataMutationPutUnder(
	typeChecker *checker.Checker,
	literal *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	var held []callerDataMutationHanded
	if property == "" && depth == 0 {
		return held
	}
	for _, member := range slices.Backward(literal.Properties()) {
		if member.Kind == ast.KindSpreadAssignment {
			mayBring, alwaysBrings := callerDataMutationBrings(typeChecker, member.Expression(), property)
			if mayBring {
				held = append(held, callerDataMutationCopyOf(member.Expression(), depth, property))
			}
			if alwaysBrings {
				return held
			}
			continue
		}
		if property == "" {
			return held
		}
		if name, _ := ast.TryGetTextOfPropertyName(member.Name()); name != property {
			continue
		}
		switch member.Kind {
		case ast.KindPropertyAssignment:
			held = append(held, callerDataMutationHanded{expression: member.Initializer(), depth: depth})
		case ast.KindShorthandPropertyAssignment:
			held = append(held, callerDataMutationHanded{expression: member.Name(), depth: depth})
		}
		return held
	}
	return held
}

// callerDataMutationBrings says whether a value whose properties are copied into another may bring one, and whether it
// always does, by its type. One that may be there, `address?: AddressType`, leaves what was there before it standing.
// Asked of a table's member, with no property named, any value may bring it, and one that's written out with a member
// of its own is taken to.
func callerDataMutationBrings(
	typeChecker *checker.Checker,
	copied *ast.Node,
	property string,
) (mayBring bool, alwaysBrings bool) {
	if literal := ast.SkipParentheses(copied); property == "" {
		return true, literal.Kind == ast.KindObjectLiteralExpression && slices.ContainsFunc(literal.Properties(),
			func(member *ast.Node) bool { return member.Kind != ast.KindSpreadAssignment })
	}
	spread := typeChecker.GetTypeAtLocation(copied)
	brought := checker.CheckerGetPropertyOfType(typeChecker, spread, property)
	if brought == nil {
		return type_checking.IsTypeAnyType(spread) || len(typeChecker.GetIndexInfosOfType(spread)) != 0, false
	}
	return true, brought.Flags()&ast.SymbolFlagsOptional == 0
}

// callerDataMutationAssignedOnto is what `Object.assign(onto, ...)` gives back under property: what the last of the
// values copied onto it brings, or its own, since it gives back onto itself. A list spread over the arguments brings
// what any of its elements has.
func callerDataMutationAssignedOnto(
	typeChecker *checker.Checker,
	arguments []*ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	var held []callerDataMutationHanded
	for _, copied := range slices.Backward(arguments[1:]) {
		if property == "" && depth == 0 {
			break
		}
		if copied.Kind == ast.KindSpreadElement {
			held = append(held, callerDataMutationPartOf(copied.Expression(), depth+1, ""))
			continue
		}
		mayBring, alwaysBrings := callerDataMutationBrings(typeChecker, copied, property)
		if mayBring {
			held = append(held, callerDataMutationCopyOf(copied, depth, property))
		}
		if alwaysBrings {
			return held
		}
	}
	return append(held, callerDataMutationOneOf(depth, property, arguments[0])...)
}

// callerDataMutationListHolding is where a new list of a list's elements and of the values put in it takes what lies
// depth elements down in it from, one or more.
func callerDataMutationListHolding(list *ast.Node, putIn []*ast.Node, depth int) []callerDataMutationHanded {
	held := []callerDataMutationHanded{callerDataMutationCopyOf(list, depth, "")}
	for _, value := range putIn {
		if value.Kind == ast.KindSpreadElement {
			held = append(held, callerDataMutationCopyOf(value.Expression(), depth, ""))
		} else {
			held = append(held, callerDataMutationHanded{expression: value, depth: depth - 1})
		}
	}
	return held
}

// callerDataMutationHeldBy is where a call of the language's takes what it gives back from: the collection behind
// `members.get(id)`, or behind `members.values()` and `Object.values(members)`, whose elements are the collection's
// own, and what a copy made by a call still shares. `Array.from(members)`, `toSorted`, `toReversed`, `toSpliced` and
// `with` give a new list of the same elements, the last two with what they put in it, and `flat` one of the elements of
// the lists in it.
//
// The list `Object.values(members)` gives is new as well, and so is each pair of `entries`, whose value lies one deeper
// there than in the collection. A change to one of those is nobody's.
func callerDataMutationHeldBy(
	program rule.Program,
	typeChecker *checker.Checker,
	call *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression {
		return nil
	}
	access := callee.AsPropertyAccessExpression()
	if !rule.IsLanguageLibraryComputation(program, typeChecker.GetSymbolAtLocation(access.Name())) {
		return nil
	}
	receiver := ast.SkipParentheses(access.Expression)
	isObject := receiver.Kind == ast.KindIdentifier && receiver.Text() == "Object"
	arguments := call.Arguments()
	switch name := access.Name().Text(); {
	case name == "assign" && len(arguments) != 0:
		// The language declares one `assign`, `Object`'s, by whatever road it's reached: `globalThis.Object.assign`.
		return callerDataMutationAssignedOnto(typeChecker, arguments, depth, property)
	case name == "from" && receiver.Kind == ast.KindIdentifier && receiver.Text() == "Array" && len(arguments) == 1 &&
		depth > 0:
		return []callerDataMutationHanded{callerDataMutationCopyOf(arguments[0], depth, property)}
	case (name == "toSorted" || name == "toReversed") && depth > 0:
		return []callerDataMutationHanded{callerDataMutationCopyOf(receiver, depth, property)}
	case name == "with" && depth > 0:
		// `with(place, element)`.
		return callerDataMutationListHolding(receiver, arguments[min(1, len(arguments)):], depth)
	case name == "toSpliced" && depth > 0:
		// `toSpliced(start, count, ...elements)`.
		return callerDataMutationListHolding(receiver, arguments[min(2, len(arguments)):], depth)
	case name == "get" && !isObject:
		return []callerDataMutationHanded{callerDataMutationPartOf(receiver, depth+1, "")}
	case name == "flat" && depth > 0 && len(arguments) == 0:
		// A list beside plain elements, `[isNew ? { ...member } : []].flat()`, doesn't show how deep each one lay.
		inner := type_checking.GetNumberIndexType(typeChecker, typeChecker.GetTypeAtLocation(receiver))
		if inner != nil && checker.CheckerIsArrayOrTupleType(typeChecker, inner) {
			return []callerDataMutationHanded{callerDataMutationCopyOf(receiver, depth+1, "")}
		}
	case name == "values" && isObject && len(arguments) == 1 && depth > 0:
		return []callerDataMutationHanded{callerDataMutationCopyOf(arguments[0], depth, "")}
	case name == "values" && !isObject && depth > 0:
		return callerDataMutationOneOf(depth, "", receiver)
	case name == "entries" && isObject && len(arguments) == 1 && depth > 1:
		return callerDataMutationOneOf(depth-1, "", arguments[0])
	case name == "entries" && !isObject && depth > 1:
		return callerDataMutationOneOf(depth-1, "", receiver)
	}
	return nil
}

// callerDataMutationCollectedFrom is where a new Set or Map takes what it holds from. `new Set(members)` and a Map made
// from another share the elements of what they're made from. One made from a list of pairs,
// `new Map(Object.entries(members))`, has its values in the pairs. A change further inside a value is taken for one to
// the value, since a loop over a Map counts its pairs as a step and `get` doesn't.
func callerDataMutationCollectedFrom(
	program rule.Program,
	typeChecker *checker.Checker,
	made *ast.Node,
	depth int,
) []callerDataMutationHanded {
	name, arguments := ast.SkipParentheses(made.Expression()), made.Arguments()
	if depth == 0 || len(arguments) == 0 || name.Kind != ast.KindIdentifier ||
		!rule.IsLanguageLibraryComputation(program, typeChecker.GetSymbolAtLocation(name)) {
		return nil
	}
	from := typeChecker.GetTypeAtLocation(arguments[0])
	switch {
	case name.Text() == "Map" &&
		!type_checking.IsBuiltinSymbolLike(program, typeChecker, from, "Map", "ReadonlyMap"):
		return []callerDataMutationHanded{callerDataMutationPartOf(arguments[0], 2, "")}
	case name.Text() == "Map" || name.Text() == "Set":
		return []callerDataMutationHanded{callerDataMutationCopyOf(arguments[0], depth, "")}
	}
	return nil
}

// callerDataMutationElementCallbacks are the language's methods that hand a callback the elements of what they are
// called on, by the places of the parameters that take one.
var callerDataMutationElementCallbacks = map[string][]int{
	"forEach": {0}, "map": {0}, "flatMap": {0}, "filter": {0}, "find": {0}, "findLast": {0}, "findIndex": {0},
	"findLastIndex": {0}, "some": {0}, "every": {0}, "reduce": {1}, "reduceRight": {1},
	"sort": {0, 1}, "toSorted": {0, 1},
}

// callerDataMutationTakenFrom is what a name takes its value from, for a callback's parameter and for a variable a
// pattern declares. An element of an array pattern lies one deeper in what is taken apart. What `...rest` takes is new,
// and only what lies inside it is shared, until a property of it is given something else. Whether the name is written
// again is its asker's to know (callerDataMutationWalk).
func callerDataMutationTakenFrom(
	ruleContext rule.Context,
	program rule.Program,
	name *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	symbol := reference.ReadSymbol(ruleContext.TypeChecker, name)
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, symbol) {
		if declaration.Kind == ast.KindBindingElement && declaration.AsBindingElement().DotDotDotToken != nil &&
			(depth == 0 && property == "" ||
				correctnessNoCallerDataMutationIsPropertyWritten(ruleContext, symbol, depth, property)) {
			continue
		}
		holder, taken, by := callerDataMutationPatternHolder(declaration, depth, property)
		if holder.Kind == ast.KindParameter {
			collection := callerDataMutationElementsHandedTo(program, ruleContext.TypeChecker, holder)
			if collection != nil {
				return []callerDataMutationHanded{callerDataMutationPartOf(collection, taken+1, "")}
			}
			if hook := callerDataMutationStateUpdated(ruleContext, holder); hook != nil {
				// The state is the first of the two that `useState` gives back.
				return []callerDataMutationHanded{callerDataMutationPartOf(hook, taken+1, "")}
			}
			continue
		}
		if holder.Kind != ast.KindVariableDeclaration || holder == declaration {
			continue
		}
		if holder.Initializer() != nil {
			step := callerDataMutationTaken
			if declaration.AsBindingElement().DotDotDotToken != nil && declaration.Parent.Parent == holder {
				step = callerDataMutationCopied
			}
			return []callerDataMutationHanded{{holder.Initializer(), taken, by, step}}
		}
		if loop := holder.Parent.Parent; loop != nil && loop.Kind == ast.KindForOfStatement {
			return []callerDataMutationHanded{
				callerDataMutationPartOf(loop.AsForInOrOfStatement().Expression, taken+1, ""),
			}
		}
	}
	return nil
}

// callerDataMutationElementsHandedTo is the collection whose elements a callback's parameter takes, nil for any other
// parameter. A `reduce` with nothing to start from starts from the first element, so its running value is one too.
func callerDataMutationElementsHandedTo(
	program rule.Program,
	typeChecker *checker.Checker,
	parameter *ast.Node,
) *ast.Node {
	function := parameter.Parent
	call := ast.WalkUpParenthesizedExpressions(function.Parent)
	if call == nil || call.Kind != ast.KindCallExpression || len(call.Arguments()) == 0 ||
		ast.SkipParentheses(call.Arguments()[0]) != function {
		return nil
	}
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression {
		return nil
	}
	access := callee.AsPropertyAccessExpression()
	method, place := access.Name().Text(), slices.Index(function.Parameters(), parameter)
	isStart := (method == "reduce" || method == "reduceRight") && place == 0 && len(call.Arguments()) == 1
	if !isStart && !slices.Contains(callerDataMutationElementCallbacks[method], place) ||
		!rule.IsLanguageLibraryComputation(program, typeChecker.GetSymbolAtLocation(access.Name())) {
		return nil
	}
	return access.Expression
}

// callerDataMutationHandedOver are the arguments a call gives a changed parameter: the one at its place, or for a rest
// parameter each from its place on, whose array is the helper's own while the elements are what was handed. A spread at
// or before the place hides where it and everything after it land, so each of those may be the one. None where the call
// leaves the argument out.
func callerDataMutationHandedOver(call *ast.Node, change callerDataMutationChange) []callerDataMutationHanded {
	parameters := change.helper.Parameters()
	place := change.position
	if place > 0 && parameters[0].Name().Kind == ast.KindIdentifier && parameters[0].Name().Text() == "this" {
		// `this: Cart` is declared as a parameter and handed over by nobody.
		place--
	}
	depth := change.depth
	isRest := parameters[change.position].AsParameterDeclaration().DotDotDotToken != nil
	if isRest {
		depth--
	}
	if place < 0 || depth < 0 {
		return nil
	}
	var handed []callerDataMutationHanded
	isPlaceHidden := false
	for index, argument := range call.Arguments() {
		if argument.Kind == ast.KindSpreadElement && (index <= place || isRest || isPlaceHidden) {
			isPlaceHidden = true
			handed = append(handed, callerDataMutationPartOf(argument.Expression(), depth+1, ""))
		} else if index == place || isRest && index > place || isPlaceHidden {
			handed = append(handed, callerDataMutationOneOf(depth, change.property, argument)...)
		}
	}
	return handed
}

// callerDataMutationGivesNothingBack says whether a function gives back nothing, or a promise of nothing. One that
// asserts, `asserts value is ParcelType` or `asserts value`, returns nothing and still gives its caller an answer.
func callerDataMutationGivesNothingBack(
	program rule.Program,
	typeChecker *checker.Checker,
	function *ast.Node,
) bool {
	signature := typeChecker.GetSignatureFromDeclaration(function)
	return signature != nil &&
		callerDataMutationIsNothing(program, typeChecker, typeChecker.GetReturnTypeOfSignature(signature)) &&
		typeChecker.GetTypePredicateOfSignature(signature) == nil
}

// callerDataMutationIsNothing says whether a type is `void`, `undefined`, a promise of either, or a union of only
// those.
func callerDataMutationIsNothing(program rule.Program, typeChecker *checker.Checker, given *checker.Type) bool {
	if given == nil {
		return false
	}
	for part := range type_checking.UnionTypePartsSequence(given) {
		if type_checking.IsTypeFlagSet(part, checker.TypeFlagsVoidLike) {
			continue
		}
		if !type_checking.IsPromiseLike(program, typeChecker, part) ||
			!callerDataMutationIsNothing(program, typeChecker, typeChecker.GetPromisedTypeOfPromise(part)) {
			return false
		}
	}
	return true
}

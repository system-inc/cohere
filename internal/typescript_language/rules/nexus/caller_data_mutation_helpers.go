package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/wanted_signature"
)

// A helper is a function that only its own file calls: by its name, by a dot, by a `new`, or by a method of the
// language's that runs it, `entries.forEach(strip)`. What it does to
// what it's handed is judged by nexus/correctness-no-caller-data-mutation at its calls and nowhere else, whatever else
// it does and whether it gives something back. There one thing is asked: did what it changes come in from outside the
// function that makes the call? A parameter of that function did, and so did what a copy of one still shares, and
// React's state. Everything else is that function's own to have changed: what it made, what the module holds, what
// another call gave it.
//
// A call that hands such data on makes the change itself, so where its function is a helper too, the question goes on
// to that one's calls. An exported function, or a method that others can call, is asked for its change by whoever calls
// it where it gives nothing back and does nothing more, `addItem(cart, item)`, and is quiet. What counts as doing
// something more is callerDataMutationActReader's to say.

// callerDataMutationHelpers is what the rule has worked out about a file's helpers, kept while the file is judged.
type callerDataMutationHelpers struct {
	program rule.Program
	markers *type_checking.ContractMarkers
	graph   *callerDataMutationCallGraph
	// acts are what each function read so far does in its own body, and doingMore and changing whether it or any
	// function it reaches does something more, and whether any changes anything.
	acts      map[*ast.Node]callerDataMutationActs
	doingMore map[*ast.Node]bool
	changing  map[*ast.Node]bool
	// drafts is what each parameter asked about so far was found to be. A long function may write to one many times.
	drafts map[*ast.Node]bool
	// givers is how each parameter asked about so far is come by. It's the same whoever asks, where whether a parameter
	// is a draft rests on all that lead to it, so only the parameter that was asked about has its answer in drafts.
	givers map[*ast.Node]callerDataMutationGivers
	// walked are the changes whose callers have been judged, and findings what is to be reported.
	walked   map[callerDataMutationChange]bool
	findings callerDataMutationFindings
	// mayHoldState says the file may hold React's state.
	mayHoldState bool
}

// callerDataMutationGivers is how a function comes by a parameter, where that may be a draft: isHanded that a library
// hands one over somewhere, and parameters those that calls in the file pass on. isOnly is false where it may be given
// anything else: named in a place that no library hands a draft to, called with more or less than drafts, or reachable
// from another file.
type callerDataMutationGivers struct {
	parameters []*ast.Node
	isHanded   bool
	isOnly     bool
}

// callerDataMutationChange is a change a function makes: to the parameter at a position, depth elements down in it and
// by way of property where one is the first step, as callerDataMutationReached has them.
type callerDataMutationChange struct {
	helper   *ast.Node
	position int
	depth    int
	property string
}

// callerDataMutationDeepest is the depth a change is followed at when it's deeper. A walk down a tree hands on an
// element of what it was handed, so its own call puts the change one deeper each time round, without end. Only a list
// written inside a list inside a list, `strip([[[[entry]]]])`, tells depths past the first apart.
const callerDataMutationDeepest = 4

// callerDataMutationHelpersOf is the file's helpers, made on the first change that asks.
func callerDataMutationHelpersOf(
	ruleContext rule.Context,
	program rule.Program,
	markers *type_checking.ContractMarkers,
	findings callerDataMutationFindings,
) *callerDataMutationHelpers {
	return rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/helpers",
		func() *callerDataMutationHelpers {
			return &callerDataMutationHelpers{
				program:      program,
				markers:      markers,
				graph:        callerDataMutationHelperGraphOf(ruleContext, program),
				acts:         map[*ast.Node]callerDataMutationActs{},
				doingMore:    map[*ast.Node]bool{},
				changing:     map[*ast.Node]bool{},
				drafts:       map[*ast.Node]bool{},
				givers:       map[*ast.Node]callerDataMutationGivers{},
				walked:       map[callerDataMutationChange]bool{},
				findings:     findings,
				mayHoldState: callerDataMutationMayHoldState(ruleContext),
			}
		})
}

// callerDataMutationJudgeWrite judges a write through parameters, `[...home, ...away][0].points = 0`, each by itself:
// exempt by what somebody stated, left to the calls of its function, or reported where it's written. Elements that only
// change places in their lists are never reported there, though a call that hands over its caller's list to have them
// changed is.
//
// Mutates: findings what is to be reported is kept there until the file's end
func callerDataMutationJudgeWrite(
	ruleContext rule.Context,
	program rule.Program,
	markers *type_checking.ContractMarkers,
	findings callerDataMutationFindings,
	sources []callerDataMutationReached,
	write callerDataMutationWrite,
) {
	helpers := callerDataMutationHelpersOf(ruleContext, program, markers, findings)
	isNoted := map[*ast.Node]bool{}
	for _, reached := range callerDataMutationNotExempt(ruleContext, markers, sources) {
		parameter := correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter)
		changed := reached
		if callerDataMutationIsInItsOwn(ruleContext, helpers, &reached, write) {
			changed = callerDataMutationReached{parameter: reached.parameter}
		}
		switch {
		case helpers.isLeftToCalls(ruleContext, &changed):
			// One write is noted once, however many of the function's parameters it changes.
			if !isNoted[parameter.Parent] {
				isNoted[parameter.Parent] = true
				ruleContext.Note("helper " + callerDataMutationHelperName(parameter.Parent) + " in " +
					ruleContext.SourceFile.FileName().AsString())
			}
		case !callerDataMutationOnlyChangesPlaces(ruleContext.TypeChecker, write.at) &&
			!helpers.isDraft(ruleContext, parameter):
			findings.add(parameter, write.at, callerDataMutationWrittenMessage(ruleContext, &reached))
		}
	}
}

// isLeftToCalls says whether a change made through a parameter isn't its function's to answer for where it stands, and
// judges the calls that are to answer for it:
//
//   - the function is a helper, or whoever calls it asked for the change (isThereForTheChange), so each of its calls in
//     the file is judged;
//   - it's kept in a list or a record of the file's own, `const steps = [addTax, addShipping]`, whose calls can't be
//     followed.
//
// A function that is handed on is called where nothing here shows whose data it gets, `listen(strip)`, and so is a
// method written in an object, which goes wherever the object does. A decorator can put any other function in a
// method's place. None of those is a helper.
func (helpers *callerDataMutationHelpers) isLeftToCalls(
	ruleContext rule.Context,
	reached *callerDataMutationReached,
) bool {
	parameter := correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter)
	function := parameter.Parent
	if !helpers.graph.holds(function) || helpers.graph.escapes[function] || ast.HasDecorators(function) ||
		function.Parent.Kind == ast.KindObjectLiteralExpression ||
		!helpers.graph.isKeptInFile(ruleContext, function) && !helpers.isThereForTheChange(ruleContext, function) {
		return helpers.graph.isInKeptRecord(ruleContext, function)
	}
	// A name taken from an array pattern, `function strip([entry]: EntryInterface[])`, is an element of what the
	// parameter was handed.
	depth, property := reached.depth, reached.property
	for _, declaration := range rule.DeclarationsIn(ruleContext.SourceFile, reached.parameter) {
		_, depth, property = callerDataMutationPatternHolder(declaration, depth, property)
	}
	helpers.judgeCalls(ruleContext, callerDataMutationChange{
		helper:   function,
		position: slices.Index(function.Parameters(), parameter),
		depth:    min(depth, callerDataMutationDeepest),
		property: property,
	})
	return true
}

// judgeCalls judges every call of a function in the file by what it hands over in the changed parameter's place. A call
// that hands on its own caller's data makes the change itself: it is exempt as a write would be, left to the calls of
// the function it stands in, or reported. React's state is nobody's to change, whatever function hands it over.
func (helpers *callerDataMutationHelpers) judgeCalls(ruleContext rule.Context, change callerDataMutationChange) {
	if helpers.walked[change] {
		return
	}
	helpers.walked[change] = true
	for _, call := range slices.Concat(helpers.graph.callers[change.helper], helpers.graph.runs[change.helper]) {
		handedOver := callerDataMutationHandedOver(call, change)
		if helpers.graph.callee[call] != change.helper {
			// `entries.forEach(strip)`, whose method calls the helper it's handed.
			parameter := change.helper.Parameters()[change.position]
			handedOver = callerDataMutationHandedByMethod(call, parameter, change.depth, change.property)
		}
		for _, handed := range handedOver {
			sources := helpers.sourcesHanded(ruleContext, call, handed, false)
			for _, reached := range callerDataMutationNotExempt(ruleContext, helpers.markers, sources) {
				owner := reached.state
				if owner == nil {
					if helpers.isLeftToCalls(ruleContext, &reached) {
						continue
					}
					owner = correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter)
					if helpers.isDraft(ruleContext, owner) {
						continue
					}
				}
				helpers.findings.add(owner, call, callerDataMutationHandedMessage(
					ruleContext, change.helper, handed.expression, &reached, len(sources) == 1,
				))
			}
		}
	}
}

// isDraft says whether a parameter is a library's draft, there to be written to, and notes it. It's asked only of a
// change that would be reported, so a helper that takes a draft is judged at its calls all the same: a caller may hand
// it a real one.
func (helpers *callerDataMutationHelpers) isDraft(ruleContext rule.Context, parameter *ast.Node) bool {
	isDraft, isKnown := helpers.drafts[parameter]
	if !isKnown {
		// A function may be called with what another was handed, `change((draft) => clear(draft))`, so that one is
		// asked about as well, and so on. They're drafts together or the first isn't one, and only a library starts it.
		asked, isAsked, isStarted := []*ast.Node{parameter}, map[*ast.Node]bool{parameter: true}, false
		isDraft = true
		for index := 0; index < len(asked) && isDraft; index++ {
			givers, isRead := helpers.givers[asked[index]]
			if !isRead {
				givers = helpers.giversOf(ruleContext, asked[index])
				helpers.givers[asked[index]] = givers
			}
			isStarted, isDraft = isStarted || givers.isHanded, givers.isOnly
			for _, giver := range givers.parameters {
				if !isAsked[giver] {
					isAsked[giver] = true
					asked = append(asked, giver)
				}
			}
		}
		isDraft = isDraft && isStarted
		helpers.drafts[parameter] = isDraft
	}
	if !isDraft {
		return false
	}
	ruleContext.Note("draft " + rule.TokenSpelling(parameter.Name()) + " in " +
		ruleContext.SourceFile.FileName().AsString())
	return true
}

// giversOf reads how a function comes by a parameter from every place in the file that names the function.
func (helpers *callerDataMutationHelpers) giversOf(
	ruleContext rule.Context,
	parameter *ast.Node,
) callerDataMutationGivers {
	anything := callerDataMutationGivers{}
	givers := callerDataMutationGivers{isOnly: true}
	function := parameter.Parent
	var heldAt []*ast.Node
	if holding := wanted_signature.VariableHolding(function); holding != nil &&
		ast.GetCombinedModifierFlags(holding)&ast.ModifierFlagsExport == 0 &&
		ast.IsExternalOrCommonJSModule(ruleContext.SourceFile) {
		heldAt = callerDataMutationMentionsOf(
			ruleContext, ruleContext.TypeChecker.GetSymbolAtLocation(holding.Name()))
	}
	if callerDataMutationIsDraft(ruleContext, helpers.markers, parameter, heldAt) {
		return callerDataMutationGivers{isHanded: true, isOnly: true}
	}
	// A class that's named where a library takes a function isn't called as one, so a constructor is handed no draft.
	name := callerDataMutationNameOf(function)
	if name == nil || function.Kind == ast.KindConstructor || !callerDataMutationIsReferenceName(name) ||
		!helpers.graph.holds(function) || !helpers.graph.isKeptInFile(ruleContext, function) {
		return anything
	}
	reader := callerDataMutationDraftReader{markers: helpers.markers, typeChecker: ruleContext.TypeChecker}
	place, isRest := callerDataMutationPlaceOf(parameter)
	if place < 0 || isRest {
		return anything
	}
	whole := callerDataMutationChange{helper: function, position: slices.Index(function.Parameters(), parameter)}
	mentions := callerDataMutationMentionsOf(ruleContext, ruleContext.TypeChecker.GetSymbolAtLocation(name))
	for _, mention := range mentions {
		call := mention.Parent
		var handedOver []callerDataMutationHanded
		switch {
		case ast.IsCallExpression(call) && call.Expression() == mention:
			handedOver = callerDataMutationHandedOver(call, whole)
		case slices.Contains(helpers.graph.runs[function], call):
			// `draft.kids.forEach(clear)`, whose method calls the function it's handed.
			handedOver = callerDataMutationHandedByMethod(call, parameter, 0, "")
		case reader.isHandedDraft(mention, place):
			givers.isHanded = true
			continue
		default:
			return anything
		}
		var sources []callerDataMutationReached
		for _, handed := range handedOver {
			sources = append(sources, helpers.sourcesHanded(ruleContext, call, handed, true)...)
		}
		if len(sources) == 0 {
			return anything
		}
		for _, reached := range sources {
			if reached.state != nil || reached.isCopy {
				return anything
			}
			givers.parameters = append(givers.parameters,
				correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter))
		}
	}
	return givers
}

// sourcesHanded is everything a value that a call hands over is reached from: React's state, where the file may hold
// some, and then the parameters of the functions around the call, a callback's among them where those are asked for.
func (helpers *callerDataMutationHelpers) sourcesHanded(
	ruleContext rule.Context,
	call *ast.Node,
	handed callerDataMutationHanded,
	isCallbackAsked bool,
) []callerDataMutationReached {
	var sources []callerDataMutationReached
	if helpers.mayHoldState {
		toState := callerDataMutationNewWalk(helpers.program, helpers.markers, true)
		toState.isStateAsked, toState.call = true, call
		sources = callerDataMutationJoined(sources, handed.origins(ruleContext, toState))
	}
	toParameter := callerDataMutationNewWalk(helpers.program, helpers.markers, true)
	toParameter.call, toParameter.isCallbackAsked = call, isCallbackAsked
	return callerDataMutationJoined(sources, handed.origins(ruleContext, toParameter))
}

// callerDataMutationNotExempt is what a changed value is reached from without the parameters somebody stated the
// change of, each of which is noted once. Nobody can state that of React's state.
func callerDataMutationNotExempt(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	sources []callerDataMutationReached,
) []callerDataMutationReached {
	isExempt := map[*ast.Symbol]bool{nil: false}
	return slices.DeleteFunc(slices.Clone(sources), func(reached callerDataMutationReached) bool {
		if _, isKnown := isExempt[reached.parameter]; !isKnown {
			note, exempt := correctnessNoCallerDataMutationExemption(ruleContext, markers, reached.parameter)
			if exempt {
				ruleContext.Note(note)
			}
			isExempt[reached.parameter] = exempt
		}
		return isExempt[reached.parameter]
	})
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
	helpers *callerDataMutationHelpers,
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
		if len(correctnessNoCallerDataMutationOrigins(
			ruleContext,
			given.value,
			0,
			"",
			callerDataMutationNewWalk(helpers.program, helpers.markers, true),
		)) != 0 {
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

// isThereForTheChange says whether a function gives nothing back and does nothing more than work out values and change
// what it was handed, so whoever calls it asked for the change. Neither it nor any function of the file it reaches may
// do more. Lending a function a value that isn't its own to change, a table of the module's, is something more only
// where that function, or one it reaches, changes anything.
func (helpers *callerDataMutationHelpers) isThereForTheChange(ruleContext rule.Context, function *ast.Node) bool {
	changes := func(acts callerDataMutationActs) bool { return acts.changes }
	return callerDataMutationGivesNothingBack(helpers.program, ruleContext.TypeChecker, function) &&
		!helpers.anyReached(ruleContext, helpers.doingMore, function, func(acts callerDataMutationActs) bool {
			return acts.more || slices.ContainsFunc(acts.lends, func(borrower *ast.Node) bool {
				return helpers.anyReached(ruleContext, helpers.changing, borrower, changes)
			})
		})
}

// anyReached says whether the acts of a function, or of any function of the file it reaches, are what is asked for. The
// answer is kept in known for every function it holds for, since a file whose functions call each other in a long line
// asks about each of them in turn.
//
// Mutates: known what is found is kept there for the file
func (helpers *callerDataMutationHelpers) anyReached(
	ruleContext rule.Context,
	known map[*ast.Node]bool,
	function *ast.Node,
	isAskedFor func(acts callerDataMutationActs) bool,
) bool {
	// Each function the road passes, by the one it was come to from, and the first by itself.
	cameFrom := map[*ast.Node]*ast.Node{function: function}
	pending := []*ast.Node{function}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		answer, isKnown := known[current]
		if isKnown && !answer {
			continue
		}
		acts, isRead := helpers.acts[current]
		if !isRead {
			acts = callerDataMutationReadActs(
				ruleContext, helpers.program, helpers.markers, helpers.graph, current,
			)
			helpers.acts[current] = acts
		}
		if answer || isAskedFor(acts) {
			for passed := current; ; passed = cameFrom[passed] {
				known[passed] = true
				if passed == function {
					return true
				}
			}
		}
		for _, reached := range acts.reaches {
			if cameFrom[reached] == nil {
				cameFrom[reached] = current
				pending = append(pending, reached)
			}
		}
	}
	for passed := range cameFrom {
		known[passed] = false
	}
	return false
}

// callerDataMutationHandedSource is where an argument handed to a helper, or a part of one, takes its value from, by
// the ways a write isn't followed on its own: a cast, a choice between two, what a Map or `Object.values` gives back, a
// copy made by a call or by `new`, and what an object literal holds or spreads. The write in the helper would be
// reported if nothing were quiet, so a way left out here is a change nobody hears of. Empty for an expression that is
// none of these. A callback's element, `members.forEach((member) => strip(member))`, and what a pattern takes are
// names, which correctnessNoCallerDataMutationOrigin follows.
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
		switch binary := expression.AsBinaryExpression(); binary.OperatorToken.Kind {
		case ast.KindBarBarToken, ast.KindQuestionQuestionToken:
			return callerDataMutationOneOf(depth, property, binary.Left, binary.Right)
		case ast.KindAmpersandAmpersandToken:
			// `isNew && lines` gives its left side only where that is false, null or the like, which nothing changes.
			return callerDataMutationOneOf(depth, property, binary.Right)
		}
	case ast.KindCallExpression:
		return callerDataMutationHeldBy(program, ruleContext.TypeChecker, expression, depth, property)
	case ast.KindNewExpression:
		return callerDataMutationCollectedFrom(program, ruleContext.TypeChecker, expression, depth)
	case ast.KindObjectLiteralExpression:
		return callerDataMutationPutUnder(ruleContext.TypeChecker, expression, depth, property)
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

// callerDataMutationTakenFrom is what a callback's parameter is handed: by the language's method that runs it, or by
// the setter of a state, which hands over the first of the pair `useState` gives back. Empty for any other parameter.
func callerDataMutationTakenFrom(
	ruleContext rule.Context,
	program rule.Program,
	parameter *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	call := ast.WalkUpParenthesizedExpressions(parameter.Parent.Parent)
	if callerDataMutationIsRunByMethod(program, ruleContext.TypeChecker, call, parameter.Parent) {
		return callerDataMutationHandedByMethod(call, parameter, depth, property)
	}
	if hook := callerDataMutationStateUpdated(ruleContext, parameter); hook != nil {
		return []callerDataMutationHanded{callerDataMutationPartOf(hook, depth+1, "")}
	}
	return nil
}

// callerDataMutationIsRunByMethod says whether a call is of one of the language's methods that hand a callback the
// elements they go through, and callback is what it's handed first: a function written there, or a name for one.
func callerDataMutationIsRunByMethod(
	program rule.Program,
	typeChecker *checker.Checker,
	call *ast.Node,
	callback *ast.Node,
) bool {
	if call == nil || call.Kind != ast.KindCallExpression || len(call.Arguments()) == 0 ||
		ast.SkipParentheses(call.Arguments()[0]) != callback {
		return false
	}
	callee := ast.SkipParentheses(call.Expression())
	return callee.Kind == ast.KindPropertyAccessExpression &&
		len(callerDataMutationElementCallbacks[callee.Name().Text()]) != 0 &&
		rule.IsLanguageLibraryComputation(program, typeChecker.GetSymbolAtLocation(callee.Name()))
}

// callerDataMutationHandedByMethod is what such a call hands a parameter of its callback, for a change that lies depth
// elements down in it by way of property: an element, or the whole that is gone through, which every method but a sort
// hands over last. A reducer's running value is what the `reduce` starts from, the first element where that is nothing,
// and then whatever the reducer gave back before.
func callerDataMutationHandedByMethod(
	call *ast.Node,
	parameter *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	callee := ast.SkipParentheses(call.Expression())
	elements := callerDataMutationElementCallbacks[callee.Name().Text()]
	last := elements[0] + 2
	place, isRest := callerDataMutationPlaceOf(parameter)
	depthThere := depth
	if isRest {
		depthThere--
	}
	var handed []callerDataMutationHanded
	for at := place; depthThere >= 0 && (at == place || isRest && at <= last); at++ {
		isRunning := at == 0 && elements[0] == 1
		switch {
		case isRunning && len(call.Arguments()) > 1:
			handed = append(handed, callerDataMutationOneOf(depthThere, property, call.Arguments()[1])...)
		case isRunning || slices.Contains(elements, at):
			handed = append(handed, callerDataMutationPartOf(callee.Expression(), depthThere+1, ""))
		case at == last && len(elements) == 1:
			handed = append(handed, callerDataMutationOneOf(depthThere, property, callee.Expression())...)
		}
		if isRunning {
			answers := callerDataMutationAnswersOf(parameter.Parent)
			handed = append(handed, callerDataMutationOneOf(depthThere, property, answers...)...)
		}
	}
	return handed
}

// callerDataMutationAnswersOf are the expressions a function gives back.
func callerDataMutationAnswersOf(function *ast.Node) []*ast.Node {
	if function.Body().Kind != ast.KindBlock {
		return []*ast.Node{function.Body()}
	}
	var answers []*ast.Node
	ast.ForEachReturnStatement(function.Body(), func(statement *ast.Node) bool {
		if statement.Expression() != nil {
			answers = append(answers, statement.Expression())
		}
		return false
	})
	return answers
}

// callerDataMutationPlaceOf is the place in a call whose argument a parameter takes, and whether it takes all from
// there on. `this: Cart` is declared as a parameter and handed over by nobody.
func callerDataMutationPlaceOf(parameter *ast.Node) (place int, isRest bool) {
	parameters := parameter.Parent.Parameters()
	place = slices.Index(parameters, parameter)
	if place > 0 && parameters[0].Name().Kind == ast.KindIdentifier && parameters[0].Name().Text() == "this" {
		place--
	}
	return place, parameter.AsParameterDeclaration().DotDotDotToken != nil
}

// callerDataMutationHandedOver are the arguments a call gives a changed parameter: the one at its place, or for a rest
// parameter each from its place on, whose array is the helper's own while the elements are what was handed. A spread at
// or before the place hides where it and everything after it land, so each of those may be the one. A call that
// leaves the argument out hands over the parameter's default, which may be another thing it was handed, `into = rows`,
// and nothing where there is none.
func callerDataMutationHandedOver(call *ast.Node, change callerDataMutationChange) []callerDataMutationHanded {
	parameter := change.helper.Parameters()[change.position]
	place, isRest := callerDataMutationPlaceOf(parameter)
	depth := change.depth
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
	if usual := parameter.Initializer(); usual != nil && len(handed) == 0 {
		return callerDataMutationOneOf(depth, change.property, usual)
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

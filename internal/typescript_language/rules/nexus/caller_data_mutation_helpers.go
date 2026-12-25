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
// its writes stay reported. What counts as doing something more is callerDataMutationActReader's to say.

// callerDataMutationHelpers is what the rule has worked out about a file's helpers, kept while the file is judged.
type callerDataMutationHelpers struct {
	program rule.Program
	graph   *callerDataMutationCallGraph
	// acts are what each function read so far does in its own body.
	acts map[*ast.Node]callerDataMutationActs
	// walked are the changes whose callers have been judged, and reported the calls found among them.
	walked   map[callerDataMutationChange]bool
	reported map[*ast.Node]bool
	// mayHoldState says the file may hold React's state, and changesState whether each change asked about is made to it.
	mayHoldState bool
	changesState map[callerDataMutationChange]bool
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
				program:      program,
				graph:        callerDataMutationHelperGraphOf(ruleContext),
				acts:         map[*ast.Node]callerDataMutationActs{},
				walked:       map[callerDataMutationChange]bool{},
				reported:     map[*ast.Node]bool{},
				mayHoldState: callerDataMutationMayHoldState(ruleContext),
				changesState: map[callerDataMutationChange]bool{},
			}
		})
}

// callerDataMutationJudgeWrite judges a write through a parameter: exempt by what somebody stated, quiet in a helper
// whose callers are judged instead, or reported where it's written, as one is that changes React's state.
func callerDataMutationJudgeWrite(
	ruleContext rule.Context,
	program rule.Program,
	markers *type_checking.ContractMarkers,
	reached *callerDataMutationReached,
	written *ast.Node,
) {
	if note, exempt := correctnessNoCallerDataMutationExemption(ruleContext, markers, reached.parameter); exempt {
		ruleContext.Note(note)
		return
	}
	helpers := callerDataMutationHelpersOf(ruleContext, program)
	change, quiet := helpers.quietChange(ruleContext, markers, reached)
	if quiet && callerDataMutationIsInItsOwn(ruleContext, program, reached, written) {
		change, quiet = helpers.quietChange(ruleContext, markers, &callerDataMutationReached{parameter: reached.parameter})
	}
	if !quiet || helpers.isMadeToState(ruleContext, markers, change) {
		ruleContext.ReportNode(written, correctnessNoCallerDataMutationMessage())
		return
	}
	ruleContext.Note("helper " + callerDataMutationHelperName(change.helper) + " in " +
		ruleContext.SourceFile.FileName().AsString())
	helpers.judgeCalls(ruleContext, markers, change)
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
	written *ast.Node,
) bool {
	const erased = ast.OEKParentheses | ast.OEKNonNullAssertions
	holder := ast.SkipOuterExpressions(written.Expression(), erased)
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
	for _, name := range correctnessNoCallerDataMutationWritesTo(ruleContext, reached.parameter, reached.property) {
		access := ast.WalkUpParenthesizedExpressions(name.Parent)
		if correctnessNoCallerDataMutationOrigin(
			ruleContext,
			type_checking.AssignedValue(access),
			0,
			"",
			callerDataMutationNewWalk(program, true),
		) != nil {
			return false
		}
		statement := ast.WalkUpParenthesizedExpressions(type_checking.WriteOf(access).Parent)
		isGivenBefore = isGivenBefore || statement.Kind == ast.KindExpressionStatement &&
			statement.End() <= written.Pos() &&
			ast.FindAncestor(written, func(around *ast.Node) bool { return around == statement.Parent }) != nil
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
// helper. A name taken from an array pattern, `function strip([entry]: EntryInterface[])`, is an element of what the
// parameter was handed.
func (helpers *callerDataMutationHelpers) quietChange(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	reached *callerDataMutationReached,
) (callerDataMutationChange, bool) {
	parameter := correctnessNoCallerDataMutationParameterOf(ruleContext, reached.parameter)
	if parameter == nil || parameter.Parent == nil || !helpers.isQuiet(ruleContext, markers, parameter.Parent) {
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

// isQuiet says whether a function is a helper whose changes its callers answer for. The file has to show who they are:
// one handed on as a value, `members.forEach(strip)` or `{ strip }`, is called where nothing shows whose data it gets,
// and so is a method written in an object, which goes wherever the object does. An exported one counts by the calls in
// this file. A decorator can put any other function in a method's place, so a decorated one can't be read.
func (helpers *callerDataMutationHelpers) isQuiet(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
	function *ast.Node,
) bool {
	return helpers.graph.holds(function) &&
		!helpers.graph.escapes[function] &&
		function.Parent.Kind != ast.KindObjectLiteralExpression &&
		!ast.HasDecorators(function) &&
		callerDataMutationGivesNothingBack(helpers.program, ruleContext.TypeChecker, function) &&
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
// helper of its own, whose callers are judged in turn, or reported.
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
			if outer, quiet := helpers.quietChange(ruleContext, markers, reached); quiet {
				helpers.judgeCalls(ruleContext, markers, outer)
				continue
			}
			if !helpers.reported[call] {
				helpers.reported[call] = true
				ruleContext.ReportNode(call, callerDataMutationHandedMessage(change.helper, reached))
			}
		}
	}
}

// isMadeToState says whether a change a quiet helper makes is ever made to React's state: a call of it in the file hands
// the state over in the changed parameter's place, or a call that hands on its own caller's data stands in a helper
// whose change is. It follows the roads judgeCalls does and stops where that does, and it's asked before that says
// anything, so a write is reported where it stands or at its calls and never both.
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
	seen := map[callerDataMutationChange]bool{change: true}
	pending := []callerDataMutationChange{change}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, call := range helpers.graph.callers[current.helper] {
			for _, handed := range callerDataMutationHandedOver(call, current) {
				toState := callerDataMutationNewWalk(helpers.program, true)
				toState.isStateAsked = true
				if handed.origin(ruleContext, toState) != nil {
					helpers.changesState[change] = true
					return true
				}
				reached := handed.origin(ruleContext, callerDataMutationNewWalk(helpers.program, true))
				if reached == nil {
					continue
				}
				if _, exempt := correctnessNoCallerDataMutationExemption(ruleContext, markers, reached.parameter); exempt {
					continue
				}
				if outer, quiet := helpers.quietChange(ruleContext, markers, reached); quiet && !seen[outer] {
					seen[outer] = true
					pending = append(pending, outer)
				}
			}
		}
	}
	for passed := range seen {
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

// callerDataMutationHanded is an expression a changed value comes from, and where in it the change lies, as
// callerDataMutationReached has it. step is how the value comes from it.
type callerDataMutationHanded struct {
	expression *ast.Node
	depth      int
	property   string
	step       callerDataMutationStep
}

// callerDataMutationStep is how a value comes from the expression it's followed to.
type callerDataMutationStep int

const (
	// callerDataMutationSame is the value itself, under another name or put in something new.
	callerDataMutationSame callerDataMutationStep = iota
	// callerDataMutationTaken is a part taken out of what the expression holds: a property, an element.
	callerDataMutationTaken
	// callerDataMutationCopied is a copy one level deep, which shares what lies in the place the change does.
	callerDataMutationCopied
)

// origin is what the value is reached from, by a walk that goes on through its expression.
func (from callerDataMutationHanded) origin(
	ruleContext rule.Context,
	walk *callerDataMutationWalk,
) *callerDataMutationReached {
	return from.through(
		correctnessNoCallerDataMutationOrigin(ruleContext, from.expression, from.depth, from.property, walk),
	)
}

// through is what a value is reached from, told apart by this last step to it: a copy is handed on as one until a part
// is taken out of it, which is the caller's own again. Of a copy of a copy, the first one made says what is shared.
func (from callerDataMutationHanded) through(reached *callerDataMutationReached) *callerDataMutationReached {
	if reached == nil {
		return nil
	}
	arrived := *reached
	switch from.step {
	case callerDataMutationTaken:
		arrived.isCopy, arrived.shared = false, ""
	case callerDataMutationCopied:
		if !arrived.isCopy {
			arrived.isCopy, arrived.shared = true, from.property
		}
	}
	return &arrived
}

// callerDataMutationHandedSource is where an argument handed to a helper, or a part of one, takes its value from, by
// the ways a write isn't followed on its own: a callback's element, `members.forEach((member) => strip(member))`, a
// name taken from a pattern, a cast, a choice between two, what a Map or `Object.values` gives back, a copy made by a
// call, and what an object literal holds or spreads. The write in the helper would be reported if nothing were quiet, so a way left out here is
// a change nobody hears of. Empty for an expression that is none of these.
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
	case ast.KindObjectLiteralExpression:
		return callerDataMutationPutUnder(ruleContext.TypeChecker, expression, depth, property)
	case ast.KindIdentifier:
		return callerDataMutationTakenFrom(ruleContext, program, expression, depth, property)
	}
	return nil
}

// callerDataMutationOneOf is a value that is one of those written, with the change where it was.
func callerDataMutationOneOf(depth int, property string, written ...*ast.Node) []callerDataMutationHanded {
	var held []callerDataMutationHanded
	for _, value := range written {
		held = append(held, callerDataMutationHanded{expression: value, depth: depth, property: property})
	}
	return held
}

// callerDataMutationCopyOf is a value that is a copy one level deep of the one written.
func callerDataMutationCopyOf(written *ast.Node, depth int, property string) callerDataMutationHanded {
	return callerDataMutationHanded{written, depth, property, callerDataMutationCopied}
}

// callerDataMutationPutUnder is what an object literal may hold under property: what it's written with there, or what
// it spreads, whose own objects a copy shares, `{ ...member }`. A later member wins over an earlier one, so nothing is
// read before one that always sets the property: its own, or a spread whose type has it. A name worked out as it runs,
// `[key]: value`, may be any, and settles nothing. None where the change is to the literal itself, which is new.
func callerDataMutationPutUnder(
	typeChecker *checker.Checker,
	literal *ast.Node,
	depth int,
	property string,
) []callerDataMutationHanded {
	var held []callerDataMutationHanded
	if property == "" {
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
func callerDataMutationBrings(
	typeChecker *checker.Checker,
	copied *ast.Node,
	property string,
) (mayBring bool, alwaysBrings bool) {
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
		if property == "" {
			break
		}
		if copied.Kind == ast.KindSpreadElement {
			held = append(held, callerDataMutationHanded{copied.Expression(), depth + 1, "", callerDataMutationTaken})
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
// `with` give a new list of the same elements, the last two with what they put in it.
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
	case name == "assign" && isObject && len(arguments) != 0:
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
		return []callerDataMutationHanded{{receiver, depth + 1, "", callerDataMutationTaken}}
	case (name == "values" || name == "entries") && isObject && len(call.Arguments()) == 1:
		return []callerDataMutationHanded{{expression: call.Arguments()[0], depth: max(depth, 1)}}
	case (name == "values" || name == "entries") && !isObject:
		return []callerDataMutationHanded{{expression: receiver, depth: max(depth, 1)}}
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
				correctnessNoCallerDataMutationIsPropertyWritten(ruleContext, symbol, property)) {
			continue
		}
		holder, taken, by := callerDataMutationPatternHolder(declaration, depth, property)
		if holder.Kind == ast.KindParameter {
			collection := callerDataMutationElementsHandedTo(program, ruleContext.TypeChecker, holder)
			if collection != nil {
				return []callerDataMutationHanded{{collection, taken + 1, "", callerDataMutationTaken}}
			}
			if hook := callerDataMutationStateUpdated(ruleContext, holder); hook != nil {
				// The state is the first of the two that `useState` gives back.
				return []callerDataMutationHanded{{hook, taken + 1, "", callerDataMutationTaken}}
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
				{loop.AsForInOrOfStatement().Expression, taken + 1, "", callerDataMutationTaken},
			}
		}
	}
	return nil
}

// callerDataMutationElementsHandedTo is the collection whose elements a callback's parameter takes, nil for any other
// parameter. A `reduce` with nothing to start from starts from the first element, so there its running value is one too.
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
			handed = append(handed, callerDataMutationHanded{argument.Expression(), depth + 1, "", callerDataMutationTaken})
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

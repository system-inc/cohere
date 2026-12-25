package nexus

import (
	"maps"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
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

// callerDataMutationOnlyNew asks about one change of one helper: is every value its calls hand over new, and does the
// helper keep it to itself?
type callerDataMutationOnlyNew struct {
	ruleContext rule.Context
	helpers     *callerDataMutationHelpers
	// change is the change asked about, to the value itself that the helper is handed.
	change callerDataMutationChange
	// cycle are the functions that call each other round in a ring with the helper, itself among them. A call from one
	// of them that hands on what it was handed says nothing, and the calls from outside decide.
	cycle []*ast.Node
	// taken are the parameters the ring takes the value by.
	taken map[*ast.Node]bool
	// isAnswering says that taken also holds what one call hands another function of the file (isAnswerTo).
	isAnswering bool
	// inside are the names that may hold the value within the helper, all of whose uses have been followed.
	inside map[*ast.Symbol]bool
}

// callerDataMutationIsOnlyHandedNew says whether a change in a helper is only ever made to something new that nobody
// else gets to see. Only a change to the value itself counts: `items[0].isSeen = true` in a list just made is a change
// to the caller's own card.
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
	cycle := helpers.graph.cycle(change.helper)
	if cycle == nil {
		cycle = []*ast.Node{change.helper}
	}
	only := callerDataMutationOnlyNew{
		ruleContext: ruleContext,
		helpers:     helpers,
		change:      change,
		cycle:       cycle,
		taken:       map[*ast.Node]bool{},
		inside:      map[*ast.Symbol]bool{},
	}
	helpers.onlyHandedNew[change] = only.isEveryCallNew()
	return helpers.onlyHandedNew[change]
}

// callerDataMutationIsToTheValueItself says whether a change is to the very value a helper is handed, and not to an
// element or a property's object inside it.
func callerDataMutationIsToTheValueItself(change callerDataMutationChange) bool {
	return change == callerDataMutationChange{helper: change.helper, position: change.position}
}

// givenBackBy is what a call of the library's changes and gives back, `items` in `items.sort(byName)` and `notices` in
// `notices.set(id, notice)`, nil for any other expression.
func (only callerDataMutationOnlyNew) givenBackBy(value *ast.Node) *ast.Node {
	write, isWritten := callerDataMutationWriteAt(value)
	if value.Kind != ast.KindCallExpression || !isWritten || !write.isMade(only.ruleContext) ||
		!write.isHanded && !callerDataMutationGivingBack[write.method.Text()] {
		return nil
	}
	return write.holder
}

// isEveryCallNew says whether every call from outside hands over something new, of which there has to be one, and
// nothing in the ring lets it out. A call within the ring hands on what its own function was handed, so that one's
// calls are asked about too.
func (only callerDataMutationOnlyNew) isEveryCallNew() bool {
	graph := only.helpers.graph
	if !only.keepsInside(only.change) {
		return false
	}
	isCalled := false
	pending := []callerDataMutationChange{only.change}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		for _, call := range graph.callers[current.helper] {
			isCalled = isCalled || !slices.Contains(only.cycle, graph.caller[call])
			everything := callerDataMutationHandedOver(call, current)
			usual := callerDataMutationParameterOf(current).Initializer()
			if len(everything) == 0 && usual != nil && !only.isNew(usual, usual, map[*ast.Node]bool{}) {
				// A call that leaves the argument out hands over the parameter's default.
				return false
			}
			for _, handed := range everything {
				reached := handed.origin(only.ruleContext, callerDataMutationNewWalk(only.helpers.program, true))
				if reached != nil {
					outer, isRead := only.helpers.changeOf(only.ruleContext, reached)
					if !isRead || !slices.Contains(only.cycle, outer.helper) ||
						!callerDataMutationIsToTheValueItself(outer) {
						return false
					}
					if !only.taken[callerDataMutationParameterOf(outer)] {
						if !only.keepsInside(outer) {
							return false
						}
						pending = append(pending, outer)
					}
				}
				if handed.depth != 0 || !only.isNew(handed.expression, call, map[*ast.Node]bool{}) {
					return false
				}
			}
		}
	}
	return isCalled
}

// keepsInside says whether a function of the ring lets nobody see what it's handed: the file keeps the function to
// itself, and the value doesn't leave it. Its parameter is taken to hold something new from then on, which is what
// isEveryCallNew goes on to ask of each call.
func (only callerDataMutationOnlyNew) keepsInside(change callerDataMutationChange) bool {
	if !only.isKeptInFile(change.helper) {
		return false
	}
	only.taken[callerDataMutationParameterOf(change)] = true
	names, stays := callerDataMutationFollow(only.ruleContext, only.helpers, change)
	maps.Copy(only.inside, names)
	return stays
}

// callerDataMutationParameterOf is the parameter a change is made through.
func callerDataMutationParameterOf(change callerDataMutationChange) *ast.Node {
	return change.helper.Parameters()[change.position]
}

// isKeptInFile says whether every call of a function can be seen here: it's exported in no way, it's no method another
// file can call, and the file is a module, whose names no other file has.
func (only callerDataMutationOnlyNew) isKeptInFile(function *ast.Node) bool {
	if only.helpers.graph.exported[function] || !ast.IsExternalOrCommonJSModule(only.ruleContext.SourceFile) {
		return false
	}
	if variable := callerDataMutationConstHolding(function); variable != nil {
		return ast.GetCombinedModifierFlags(variable)&ast.ModifierFlagsExport == 0
	}
	return !callerDataMutationIsCallableFromElsewhere(function)
}

// isNew says whether an expression, handed over by call or given to a name that is, makes its value there, so that
// nothing else holds it. Anything that can't be told is not new.
//
// Mutates: seen the recursion keeps each name and each function it has asked about, so one that takes its own value
// back ends
func (only callerDataMutationOnlyNew) isNew(expression *ast.Node, call *ast.Node, seen map[*ast.Node]bool) bool {
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	switch value.Kind {
	case ast.KindArrayLiteralExpression, ast.KindObjectLiteralExpression:
		return true
	case ast.KindNewExpression:
		return callerDataMutationIsCollection(only.ruleContext, only.helpers.program, value.Expression())
	case ast.KindConditionalExpression:
		conditional := value.AsConditionalExpression()
		return only.isNew(conditional.WhenTrue, call, seen) && only.isNew(conditional.WhenFalse, call, seen)
	case ast.KindBinaryExpression:
		binary := value.AsBinaryExpression()
		return ast.IsLogicalOrCoalescingBinaryOperator(binary.OperatorToken.Kind) &&
			only.isNew(binary.Left, call, seen) && only.isNew(binary.Right, call, seen)
	case ast.KindIdentifier:
		return only.isNameNew(value, call, seen)
	case ast.KindCallExpression:
		return only.isResultNew(value, call, seen)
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
		return callerDataMutationIsStructuredClone(only.ruleContext, callee)
	}
	return false
}

// isAnswerTo says whether what a function of the file answers one call is new. Where the call hands over a name that's
// being asked about, as `lines = collapse(lines)` does while another helper changes lines, and the function keeps that
// inside, the answer may be that value. Neither a function that may call itself again, with something else, nor one it
// goes on to call is read this way, so a file whose functions all call each other is never walked road by road.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isAnswerTo(function *ast.Node, call *ast.Node, seen map[*ast.Node]bool) bool {
	answering, asked := only, seen
	for position, parameter := range function.Parameters() {
		change := callerDataMutationChange{helper: function, position: position}
		handed := callerDataMutationHandedOver(call, change)
		if only.isAnswering || only.taken[parameter] || len(handed) != 1 || handed[0].depth != 0 ||
			!only.isAsked(handed[0].expression, seen) || only.helpers.graph.cycle(function) != nil {
			continue
		}
		if names, stays := callerDataMutationFollow(only.ruleContext, only.helpers, change); stays {
			answering.isAnswering, asked = true, map[*ast.Node]bool{}
			answering.taken, answering.inside = maps.Clone(answering.taken), maps.Clone(answering.inside)
			answering.taken[parameter] = true
			maps.Copy(answering.inside, names)
		}
	}
	return answering.isAnswerNew(function, asked)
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
// since each of its calls is asked for something new, and what any other function was handed doesn't.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isAnswerNew(function *ast.Node, seen map[*ast.Node]bool) bool {
	if seen[function] {
		return true
	}
	seen[function] = true
	if !callerDataMutationRunsAsWritten(function) || ast.GetFunctionFlags(function) != ast.FunctionFlagsNormal {
		return false
	}
	body := function.Body()
	if body.Kind != ast.KindBlock {
		return only.isNew(body, body, seen)
	}
	isGiven := false
	isAnother := ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
		given := statement.Expression()
		isGiven = isGiven || given != nil
		return given != nil && !only.isNew(given, given, seen)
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
	variable := declarations[0]
	if only.taken[variable] || seen[variable] {
		return true
	}
	seen[variable] = true
	// What `...rest` takes is a new list, or a new object.
	isMade := variable.Kind == ast.KindBindingElement && variable.AsBindingElement().DotDotDotToken != nil
	if isMade {
		variable, _, _ = callerDataMutationPatternHolder(variable, 0, "")
	}
	if variable.Kind != ast.KindVariableDeclaration ||
		ast.GetCombinedModifierFlags(variable)&ast.ModifierFlagsExport != 0 ||
		!only.inside[symbol] && !callerDataMutationRunsOncePerMaking(variable, call) {
		return false
	}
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
	return isMade && (only.inside[symbol] || !slices.ContainsFunc(
		callerDataMutationMentionsOf(only.ruleContext, symbol),
		func(mention *ast.Node) bool { return mention != name && !only.isHarmless(mention, call, symbol) },
	))
}

// isHarmless says whether a mention of a name, other than the one call hands over, can't show anybody the change: it
// writes the name, it reads a number off it on the way into call, `sortRange(copy, 0, copy.length - 1)`, it only puts
// something in the value before call, or the name holds an answer by then: call's own, or before call another's.
func (only callerDataMutationOnlyNew) isHarmless(mention *ast.Node, call *ast.Node, symbol *ast.Symbol) bool {
	if type_checking.AssignedValue(mention) != nil {
		return true
	}
	// A function that stands between the two may run at any time.
	if ast.GetContainingFunction(mention) == ast.GetContainingFunction(call) {
		if ast.IsNodeDescendantOf(mention, call) {
			return only.isPrimitiveRead(mention)
		}
		// After `lines = expand(lines);` the name holds that answer, and whether it's new is asked of each value a name
		// is given.
		if mention.End() <= call.Pos() && only.isTakenBack(callerDataMutationOutermost(mention).Parent, symbol) ||
			only.isFilling(mention, call, symbol) {
			return true
		}
	}
	// A function that is declared can be called above the line it stands on.
	return only.isTakenBack(call, symbol) && mention.Pos() >= call.End() &&
		ast.FindAncestor(mention, func(around *ast.Node) bool {
			return around.Kind == ast.KindFunctionDeclaration && !ast.IsNodeDescendantOf(call, around)
		}) == nil
}

// isPrimitiveRead says whether a mention only reads a number, a word or the like off the value, which no later change
// shows in.
func (only callerDataMutationOnlyNew) isPrimitiveRead(mention *ast.Node) bool {
	read := mention.Parent
	return (read.Kind == ast.KindPropertyAccessExpression || read.Kind == ast.KindElementAccessExpression) &&
		read.Expression() == mention && callerDataMutationIsPrimitive(only.ruleContext.TypeChecker, read)
}

// isFilling says whether a mention stands in a statement that does nothing but put something in the value, and that is
// done before call: `chain.push(folder);`, `totals[key] = (totals[key] ?? 0) + 1;`. Where what the statement gives is
// used, `const size = chain.push(folder);`, the value has been read.
func (only callerDataMutationOnlyNew) isFilling(mention *ast.Node, call *ast.Node, symbol *ast.Symbol) bool {
	statement := ast.FindAncestorKind(mention, ast.KindExpressionStatement)
	if statement == nil || statement.End() > call.Pos() {
		return false
	}
	filled := only.filledBy(ast.SkipParentheses(statement.Expression()))
	return filled != nil && reference.ReadSymbol(only.ruleContext.TypeChecker, filled) == symbol &&
		(filled == mention || only.isPrimitiveRead(mention))
}

// filledBy is the name whose value an expression changes and does nothing else with, nil where it does anything else.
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
	if !isWritten || !write.isMade(only.ruleContext) {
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

// callerDataMutationRunsOncePerMaking says whether a call runs at most once each time a variable is declared: between
// the two stands no function, which may be run again, and no loop, whose second turn hands over what the first changed.
func callerDataMutationRunsOncePerMaking(variable *ast.Node, call *ast.Node) bool {
	for node := call; node.Parent != nil; node = node.Parent {
		around := node.Parent
		isAroundBoth := ast.IsNodeDescendantOf(variable, around)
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

// callerDataMutationMentionsOf is every place in the file that reads or writes a variable's value, a type that names it
// left out, since that's gone when the code runs. The file's names are found in one walk, on the first ask.
func callerDataMutationMentionsOf(ruleContext rule.Context, symbol *ast.Symbol) []*ast.Node {
	inFile := rule.Cached(ruleContext.FileCache, "nexus/correctness-no-caller-data-mutation/mentions",
		func() map[string][]*ast.Node {
			names := map[string][]*ast.Node{}
			var visit ast.Visitor
			visit = func(node *ast.Node) bool {
				if node.Kind == ast.KindIdentifier && reference.IsValueReference(node) {
					names[node.Text()] = append(names[node.Text()], node)
				}
				return node.ForEachChild(visit)
			}
			ruleContext.SourceFile.AsNode().ForEachChild(visit)
			return names
		})
	var mentions []*ast.Node
	for _, name := range inFile[symbol.Name()] {
		if reference.ReadSymbol(ruleContext.TypeChecker, name) == symbol {
			mentions = append(mentions, name)
		}
	}
	return mentions
}

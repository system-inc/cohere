package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// A helper that changes what it's handed and gives it back, `shuffle(items)`, looks as if it made a second value, so
// its change is reported where it's written. Where the file keeps the helper to itself and only ever hands it something
// new, `shuffle([...cards])`, nobody is left to be surprised, and nexus/correctness-no-caller-data-mutation is quiet.
//
// Something new that has a name counts only where nothing else reads the name. In `const kept = [...cards]; const dealt
// = shuffle(kept); compare(kept, dealt)` the surprise is whole, though nobody's caller is in it.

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

// callerDataMutationOnlyNew asks one question about one helper: is every value its calls hand over new?
type callerDataMutationOnlyNew struct {
	ruleContext rule.Context
	helpers     *callerDataMutationHelpers
	// change is the change asked about, to the value itself that the helper is handed.
	change callerDataMutationChange
	// cycle are the functions that call each other round in a ring with the helper, itself among them. A call from one
	// of them that hands on what it was handed says nothing, and the calls from outside decide.
	cycle []*ast.Node
}

// callerDataMutationIsOnlyHandedNew says whether a change in a helper that gives back what it changed is only ever made
// to something new. Only a change to the value itself counts: `items[0].isSeen = true` in a list just made is a change
// to the caller's own card.
func callerDataMutationIsOnlyHandedNew(
	ruleContext rule.Context,
	markers *type_checking.ContractMarkers,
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
	only := callerDataMutationOnlyNew{ruleContext: ruleContext, helpers: helpers, change: change, cycle: cycle}
	helpers.onlyHandedNew[change] = only.givesItBack(change, map[callerDataMutationChange]bool{}) &&
		only.isEveryCallNew() && !helpers.doesMore(ruleContext, markers, change.helper)
	return helpers.onlyHandedNew[change]
}

// callerDataMutationIsToTheValueItself says whether a change is to the very value a helper is handed, and not to an
// element or a property's object inside it.
func callerDataMutationIsToTheValueItself(change callerDataMutationChange) bool {
	return change == callerDataMutationChange{helper: change.helper, position: change.position}
}

// givesItBack says whether a function of the cycle gives back the value it was handed and changed, wherever it gives
// back anything.
//
// Mutates: asked the recursion keeps each change it has asked about, so a helper that gives back its own answer ends
func (only callerDataMutationOnlyNew) givesItBack(
	change callerDataMutationChange,
	asked map[callerDataMutationChange]bool,
) bool {
	if asked[change] {
		return true
	}
	asked[change] = true
	body := change.helper.Body()
	if body.Kind != ast.KindBlock {
		return only.isTheChanged(body, change, asked)
	}
	isGiven := false
	isAnother := ast.ForEachReturnStatement(body, func(statement *ast.Node) bool {
		given := statement.Expression()
		isGiven = isGiven || given != nil
		return given != nil && !only.isTheChanged(given, change, asked)
	})
	return isGiven && !isAnother
}

// isTheChanged says whether an expression is the value a function was handed and changed: by whatever name, or as what
// another of the cycle gives back of it, `return sortRange(items, low, high)`.
//
// Mutates: asked as givesItBack does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isTheChanged(
	expression *ast.Node,
	change callerDataMutationChange,
	asked map[callerDataMutationChange]bool,
) bool {
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	if holder := only.givenBackBy(value); holder != nil {
		return only.isTheChanged(holder, change, asked)
	}
	if value.Kind == ast.KindConditionalExpression {
		conditional := value.AsConditionalExpression()
		return only.isTheChanged(conditional.WhenTrue, change, asked) &&
			only.isTheChanged(conditional.WhenFalse, change, asked)
	}
	if callee := only.helpers.graph.callee[value]; callee != nil && slices.Contains(only.cycle, callee) {
		place := slices.IndexFunc(value.Arguments(), func(argument *ast.Node) bool {
			return only.isTheChanged(argument, change, asked)
		})
		return place >= 0 && place < len(callee.Parameters()) &&
			only.givesItBack(callerDataMutationChange{helper: callee, position: place}, asked)
	}
	reached := correctnessNoCallerDataMutationOrigin(
		only.ruleContext,
		value,
		0,
		"",
		callerDataMutationNewWalk(only.helpers.program, true),
	)
	if reached == nil {
		return false
	}
	given, isRead := only.helpers.changeOf(only.ruleContext, reached)
	return isRead && given == change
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

// isEveryCallNew says whether every call from outside hands over something new, of which there has to be one, in a file
// that keeps the helper to itself.
func (only callerDataMutationOnlyNew) isEveryCallNew() bool {
	graph := only.helpers.graph
	isCalled := false
	seen := map[callerDataMutationChange]bool{only.change: true}
	pending := []callerDataMutationChange{only.change}
	for len(pending) > 0 {
		current := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if !only.isKeptInFile(current.helper) {
			return false
		}
		for _, call := range graph.callers[current.helper] {
			isInside := slices.Contains(only.cycle, graph.caller[call])
			isCalled = isCalled || !isInside
			for _, handed := range callerDataMutationHandedOver(call, current) {
				reached := handed.origin(only.ruleContext, callerDataMutationNewWalk(only.helpers.program, true))
				if reached == nil {
					if handed.depth != 0 || !only.isNew(handed.expression, call, map[*ast.Symbol]bool{}) {
						return false
					}
					continue
				}
				outer, isRead := only.helpers.changeOf(only.ruleContext, reached)
				if !isRead || !slices.Contains(only.cycle, outer.helper) ||
					!callerDataMutationIsToTheValueItself(outer) {
					return false
				}
				if !seen[outer] {
					seen[outer] = true
					pending = append(pending, outer)
				}
			}
		}
	}
	return isCalled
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
// Mutates: seen the recursion keeps each name it has asked about, so one that takes its own value back ends
func (only callerDataMutationOnlyNew) isNew(expression *ast.Node, call *ast.Node, seen map[*ast.Symbol]bool) bool {
	value := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	switch value.Kind {
	case ast.KindArrayLiteralExpression, ast.KindObjectLiteralExpression:
		return true
	case ast.KindNewExpression:
		return only.isCollection(value.Expression())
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

// isCollection says whether a `new` is of one of callerDataMutationCollections, the language's own by who declares it,
// `new Map(notices)`.
func (only callerDataMutationOnlyNew) isCollection(class *ast.Node) bool {
	name := ast.SkipParentheses(class)
	return name.Kind == ast.KindIdentifier && callerDataMutationCollections[name.Text()] &&
		rule.IsDeclaredByTheLanguage(only.helpers.program, only.ruleContext.TypeChecker.GetSymbolAtLocation(name))
}

// isResultNew says whether what a call gives back is new: the helper's own answer where what it's handed is, a list or
// an object the library makes, or one it changes and gives back.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isResultNew(result *ast.Node, call *ast.Node, seen map[*ast.Symbol]bool) bool {
	if only.helpers.graph.callee[result] == only.change.helper {
		handed := callerDataMutationHandedOver(result, only.change)
		return len(handed) == 1 && handed[0].depth == 0 && only.isNew(handed[0].expression, result, seen)
	}
	if holder := only.givenBackBy(result); holder != nil {
		return only.isNew(holder, call, seen)
	}
	callee := ast.SkipParentheses(result.Expression())
	switch callee.Kind {
	case ast.KindPropertyAccessExpression:
		return correctnessNoCallerDataMutationIsWriter(only.ruleContext, callee.Name(), callerDataMutationMakers)
	case ast.KindIdentifier:
		return callee.Text() == "structuredClone" &&
			rule.IsDeclaredOnlyInDeclarationFiles(only.ruleContext.TypeChecker.GetSymbolAtLocation(callee))
	}
	return false
}

// isNameNew says whether a name holds something new that only call reads: every value it's ever given is new, call runs
// once for each time it's made, and no other mention could show the change. One that takes the answer back, `deck =
// shuffle(deck)`, may be read afterwards, since what it holds then is the answer.
//
// Mutates: seen as isNew does, whose recursion this is part of
func (only callerDataMutationOnlyNew) isNameNew(name *ast.Node, call *ast.Node, seen map[*ast.Symbol]bool) bool {
	symbol := reference.ReadSymbol(only.ruleContext.TypeChecker, name)
	if seen[symbol] {
		return true
	}
	declarations := rule.DeclarationsIn(only.ruleContext.SourceFile, symbol)
	if len(declarations) != 1 {
		return false
	}
	seen[symbol] = true
	variable := declarations[0]
	// What `...rest` takes is a new list, or a new object.
	isMade := variable.Kind == ast.KindBindingElement && variable.AsBindingElement().DotDotDotToken != nil
	if isMade {
		variable, _, _ = callerDataMutationPatternHolder(variable, 0, "")
	}
	if variable.Kind != ast.KindVariableDeclaration ||
		ast.GetCombinedModifierFlags(variable)&ast.ModifierFlagsExport != 0 ||
		!callerDataMutationRunsOncePerMaking(variable, call) {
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
	return isMade && !slices.ContainsFunc(
		callerDataMutationMentionsOf(only.ruleContext, symbol),
		func(mention *ast.Node) bool { return mention != name && !only.isHarmless(mention, call, symbol) },
	)
}

// isHarmless says whether a mention of a name, other than the one call hands over, can't show anybody the change: it
// writes the name, it reads a number off it on the way into call, `sortRange(copy, 0, copy.length - 1)`, or call's
// answer is what the name holds by then.
func (only callerDataMutationOnlyNew) isHarmless(mention *ast.Node, call *ast.Node, symbol *ast.Symbol) bool {
	if type_checking.AssignedValue(mention) != nil {
		return true
	}
	if ast.IsNodeDescendantOf(mention, call) {
		return mention.Parent.Kind == ast.KindPropertyAccessExpression && type_checking.IsTypeFlagSet(
			only.ruleContext.TypeChecker.GetTypeAtLocation(mention.Parent),
			checker.TypeFlagsPrimitive,
		)
	}
	if !only.isTakenBack(call, symbol) {
		return false
	}
	if mention.Pos() >= call.End() {
		// A function that is declared can be called above the line it stands on.
		return ast.FindAncestor(mention, func(around *ast.Node) bool {
			return around.Kind == ast.KindFunctionDeclaration && !ast.IsNodeDescendantOf(call, around)
		}) == nil
	}
	earlier := callerDataMutationOutermost(mention).Parent
	return only.helpers.graph.callee[earlier] == only.change.helper && only.isTakenBack(earlier, symbol)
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

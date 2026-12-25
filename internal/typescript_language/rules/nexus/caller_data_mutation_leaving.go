package nexus

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// callerDataMutationLeaving follows the value a function takes by one parameter through everything the function does
// with it, and asks one question: does the value leave the function by any road but being given back? One that leaves
// may be looked at by somebody who never called the function, and the change shows there. What stays may be changed
// freely where its caller has just made it (callerDataMutationOnlyNew).
//
// The value stays where it's read, looped over, spread or changed, where a part of it is taken, and where it's handed
// to something that can be read and keeps nothing: a function of the file, followed in turn, or one of the language's
// own named in the tables below. It leaves by everything else: a function that can't be read, `use(items)`, a list, an
// object, a field or a variable of somebody else's, a `throw` or a `yield`, and a function that may run after the call,
// a timer's, a listener's or one that is given back. A way of using it that isn't named here leaves too.
//
// None of that depends on who calls the function, so each function is followed once for the file, however many helpers
// hand it their value (callerDataMutationFollow).
type callerDataMutationLeaving struct {
	ruleContext rule.Context
	helpers     *callerDataMutationHelpers
	// taking is the function, and the place of the parameter that takes the value.
	taking callerDataMutationChange
	// names are the parameters and variables that may hold the value, and asked the expressions that may be it and have
	// been asked about.
	names map[*ast.Symbol]bool
	asked map[*ast.Node]bool
	// handedBy are the calls that hand the function the value, each in the function that was followed to it.
	handedBy []callerDataMutationUse
	// givesBack says the function may give the value back, and leaves that the value leaves it, or leaves a function it
	// hands the value to.
	givesBack bool
	leaves    bool
}

// callerDataMutationUse is an expression that may be the value a function takes.
type callerDataMutationUse struct {
	leaving *callerDataMutationLeaving
	value   *ast.Node
}

// callerDataMutationCollectionInterfaces are the default library's collections, by the interfaces that declare what
// they do.
var callerDataMutationCollectionInterfaces = map[string]bool{
	"Array": true, "ReadonlyArray": true, "Map": true, "ReadonlyMap": true, "Set": true, "ReadonlySet": true,
	"WeakMap": true, "WeakSet": true,
}

// callerDataMutationViews are the methods of a collection that give something which reads the collection as it's gone
// through, so whoever has that sees what is changed.
var callerDataMutationViews = map[string]bool{"values": true, "keys": true, "entries": true}

// callerDataMutationReaders are the default library's functions that only read what they're handed first, by what
// declares them. What they give back may hold its elements, and never the value itself.
var callerDataMutationReaders = map[string]map[string]bool{
	"ObjectConstructor": {"keys": true, "values": true, "entries": true, "fromEntries": true, "hasOwn": true,
		"isFrozen": true, "isSealed": true, "getOwnPropertyNames": true},
	"ArrayConstructor": {"from": true, "isArray": true},
	"JSON":             {"stringify": true},
	"Reflect":          {"has": true, "ownKeys": true},
	"Array":            {"includes": true, "indexOf": true, "lastIndexOf": true},
	"ReadonlyArray":    {"includes": true, "indexOf": true, "lastIndexOf": true},
	"Map":              {"has": true, "get": true, "delete": true},
	"ReadonlyMap":      {"has": true, "get": true},
	"Set":              {"has": true, "delete": true},
	"ReadonlySet":      {"has": true},
	"WeakMap":          {"has": true, "get": true, "delete": true},
	"WeakSet":          {"has": true, "delete": true},
}

// callerDataMutationHandingBack are the default library's functions that give back the very value they're handed first,
// beside those that change it (callerDataMutationHandedWriters).
var callerDataMutationHandingBack = map[string]map[string]bool{
	"ObjectConstructor": {"freeze": true, "seal": true, "preventExtensions": true},
}

// callerDataMutationRunningSecond are the default library's functions that run the callback they're handed second
// before they give an answer, and keep nothing of it. A collection's own methods run the one they're handed first
// (callerDataMutationElementCallbacks).
var callerDataMutationRunningSecond = map[string]map[string]bool{
	"ArrayConstructor": {"from": true},
	"String":           {"replace": true, "replaceAll": true},
}

// callerDataMutationFollow says whether the value a function takes by a parameter leaves it.
//
// The functions it hands the value to are followed as well, and whatever is found of one is kept. An answer is read
// only once no use is left to ask about. By then every function the value can come to has been followed to its end, so
// what's kept rests on nothing that is still open. In a ring each member is followed once, whichever is asked about
// first.
//
// Mutates: helpers what's followed is kept there for the file, and the uses still to ask about
func callerDataMutationFollow(
	ruleContext rule.Context,
	helpers *callerDataMutationHelpers,
	taking callerDataMutationChange,
) (leaves bool) {
	followed := callerDataMutationLeavingOf(ruleContext, helpers, taking)
	for len(helpers.uses) > 0 {
		use := helpers.uses[len(helpers.uses)-1]
		helpers.uses = helpers.uses[:len(helpers.uses)-1]
		if use.leaving.leaves || use.leaving.asked[use.value] {
			continue
		}
		use.leaving.asked[use.value] = true
		if use.value.Kind == ast.KindIdentifier && !use.leaving.isReadInTheCall(use.value) ||
			!use.leaving.staysAt(use.value) {
			use.leaving.leave()
		}
	}
	return followed.leaves
}

// callerDataMutationLeavingOf is what is known of the value a function takes by a parameter. On the first ask its uses
// are put with those still to ask about, which callerDataMutationFollow goes through.
//
// Mutates: helpers as callerDataMutationFollow does
func callerDataMutationLeavingOf(
	ruleContext rule.Context,
	helpers *callerDataMutationHelpers,
	taking callerDataMutationChange,
) *callerDataMutationLeaving {
	if known := helpers.leavings[taking]; known != nil {
		return known
	}
	leaving := &callerDataMutationLeaving{
		ruleContext: ruleContext,
		helpers:     helpers,
		taking:      taking,
		names:       map[*ast.Symbol]bool{},
		asked:       map[*ast.Node]bool{},
	}
	helpers.leavings[taking] = leaving
	name := callerDataMutationParameterOf(taking).Name()
	if name.Kind != ast.KindIdentifier || callerDataMutationReadsArguments(taking.helper) {
		leaving.leaves = true
		return leaving
	}
	leaving.name(name)
	return leaving
}

// leave notes that the value leaves the function, and so each function that hands it the value.
func (leaving *callerDataMutationLeaving) leave() {
	if leaving.leaves {
		return
	}
	leaving.leaves = true
	for _, handing := range leaving.handedBy {
		handing.leaving.leave()
	}
}

// follow asks about an expression that may be the value.
func (leaving *callerDataMutationLeaving) follow(value *ast.Node) {
	leaving.helpers.uses = append(leaving.helpers.uses, callerDataMutationUse{leaving, value})
}

// name asks about every mention of a name that may hold the value.
func (leaving *callerDataMutationLeaving) name(name *ast.Node) {
	symbol := reference.ReadSymbol(leaving.ruleContext.TypeChecker, name)
	if symbol == nil || leaving.names[symbol] {
		return
	}
	leaving.names[symbol] = true
	leaving.helpers.holders[symbol] = append(
		leaving.helpers.holders[symbol],
		callerDataMutationParameterOf(leaving.taking),
	)
	for _, mention := range callerDataMutationMentionsOf(leaving.ruleContext, symbol) {
		leaving.follow(mention)
	}
}

// isTakenByCallback notes that a callback written in the function takes the value by a parameter, nil where none takes
// it, and says whether the callback can only reach it by that. A pattern takes parts of the value and never the value.
func (leaving *callerDataMutationLeaving) isTakenByCallback(callback *ast.Node, parameter *ast.Node) bool {
	if callerDataMutationReadsArguments(callback) {
		return false
	}
	if parameter != nil && parameter.Name().Kind == ast.KindIdentifier {
		leaving.name(parameter.Name())
	}
	return true
}

// staysAt says whether the value stays inside where one expression that may be it stands, and asks about whatever else
// is the value for it.
func (leaving *callerDataMutationLeaving) staysAt(value *ast.Node) bool {
	whole := callerDataMutationOutermost(value)
	switch around := whole.Parent; around.Kind {
	case ast.KindPropertyAccessExpression, ast.KindElementAccessExpression:
		return around.Expression() == whole && leaving.isPartOrOwnMethod(around)
	case ast.KindCallExpression:
		return leaving.isHandedInside(around, whole)
	case ast.KindNewExpression:
		// A new Map or Set has the elements of what it's made from. A new Array has the very values it's handed.
		class := ast.SkipParentheses(around.Expression())
		return slices.Index(around.Arguments(), whole) == 0 &&
			callerDataMutationIsCollection(leaving.ruleContext, leaving.helpers.program, class) &&
			class.Text() != "Array"
	case ast.KindReturnStatement, ast.KindArrowFunction:
		return leaving.isGivenBack(around)
	case ast.KindVariableDeclaration:
		return around.Parent.Flags&ast.NodeFlagsUsing == 0 && leaving.isPutIn(around.Name())
	case ast.KindBinaryExpression:
		return leaving.staysInBinary(around.AsBinaryExpression(), whole)
	case ast.KindConditionalExpression:
		if around.AsConditionalExpression().Condition != whole {
			leaving.follow(around)
		}
		return true
	case ast.KindAwaitExpression:
		leaving.follow(around)
		return true
	case ast.KindTemplateSpan:
		// A tag is a function, and it's handed the value itself.
		return around.Parent.Parent.Kind != ast.KindTaggedTemplateExpression
	case ast.KindExpressionStatement, ast.KindSpreadElement, ast.KindSpreadAssignment, ast.KindForOfStatement,
		ast.KindForInStatement, ast.KindForStatement, ast.KindIfStatement, ast.KindWhileStatement, ast.KindDoStatement,
		ast.KindSwitchStatement, ast.KindCaseClause, ast.KindPrefixUnaryExpression, ast.KindTypeOfExpression,
		ast.KindVoidExpression:
		return true
	}
	return false
}

// staysInBinary is staysAt's answer for the value on one side of an operator: assigned to something, chosen by `??` and
// its kin, whose own answer is the value then, or only compared.
func (leaving *callerDataMutationLeaving) staysInBinary(binary *ast.BinaryExpression, whole *ast.Node) bool {
	isRight := binary.Right == whole
	switch binary.OperatorToken.Kind {
	case ast.KindCommaToken, ast.KindAmpersandAmpersandToken:
		// An object is never what `&&` stops at.
		if isRight {
			leaving.follow(binary.AsNode())
		}
	case ast.KindBarBarToken, ast.KindQuestionQuestionToken:
		leaving.follow(binary.AsNode())
	case ast.KindEqualsToken, ast.KindBarBarEqualsToken, ast.KindQuestionQuestionEqualsToken,
		ast.KindAmpersandAmpersandEqualsToken:
		leaving.follow(binary.AsNode())
		return !isRight || leaving.isPutIn(ast.SkipOuterExpressions(binary.Left, ast.OEKParentheses|ast.OEKAssertions))
	}
	return true
}

// isPutIn says whether what the value is assigned to is the function's own: a variable declared in the function the
// value was handed to, whose mentions are asked about in turn, or a pattern, which takes parts of it.
func (leaving *callerDataMutationLeaving) isPutIn(target *ast.Node) bool {
	switch target.Kind {
	case ast.KindObjectBindingPattern, ast.KindArrayBindingPattern, ast.KindObjectLiteralExpression,
		ast.KindArrayLiteralExpression:
		return true
	case ast.KindIdentifier:
		symbol := reference.ReadSymbol(leaving.ruleContext.TypeChecker, target)
		declarations := rule.DeclarationsIn(leaving.ruleContext.SourceFile, symbol)
		// A variable of a function further out outlives the call.
		if len(declarations) != 1 || !ast.IsNodeDescendantOf(declarations[0], leaving.taking.helper) {
			return false
		}
		leaving.name(target)
		return true
	}
	return false
}

// isPartOrOwnMethod says whether an access on the value takes a part of it, `items[0]` or `items.length`, or calls one
// of the language's own methods on it, `items.push(item)`. A method of the project's is handed the value as its `this`
// and isn't read.
func (leaving *callerDataMutationLeaving) isPartOrOwnMethod(access *ast.Node) bool {
	whole := callerDataMutationOutermost(access)
	around := whole.Parent
	if around.Kind == ast.KindTaggedTemplateExpression {
		return around.AsTaggedTemplateExpression().Tag != whole
	}
	if around.Kind != ast.KindCallExpression || around.Expression() != whole {
		return true
	}
	if access.Kind != ast.KindPropertyAccessExpression || !leaving.isCollectionMethod(access.Name()) ||
		!leaving.isCallbackInside(around, access.Name().Text()) {
		return false
	}
	if method := access.Name().Text(); callerDataMutationGivingBack[method] || callerDataMutationViews[method] {
		leaving.follow(around)
	}
	return true
}

// isCollectionMethod says whether a name is a method one of the language's collections declares.
func (leaving *callerDataMutationLeaving) isCollectionMethod(name *ast.Node) bool {
	symbol := leaving.ruleContext.TypeChecker.GetSymbolAtLocation(name)
	return rule.IsLanguageLibraryComputation(leaving.helpers.program, symbol) &&
		!slices.ContainsFunc(symbol.Declarations(), func(declaration *ast.Node) bool {
			owner := declaration.Parent
			return owner == nil || owner.Kind != ast.KindInterfaceDeclaration ||
				!callerDataMutationCollectionInterfaces[owner.Name().Text()]
		})
}

// isCallbackInside says whether the callback a method of the value's runs leaves the value inside. Every such method
// but a sort hands the whole collection to its callback after the element and its place, `(name, place, all) => ...`,
// so one written there is asked about by the name it has for it, and any other has to be seen to take none. A function
// of the file is read, and any other is trusted to be what its type says, `items.filter(isLive)`. TypeScript refuses
// one that needs a third parameter where its type shows fewer. What that lets go is one that has an optional third
// behind an annotation that doesn't show it, and one that reads its `arguments`.
func (leaving *callerDataMutationLeaving) isCallbackInside(call *ast.Node, method string) bool {
	places := callerDataMutationElementCallbacks[method]
	if len(places) != 1 || len(call.Arguments()) == 0 {
		return true
	}
	place := places[0] + 2
	callback := ast.SkipOuterExpressions(call.Arguments()[0], ast.OEKParentheses|ast.OEKAssertions)
	if callback.Kind == ast.KindArrowFunction || callback.Kind == ast.KindFunctionExpression {
		taking := callerDataMutationParameterTaking(callback, place)
		return (taking == nil || !callerDataMutationIsRest(taking) &&
			ast.GetFunctionFlags(callback) == ast.FunctionFlagsNormal) && leaving.isTakenByCallback(callback, taking)
	}
	if function := leaving.helpers.graph.functionNamed(leaving.ruleContext, callback); function != nil {
		return callerDataMutationRunsAsWritten(function) && !callerDataMutationReadsArguments(function) &&
			callerDataMutationParameterTaking(function, place) == nil
	}
	return callerDataMutationTakesAtMost(leaving.ruleContext.TypeChecker, callback, place)
}

// callerDataMutationTakesAtMost says whether every way to call an expression, by its type, takes no more than count
// arguments. An `any` and a `Function` show no way at all, so they may take more.
func callerDataMutationTakesAtMost(typeChecker *checker.Checker, called *ast.Node, count int) bool {
	for part := range type_checking.UnionTypePartsSequence(typeChecker.GetTypeAtLocation(called)) {
		signatures := type_checking.GetCallSignatures(typeChecker, part)
		if len(signatures) == 0 || slices.ContainsFunc(signatures, func(signature *checker.Signature) bool {
			return signature.HasRestParameter() || len(signature.Parameters()) > count
		}) {
			return false
		}
	}
	return true
}

// isLanguages says whether an expression is the bare name of a function of the language's own, `String`.
func (leaving *callerDataMutationLeaving) isLanguages(expression *ast.Node) bool {
	return expression.Kind == ast.KindIdentifier && rule.IsLanguageLibraryComputation(
		leaving.helpers.program,
		leaving.ruleContext.TypeChecker.GetSymbolAtLocation(expression),
	)
}

// isHandedInside says whether a call that's handed the value keeps nothing of it.
func (leaving *callerDataMutationLeaving) isHandedInside(call *ast.Node, whole *ast.Node) bool {
	place := slices.Index(call.Arguments(), whole)
	if place < 0 {
		return false
	}
	if function := leaving.helpers.graph.callee[call]; function != nil {
		return leaving.isHandedToFunction(function, call, place)
	}
	if write, isWritten := callerDataMutationWriteAt(call); isWritten && write.isHanded &&
		write.isMade(leaving.ruleContext) {
		if write.holder != whole {
			// `Object.assign(other, items)` copies what is in items. Anything else put in another object stays there.
			return write.method.Text() == "assign"
		}
		leaving.follow(call)
		return true
	}
	if reducer := callerDataMutationReducerOf(leaving.ruleContext, leaving.helpers.graph, call); reducer != nil &&
		callerDataMutationStartOf(leaving.ruleContext, leaving.helpers.program, call) == whole {
		// A `reduce` hands its start to its reducer, and gives it back where the list is empty.
		leaving.follow(call)
		return ast.GetFunctionFlags(reducer) == ast.FunctionFlagsNormal && leaving.isHandedToFunction(reducer, call, 0)
	}
	callee := ast.SkipParentheses(call.Expression())
	switch callee.Kind {
	case ast.KindIdentifier:
		return callerDataMutationIsStructuredClone(leaving.ruleContext, callee) ||
			leaving.isLanguages(callee) && callerDataMutationIsPrimitive(leaving.ruleContext.TypeChecker, call)
	case ast.KindPropertyAccessExpression:
		method := callee.Name()
		if method.Text() == "concat" {
			// A list that's joined to another gives it its elements, and any other object is put in whole.
			typeChecker := leaving.ruleContext.TypeChecker
			return leaving.isCollectionMethod(method) &&
				checker.CheckerIsArrayOrTupleType(typeChecker, typeChecker.GetTypeAtLocation(whole))
		}
		if place != 0 {
			return false
		}
		if correctnessNoCallerDataMutationIsWriter(leaving.ruleContext, method, callerDataMutationHandingBack) {
			leaving.follow(call)
			return true
		}
		// `JSON.stringify` hands the value to a function that is to replace parts of it.
		return correctnessNoCallerDataMutationIsWriter(leaving.ruleContext, method, callerDataMutationReaders) &&
			(method.Text() != "stringify" || callerDataMutationHandsNoSecond(call))
	}
	return false
}

// isHandedToFunction says whether a function of the file that is handed the value at a place of a call can be followed,
// and follows it. One that is asynchronous goes on after the call, unless the call is awaited, and a generator's body
// runs whenever its next value is asked for.
func (leaving *callerDataMutationLeaving) isHandedToFunction(function *ast.Node, call *ast.Node, place int) bool {
	flags := ast.GetFunctionFlags(function)
	if !callerDataMutationRunsAsWritten(function) || flags&ast.FunctionFlagsGenerator != 0 ||
		flags&ast.FunctionFlagsAsync != 0 &&
			callerDataMutationOutermost(call).Parent.Kind != ast.KindAwaitExpression ||
		slices.ContainsFunc(call.Arguments()[:place], ast.IsSpreadElement) {
		return false
	}
	parameter := callerDataMutationParameterTaking(function, place)
	if parameter != nil && callerDataMutationIsRest(parameter) {
		return false
	}
	if parameter == nil || parameter.Name().Kind != ast.KindIdentifier {
		// Nothing takes the value, or a pattern does, which takes parts of it.
		return !callerDataMutationReadsArguments(function)
	}
	handed := callerDataMutationLeavingOf(leaving.ruleContext, leaving.helpers, callerDataMutationChange{
		helper:   function,
		position: slices.Index(function.Parameters(), parameter),
	})
	handed.handedBy = append(handed.handedBy, callerDataMutationUse{leaving, call})
	if handed.givesBack {
		leaving.follow(call)
	}
	return !handed.leaves
}

// isGivenBack says whether a `return`, or an arrow's body, gives the value to a call that handed it over, which is the
// value too then. `names.forEach((name) => seen.add(name))` throws away what its callback gives, and what any other
// function gives back goes where nothing here follows it.
func (leaving *callerDataMutationLeaving) isGivenBack(giving *ast.Node) bool {
	function := giving
	if giving.Kind != ast.KindArrowFunction {
		function = ast.GetContainingFunction(giving)
	}
	if function == leaving.taking.helper {
		if !leaving.givesBack {
			leaving.givesBack = true
			for _, handing := range leaving.handedBy {
				handing.leaving.follow(handing.value)
			}
		}
		return true
	}
	return leaving.runningAtOnce(function) == "forEach"
}

// runningAtOnce is the name of the language's method that runs a function written in its call before it gives an
// answer, `forEach` in `names.forEach((name) => ...)`, and empty for any other function.
func (leaving *callerDataMutationLeaving) runningAtOnce(function *ast.Node) string {
	if function.Kind != ast.KindArrowFunction && function.Kind != ast.KindFunctionExpression {
		return ""
	}
	argument := callerDataMutationOutermost(function)
	call := argument.Parent
	if call.Kind != ast.KindCallExpression {
		return ""
	}
	callee := ast.SkipParentheses(call.Expression())
	if callee.Kind != ast.KindPropertyAccessExpression {
		return ""
	}
	method := callee.Name()
	isRun := false
	switch slices.Index(call.Arguments(), argument) {
	case 0:
		isRun = len(callerDataMutationElementCallbacks[method.Text()]) != 0 && leaving.isCollectionMethod(method)
	case 1:
		isRun = correctnessNoCallerDataMutationIsWriter(leaving.ruleContext, method, callerDataMutationRunningSecond)
	}
	if !isRun {
		return ""
	}
	return method.Text()
}

// isReadInTheCall says whether a mention of a name runs only while the call that name was given its value in does.
func (leaving *callerDataMutationLeaving) isReadInTheCall(mention *ast.Node) bool {
	symbol := reference.ReadSymbol(leaving.ruleContext.TypeChecker, mention)
	declarations := rule.DeclarationsIn(leaving.ruleContext.SourceFile, symbol)
	return len(declarations) == 1 && leaving.runsWith(mention, declarations[0], map[*ast.Node]bool{})
}

// runsWith says whether a node runs only while the function a declaration stands in does. Between the two may stand a
// callback that is run at once, and a function that is only ever called from where the same is so. Any other function,
// and a class, may run later.
//
// Mutates: seen the recursion keeps each function it has asked about, so one that calls itself ends
func (leaving *callerDataMutationLeaving) runsWith(
	node *ast.Node,
	declaration *ast.Node,
	seen map[*ast.Node]bool,
) bool {
	for around := node.Parent; around != nil; around = around.Parent {
		if ast.IsNodeDescendantOf(declaration, around) {
			return true
		}
		if ast.IsClassLike(around) {
			return false
		}
		if !ast.IsFunctionLike(around) {
			continue
		}
		if ast.GetFunctionFlags(around) != ast.FunctionFlagsNormal {
			return false
		}
		if leaving.runningAtOnce(around) != "" {
			continue
		}
		graph := leaving.helpers.graph
		if around.Kind == ast.KindMethodDeclaration || !graph.holds(around) || graph.escapes[around] {
			return false
		}
		if seen[around] {
			return true
		}
		seen[around] = true
		return !slices.ContainsFunc(graph.callers[around], func(call *ast.Node) bool {
			return !leaving.runsWith(call, declaration, seen)
		})
	}
	return false
}

// callerDataMutationHandsNoSecond says whether a call hands over one argument alone, or nothing in the second's place,
// `JSON.stringify(items, null, 4)`.
func callerDataMutationHandsNoSecond(call *ast.Node) bool {
	return len(call.Arguments()) == 1 ||
		len(call.Arguments()) > 1 && callerDataMutationHoldsNothing(call.Arguments()[1])
}

// callerDataMutationRunsAsWritten says whether a call of a function runs the body that is written: no decorator may put
// another function in its place, and no subclass a method of its own.
func callerDataMutationRunsAsWritten(function *ast.Node) bool {
	return !ast.HasDecorators(function) &&
		(function.Kind != ast.KindMethodDeclaration || !callerDataMutationIsCallableFromElsewhere(function))
}

// callerDataMutationReadsArguments says whether a function may reach what it's handed through `arguments`. An arrow has
// none of its own.
func callerDataMutationReadsArguments(function *ast.Node) bool {
	if function.Kind == ast.KindArrowFunction {
		return false
	}
	var visit ast.Visitor
	visit = func(node *ast.Node) bool {
		return node.Kind == ast.KindIdentifier && node.Text() == "arguments" || node.ForEachChild(visit)
	}
	return function.ForEachChild(visit)
}

// callerDataMutationParameterTaking is the parameter that takes what a call hands over at a place, nil where none does.
// A `this` that is declared as a parameter takes nothing from a call.
func callerDataMutationParameterTaking(function *ast.Node, place int) *ast.Node {
	parameters := function.Parameters()
	if len(parameters) > 0 && parameters[0].Name().Kind == ast.KindIdentifier &&
		parameters[0].Name().Text() == "this" {
		parameters = parameters[1:]
	}
	if place < len(parameters) {
		return parameters[place]
	}
	if len(parameters) > 0 && callerDataMutationIsRest(parameters[len(parameters)-1]) {
		return parameters[len(parameters)-1]
	}
	return nil
}

// callerDataMutationIsRest says whether a parameter takes everything from its place on, `...items`.
func callerDataMutationIsRest(parameter *ast.Node) bool {
	return parameter.AsParameterDeclaration().DotDotDotToken != nil
}

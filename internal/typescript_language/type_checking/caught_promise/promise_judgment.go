package caught_promise

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/unread_value"
)

// waiting is what code outside the `try` may wait for.
type waiting string

const (
	// waitsForNothing is the code before the `try`. A promise it waited for would fail outside the `try`.
	waitsForNothing waiting = "Nothing"

	// waitsForTheCaught is a `catch`, a `finally` and what comes after them, which may wait for a promise that is
	// caught itself.
	waitsForTheCaught waiting = "TheCaught"
)

// standing is where in the function asked about a promise is given.
type standing string

const (
	// atItsEnd is the promise the function gives back, or ends by waiting for, there or in a function it only calls.
	atItsEnd standing = "AtItsEnd"

	// inside is any other: one a `catch` waits for, say.
	inside standing = "Inside"

	// insideAndRead is one inside whose value the function goes on with: `const old = await load().catch(() => null)`.
	insideAndRead standing = "InsideAndRead"
)

// standingInside is where the promise expression gives stands, one that isn't at the function's end: inside where it's
// a statement of its own or a `void` drops it, with an `await` or without, and insideAndRead anywhere else.
func standingInside(expression *ast.Node) standing {
	around := ast.WalkUpParenthesizedExpressions(expression.Parent)
	switch around.Kind {
	case ast.KindAwaitExpression:
		return standingInside(around)
	case ast.KindExpressionStatement, ast.KindVoidExpression:
		return inside
	}
	return insideAndRead
}

// promiseJudgment is one asking of FateOf. Wherever it finds that something may get out, the whole answer is GetsOut,
// so nothing it has said yes to on the way is ever taken back.
type promiseJudgment struct {
	ruleContext rule.Context

	// isUnheard is whether the `.catch` at the function's end was found to be empty.
	isUnheard bool

	// beforeCatch is the promise that `.catch` stands on, whether or not a comment in it says why, and nil where the
	// function doesn't end in one.
	beforeCatch *ast.Node

	// entered is each function being judged or judged already. One that is asked about again from its own body, as a
	// job that starts itself over in its `catch`, lets out only what the rest of it does.
	entered map[*ast.Node]bool
}

func newPromiseJudgment(ruleContext rule.Context) *promiseJudgment {
	return &promiseJudgment{ruleContext: ruleContext, entered: map[*ast.Node]bool{}}
}

// fateOf is what is seen to become of every failure of given (FateOf).
func (judgment *promiseJudgment) fateOf(given *ast.Node) Fate {
	switch {
	case !judgment.isFunctionCaught(judgment.functionOf(given), atItsEnd):
		return GetsOut
	case judgment.isUnheard:
		return Unheard
	}
	return Caught
}

// functionOf is the function value stands for: written in place, a constant or a function declared in this file, or
// the one inside React's `useCallback`. It is nil for any other.
func (judgment *promiseJudgment) functionOf(value *ast.Node) *ast.Node {
	if ast.IsMethodDeclaration(value) {
		return value
	}
	expression := ast.SkipOuterExpressions(value, ast.OEKParentheses|ast.OEKAssertions)
	if !ast.IsIdentifier(expression) {
		return judgment.functionWrittenIn(expression)
	}
	if initializer, _ := reference.ConstantInitializer(judgment.ruleContext, expression); initializer != nil {
		return judgment.functionWrittenIn(ast.SkipOuterExpressions(initializer, ast.OEKParentheses|ast.OEKAssertions))
	}
	typeChecker, file := judgment.ruleContext.TypeChecker, judgment.ruleContext.SourceFile.AsNode()
	symbol := reference.ReadSymbol(typeChecker, expression)
	if type_checking.SymbolWrittenUnder(typeChecker, file, symbol) {
		// After `function save() {}` and `save = other`, which JavaScript lets pass, the body read isn't the one that
		// runs.
		return nil
	}
	for _, declaration := range rule.DeclarationsIn(judgment.ruleContext.SourceFile, symbol) {
		if ast.IsFunctionDeclaration(declaration) && declaration.Body() != nil {
			return declaration
		}
	}
	return nil
}

// functionWrittenIn is expression where it is a function, and the function written in it where it is React's
// `useCallback`, known by its import and not by its name.
func (judgment *promiseJudgment) functionWrittenIn(expression *ast.Node) *ast.Node {
	function := expression
	if ast.IsCallExpression(expression) && len(expression.Arguments()) > 0 &&
		rule.ExportNameIn(judgment.ruleContext.TypeChecker, expression.Expression(), "react") == "useCallback" {
		function = ast.SkipParentheses(expression.Arguments()[0])
	}
	if ast.IsFunctionExpressionOrArrowFunction(function) {
		return function
	}
	return nil
}

// isFunctionCaught is whether function catches every failure of its own. stands is where the promise it gives is.
func (judgment *promiseJudgment) isFunctionCaught(function *ast.Node, stands standing) bool {
	if function == nil || ast.GetFunctionFlags(function)&ast.FunctionFlagsGenerator != 0 {
		return false
	}
	if judgment.entered[function] {
		return true
	}
	judgment.entered[function] = true
	if !areParametersCalm(function) {
		return false
	}
	body := function.Body()
	if body == nil || body.Kind != ast.KindBlock {
		return body != nil && judgment.isCaught(body, stands)
	}
	statements := body.Statements()
	if len(statements) == 1 {
		// A function that only calls another, as `() => { return save(text); }` does.
		if only := statements[0]; ast.IsReturnStatement(only) || ast.IsExpressionStatement(only) {
			return only.Expression() != nil && judgment.isCaught(only.Expression(), stands)
		}
	}
	return judgment.isWorkInOneTry(statements)
}

// areParametersCalm is whether nothing runs as function takes its arguments that could fail: a default that calls
// something runs before any `try`, and in an `async` function it fails the promise.
func areParametersCalm(function *ast.Node) bool {
	return !slices.ContainsFunc(function.Parameters(), func(parameter *ast.Node) bool {
		return findsInOwnCode(parameter, func(node *ast.Node) bool {
			switch node.Kind {
			case ast.KindCallExpression, ast.KindNewExpression, ast.KindTaggedTemplateExpression:
				return true
			}
			return false
		})
	})
}

// isWorkInOneTry is whether statements hold a `try` with a `catch`, with nothing before it that waits or throws. What
// comes after it is held to what a `finally` is: `setSaving(false)` fails there in just the same way.
func (judgment *promiseJudgment) isWorkInOneTry(statements []*ast.Node) bool {
	at := slices.IndexFunc(statements, ast.IsTryStatement)
	if at < 0 || slices.ContainsFunc(statements[:at], func(before *ast.Node) bool {
		return !judgment.isCalm(before, waitsForNothing)
	}) || slices.ContainsFunc(statements[at+1:], func(after *ast.Node) bool {
		return !judgment.isCalm(after, waitsForTheCaught)
	}) {
		return false
	}
	try := statements[at].AsTryStatement()
	return try.CatchClause != nil &&
		!findsInOwnCode(try.TryBlock, judgment.handsOnPromise) &&
		!judgment.makesLoosePromise(try.TryBlock, letGo) &&
		judgment.isCalm(try.CatchClause, waitsForTheCaught) &&
		(try.FinallyBlock == nil || judgment.isCalm(try.FinallyBlock, waitsForTheCaught))
}

// isCalm is whether code outside a `try` lets nothing out: it throws nothing, makes and hands on no promise that isn't
// caught, and waits for no more than waits says.
func (judgment *promiseJudgment) isCalm(code *ast.Node, waits waiting) bool {
	return judgment.isQuiet(code, waits) && !judgment.makesLoosePromise(code, letGo)
}

// isQuiet is isCalm of what code does itself, whatever promises it makes.
func (judgment *promiseJudgment) isQuiet(code *ast.Node, waits waiting) bool {
	return !findsInOwnCode(code, func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindThrowStatement:
			return true
		case ast.KindAwaitExpression:
			return waits == waitsForNothing || !judgment.isCaught(node.Expression(), standingInside(node))
		case ast.KindForOfStatement:
			return node.AsForInOrOfStatement().AwaitModifier != nil
		case ast.KindVariableDeclarationList:
			// `await using file = open()` waits for the closing as the function ends.
			return node.Flags&ast.NodeFlagsAwaitUsing == ast.NodeFlagsAwaitUsing
		case ast.KindCallExpression:
			// A call that never comes back throws, as `fail(error)` does, unless it ends the program.
			return isParse(node) || type_checking.IsTypeFlagSet(
				judgment.ruleContext.TypeChecker.GetTypeAtLocation(node), checker.TypeFlagsNever) &&
				!judgment.endsTheProgram(node)
		case ast.KindNewExpression:
			return ast.IsIdentifier(node.Expression()) && node.Expression().Text() == "URL"
		}
		return judgment.handsOnPromise(node)
	})
}

// isParse is whether call is `JSON.parse(...)`. A tagged template is asked about too, and has no expression to read.
func isParse(call *ast.Node) bool {
	if !ast.IsCallExpression(call) {
		return false
	}
	callee := call.Expression()
	return ast.IsPropertyAccessExpression(callee) && callee.Name().Text() == "parse" &&
		ast.IsIdentifier(callee.Expression()) && callee.Expression().Text() == "JSON"
}

// endsTheProgram is whether call is Node's own `process.exit()` or `process.abort()`, by who declares it. Nothing comes
// after one, so nobody is left to hear of a failure. An `exit` of the project's may throw, as any call may that never
// comes back.
func (judgment *promiseJudgment) endsTheProgram(call *ast.Node) bool {
	callee := call.Expression()
	if !ast.IsPropertyAccessExpression(callee) ||
		callee.Name().Text() != "exit" && callee.Name().Text() != "abort" {
		return false
	}
	method := judgment.ruleContext.TypeChecker.GetSymbolAtLocation(callee.Name())
	if !rule.IsDeclaredOnlyInDeclarationFiles(method) || method.Parent() == nil || method.Parent().Parent() == nil {
		return false
	}
	return method.Parent().Name() == "Process" && method.Parent().Parent().Name() == "NodeJS"
}

// makesLoosePromise is whether code makes a promise that nothing waits for and that isn't caught itself. taken is what
// becomes of the value of code.
func (judgment *promiseJudgment) makesLoosePromise(code *ast.Node, taken taking) bool {
	return loosePromises{judgment: judgment, returned: letGo}.isIn(code, taken)
}

// handsOnPromise is whether node is `return pending` or `void pending`, with no `await`, of a promise that isn't
// caught. No `try` around it catches what goes wrong, since the function has gone on by then. This one may have been
// made anywhere: to give it back is to take on its failure.
func (judgment *promiseJudgment) handsOnPromise(node *ast.Node) bool {
	return (ast.IsReturnStatement(node) && node.Expression() != nil || ast.IsVoidExpression(node)) &&
		judgment.givesLoosePromise(node.Expression())
}

// givesLoosePromise is whether expression may give a promise, and one that isn't seen to be caught.
func (judgment *promiseJudgment) givesLoosePromise(expression *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	return unread_value.MayBePromise(typeChecker, expression, typeChecker.GetTypeAtLocation(expression)) &&
		!judgment.isCaught(expression, standingInside(expression))
}

// isCaught is whether the promise expression gives is seen to be caught: by a `.catch(...)` at its end, with any
// `.finally(...)` after it, or by the function it calls. What the call is handed runs outside it, so that is calm too.
//
// A `.catch(() => {})`, or one that says the same in other words, `() => undefined`, catches the failure and nobody
// hears of it. `no-empty` reports an empty `catch {}` and leaves a function's body alone, so this one would go unsaid.
// With no comment to say why, it is let pass only where stands is atItsEnd, and is remembered. Anywhere else it's one
// failure of several that goes unheard, and isn't what the function comes to.
//
// `() => null` is one too, unless the promise is insideAndRead. In `const old = await load().catch(() => null)` it
// tells the code after it that there is no `old`.
func (judgment *promiseJudgment) isCaught(expression *ast.Node, stands standing) bool {
	call := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	if ast.IsAwaitExpression(call) {
		return judgment.isCaught(call.Expression(), stands)
	}
	if !ast.IsCallExpression(call) || slices.ContainsFunc(call.Arguments(), func(argument *ast.Node) bool {
		return !judgment.isCalm(argument, waitsForNothing)
	}) {
		return false
	}
	callee := call.Expression()
	if !ast.IsPropertyAccessExpression(callee) {
		return judgment.isFunctionCaught(judgment.functionOf(callee), stands)
	}
	promise := callee.Expression()
	if len(call.Arguments()) != 1 || !type_checking.IsThenableType(
		judgment.ruleContext.TypeChecker, promise, judgment.ruleContext.TypeChecker.GetTypeAtLocation(promise)) {
		return false
	}
	switch callee.Name().Text() {
	case "catch":
		handler := call.Arguments()[0]
		if !judgment.isQuiet(promise, waitsForNothing) || judgment.makesLoosePromise(promise, awaited) ||
			!judgment.isSurelyFunction(handler) || !judgment.isHandlerCalm(handler) {
			return false
		}
		function := judgment.functionOf(handler)
		if function == nil || !doesNothing(function.Body(), stands != insideAndRead) {
			return true
		}
		if stands == atItsEnd {
			judgment.beforeCatch = promise
		}
		if judgment.saysWhy(function) {
			return true
		}
		judgment.isUnheard = true
		return stands == atItsEnd
	case "finally":
		return judgment.isCaught(promise, stands) && judgment.isHandlerCalm(call.Arguments()[0])
	}
	return false
}

// isHandlerCalm is whether handler, given to a `.catch` or a `.finally`, lets nothing out itself. One this file doesn't
// hold is taken at its type, as a plain call in a `catch` is: `console.error` gives back nothing, and a function that
// gives back a promise, or never comes back, may fail.
func (judgment *promiseJudgment) isHandlerCalm(handler *ast.Node) bool {
	function := judgment.functionOf(handler)
	if function == nil {
		return judgment.isPlainFunction(handler)
	}
	if ast.IsAsyncFunction(function) {
		return judgment.isFunctionCaught(function, inside)
	}
	body := function.Body()
	if body.Kind != ast.KindBlock && judgment.givesLoosePromise(body) {
		return false
	}
	return areParametersCalm(function) && judgment.isCalm(body, waitsForNothing)
}

// saysWhy is whether a comment tells why function, a handler, does nothing. It may stand anywhere from the handler's
// body to the end of the call, since a short one has no braces to write it in:
// `.catch(() => undefined /* tried again in a second */)`.
func (judgment *promiseJudgment) saysWhy(function *ast.Node) bool {
	end := function.End()
	if ast.IsCallExpression(function.Parent) {
		end = function.Parent.End()
	}
	return slices.ContainsFunc(comments.ForFile(judgment.ruleContext), func(comment comments.Comment) bool {
		return comment.Range.Pos() >= function.Body().Pos() && comment.Range.End() <= end
	})
}

// doesNothing is whether body, a function's, holds nothing but a way to give back nothing, which `null` is too where
// isNullNothing says so.
func doesNothing(body *ast.Node, isNullNothing bool) bool {
	if body.Kind != ast.KindBlock {
		return isNothing(body, isNullNothing)
	}
	switch statements := body.Statements(); len(statements) {
	case 0:
		return true
	case 1:
		return ast.IsReturnStatement(statements[0]) &&
			(statements[0].Expression() == nil || isNothing(statements[0].Expression(), isNullNothing))
	}
	return false
}

// isNothing is whether expression is `undefined` or `void 0`, or `null` where isNullNothing says that counts.
func isNothing(expression *ast.Node, isNullNothing bool) bool {
	written := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	return ast.IsIdentifier(written) && written.Text() == "undefined" ||
		ast.IsVoidExpression(written) && ast.IsNumericLiteral(written.Expression()) ||
		isNullNothing && written.Kind == ast.KindNullKeyword
}

// isSurelyFunction is whether every part of value's type can be called. `save().catch(options.onError)` catches nothing
// where `onError` may be left out, and `any` may be anything.
func (judgment *promiseJudgment) isSurelyFunction(value *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	for part := range type_checking.UnionTypePartsSequence(typeChecker.GetTypeAtLocation(value)) {
		if len(type_checking.GetCallSignatures(typeChecker, part)) == 0 {
			return false
		}
	}
	return true
}

// isPlainFunction is whether value is a function that gives back no promise and does come back, by its type.
func (judgment *promiseJudgment) isPlainFunction(value *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	signatures := type_checking.CollectAllCallSignatures(typeChecker, typeChecker.GetTypeAtLocation(value))
	for _, signature := range signatures {
		given := typeChecker.GetReturnTypeOfSignature(signature)
		if type_checking.IsTypeFlagSet(given, checker.TypeFlagsNever) ||
			unread_value.MayBePromise(typeChecker, value, given) {
			return false
		}
	}
	return len(signatures) > 0
}

// findsInOwnCode is whether finds holds of code or of anything in it that runs with it: a function written there runs
// on its own, or not at all.
func findsInOwnCode(code *ast.Node, finds func(node *ast.Node) bool) bool {
	var visit func(node *ast.Node) bool
	visit = func(node *ast.Node) bool {
		if ast.IsFunctionLike(node) {
			return false
		}
		return finds(node) || node.ForEachChild(visit)
	}
	return visit(code)
}

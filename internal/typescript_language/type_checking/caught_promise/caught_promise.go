// Package caught_promise answers whether anything can get out of a function that gives back a promise, where nothing
// waits for the promise (#gz30c3q).
//
// `setInterval(async () => { try { await poll(); } catch (error) { show(error); } }, 1000)` loses no failure, though
// nothing waits for it. What is seen here is the usual ways to write that: an `async` function whose work sits in one
// `try` with a `catch`, a promise with a `.catch` at its end, and a function that only calls one of those. Anything
// else is answered as if something could get out, so a rule that goes quiet by this answer goes quiet too seldom.
//
// It reads the function's own body and the ones that body calls in the same file. A function from another file, a
// parameter, a method and one taken out of a hook's result can't be seen.
package caught_promise

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/reference"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/unread_value"
)

// NothingGetsOut is whether every failure of given, a function where it is handed over or an object's or a class's
// method, is seen to be caught inside it.
//
// A plain call may fail anywhere, and is let pass before the `try` and in the `catch`: `setError(error)` fails no more
// quietly there than in a callback that isn't `async`. `JSON.parse` and `new URL` are the two whose whole point is to
// throw on what they're given, so those are not.
func NothingGetsOut(ruleContext rule.Context, given *ast.Node) bool {
	judgment := &promiseJudgment{ruleContext: ruleContext, entered: map[*ast.Node]bool{}}
	return judgment.isFunctionCaught(judgment.functionOf(given))
}

// promiseJudgment is one asking of NothingGetsOut. Wherever it finds that something may get out, the whole answer is
// no, so nothing it has said yes to on the way is ever taken back.
type promiseJudgment struct {
	ruleContext rule.Context

	// entered is each function being judged or judged already. One that is asked about again from its own body, as a
	// job that starts itself over in its `catch`, lets out only what the rest of it does.
	entered map[*ast.Node]bool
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
	if ast.IsCallExpression(expression) && len(expression.Arguments()) > 0 &&
		rule.ExportNameIn(judgment.ruleContext.TypeChecker, expression.Expression(), "react") == "useCallback" {
		expression = ast.SkipParentheses(expression.Arguments()[0])
	}
	if ast.IsFunctionExpressionOrArrowFunction(expression) {
		return expression
	}
	return nil
}

func (judgment *promiseJudgment) isFunctionCaught(function *ast.Node) bool {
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
		return body != nil && judgment.isCaught(body)
	}
	statements := body.Statements()
	if len(statements) == 1 {
		// A function that only calls another, as `() => { return save(text); }` does.
		if only := statements[0]; ast.IsReturnStatement(only) || ast.IsExpressionStatement(only) {
			return only.Expression() != nil && judgment.isCaught(only.Expression())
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

// isWorkInOneTry is whether statements end in a `try` with a `catch`, with nothing before it that waits or throws and
// nothing after it.
func (judgment *promiseJudgment) isWorkInOneTry(statements []*ast.Node) bool {
	if len(statements) == 0 || !ast.IsTryStatement(statements[len(statements)-1]) {
		return false
	}
	for _, before := range statements[:len(statements)-1] {
		if !judgment.isCalm(before, waitsForNothing) {
			return false
		}
	}
	try := statements[len(statements)-1].AsTryStatement()
	return try.CatchClause != nil &&
		!findsInOwnCode(try.TryBlock, judgment.handsOnPromise) &&
		judgment.isCalm(try.CatchClause, waitsForTheCaught) &&
		(try.FinallyBlock == nil || judgment.isCalm(try.FinallyBlock, waitsForTheCaught))
}

// waiting is what code outside the `try` may wait for.
type waiting string

const (
	// waitsForNothing is the code before the `try`. A promise it waited for would fail outside the `try`.
	waitsForNothing waiting = "Nothing"

	// waitsForTheCaught is a `catch` and a `finally`, which may wait for a promise that is caught itself.
	waitsForTheCaught waiting = "TheCaught"
)

// isCalm is whether code outside a `try` lets nothing out: it throws nothing, hands on no promise that isn't caught,
// and waits for no more than waits says.
func (judgment *promiseJudgment) isCalm(code *ast.Node, waits waiting) bool {
	return !findsInOwnCode(code, func(node *ast.Node) bool {
		switch node.Kind {
		case ast.KindThrowStatement:
			return true
		case ast.KindAwaitExpression:
			return waits == waitsForNothing || !judgment.isCaught(node.Expression())
		case ast.KindForOfStatement:
			return node.AsForInOrOfStatement().AwaitModifier != nil
		case ast.KindVariableDeclarationList:
			// `await using file = open()` waits for the closing as the function ends.
			return node.Flags&ast.NodeFlagsAwaitUsing == ast.NodeFlagsAwaitUsing
		case ast.KindCallExpression:
			// A call that never comes back throws, as `fail(error)` does, or ends the program.
			return isParse(node) || type_checking.IsTypeFlagSet(
				judgment.ruleContext.TypeChecker.GetTypeAtLocation(node), checker.TypeFlagsNever)
		case ast.KindNewExpression:
			return ast.IsIdentifier(node.Expression()) && node.Expression().Text() == "URL"
		}
		return judgment.handsOnPromise(node)
	})
}

// isParse is whether call is `JSON.parse(...)`.
func isParse(call *ast.Node) bool {
	callee := call.Expression()
	return ast.IsPropertyAccessExpression(callee) && callee.Name().Text() == "parse" &&
		ast.IsIdentifier(callee.Expression()) && callee.Expression().Text() == "JSON"
}

// handsOnPromise is whether node is `return load()` or `void load()`, with no `await`, of a promise that isn't caught.
// No `try` around it catches what goes wrong, since the function has gone on by then.
//
// A promise let go in a statement of its own, `load();`, is no-floating-promises' to report. That rule passes over
// `void load()`, so nobody else would speak of one.
func (judgment *promiseJudgment) handsOnPromise(node *ast.Node) bool {
	return (ast.IsReturnStatement(node) && node.Expression() != nil || ast.IsVoidExpression(node)) &&
		judgment.givesLoosePromise(node.Expression())
}

// givesLoosePromise is whether expression may give a promise, and one that isn't seen to be caught.
func (judgment *promiseJudgment) givesLoosePromise(expression *ast.Node) bool {
	typeChecker := judgment.ruleContext.TypeChecker
	return unread_value.MayBePromise(typeChecker, expression, typeChecker.GetTypeAtLocation(expression)) &&
		!judgment.isCaught(expression)
}

// isCaught is whether the promise expression gives is seen to be caught: by a `.catch(...)` at its end, with any
// `.finally(...)` after it, or by the function it calls. What the call is handed runs outside it, so that is calm too.
func (judgment *promiseJudgment) isCaught(expression *ast.Node) bool {
	call := ast.SkipOuterExpressions(expression, ast.OEKParentheses|ast.OEKAssertions)
	if ast.IsAwaitExpression(call) {
		return judgment.isCaught(call.Expression())
	}
	if !ast.IsCallExpression(call) || slices.ContainsFunc(call.Arguments(), func(argument *ast.Node) bool {
		return !judgment.isCalm(argument, waitsForNothing)
	}) {
		return false
	}
	callee := call.Expression()
	if !ast.IsPropertyAccessExpression(callee) {
		return judgment.isFunctionCaught(judgment.functionOf(callee))
	}
	promise := callee.Expression()
	if len(call.Arguments()) != 1 || !type_checking.IsThenableType(
		judgment.ruleContext.TypeChecker, promise, judgment.ruleContext.TypeChecker.GetTypeAtLocation(promise)) {
		return false
	}
	switch callee.Name().Text() {
	case "catch":
		return judgment.isCalm(promise, waitsForNothing) && judgment.isHandlerCalm(call.Arguments()[0])
	case "finally":
		return judgment.isCaught(promise) && judgment.isHandlerCalm(call.Arguments()[0])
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
		return judgment.isFunctionCaught(function)
	}
	body := function.Body()
	if body.Kind != ast.KindBlock && judgment.givesLoosePromise(body) {
		return false
	}
	return areParametersCalm(function) && judgment.isCalm(body, waitsForNothing)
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

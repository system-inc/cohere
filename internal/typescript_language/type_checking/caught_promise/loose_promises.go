package caught_promise

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/unread_value"
)

// taking is what the code around an expression does with a promise the expression gives.
type taking string

const (
	// letGo is anything that doesn't wait: a statement of its own, a list, a property, an argument, and a variable that
	// the next `await` doesn't take in (keptPromise).
	letGo taking = "LetGo"

	// awaited is what stands in an `await`.
	awaited taking = "Awaited"

	// allAwaited is a list each of whose promises is heard of, as `Promise.all` takes one.
	allAwaited taking = "AllAwaited"

	// handedBack is what a function written inside gives back. Whoever calls that function gets the promise, and the
	// call is judged by what it gives.
	handedBack taking = "HandedBack"
)

// loosePromises finds a promise that is made inside a function and that nothing there waits for. No `try` around it
// hears of its failure, since the function has gone on by then.
//
// It goes by the type of each call, so it doesn't matter how the promise is kept. A name or a property that holds one
// isn't looked at: that promise was made elsewhere, and is judged where it was.
type loosePromises struct {
	judgment *promiseJudgment

	// returned is what becomes of the value of a `return` in the code looked at: letGo in the function asked about,
	// which nothing waits for, and handedBack in one written inside it.
	returned taking
}

// isIn is whether code, or a function written in it, makes a promise that is let go and isn't caught itself. taken is
// what becomes of the value of code.
func (loose loosePromises) isIn(code *ast.Node, taken taking) bool {
	if loose.isHandedUnheard(code) {
		// What's written in it goes with it, and is judged where whoever asks judges the function.
		loose.judgment.handedOn = append(loose.judgment.handedOn, asHandedOver(code))
		return false
	}
	if ast.IsFunctionLike(code) {
		return loosePromises{judgment: loose.judgment, returned: handedBack}.isInFunction(code)
	}
	switch code.Kind {
	case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression,
		ast.KindTypeAssertionExpression, ast.KindNonNullExpression:
		return loose.isIn(code.Expression(), taken)
	case ast.KindAwaitExpression:
		return loose.isIn(code.Expression(), awaited)
	case ast.KindVariableDeclaration:
		return loose.isIn(code.Name(), letGo) ||
			code.Initializer() != nil && loose.isIn(code.Initializer(), loose.takenNext(code))
	case ast.KindReturnStatement:
		return code.Expression() != nil && loose.isIn(code.Expression(), loose.returned)
	case ast.KindConditionalExpression:
		choice := code.AsConditionalExpression()
		return loose.isIn(choice.Condition, letGo) || loose.isIn(choice.WhenTrue, taken) ||
			loose.isIn(choice.WhenFalse, taken)
	case ast.KindBinaryExpression:
		binary := code.AsBinaryExpression()
		left, right := letGo, letGo
		switch binary.OperatorToken.Kind {
		case ast.KindBarBarToken, ast.KindQuestionQuestionToken:
			left, right = taken, taken
		case ast.KindAmpersandAmpersandToken, ast.KindCommaToken:
			// What stands on the left is only looked at. A promise there is always true.
			right = taken
		}
		return loose.isIn(binary.Left, left) || loose.isIn(binary.Right, right)
	case ast.KindArrayLiteralExpression:
		return slices.ContainsFunc(code.Elements(), func(element *ast.Node) bool {
			return loose.isInItem(element, taken)
		})
	case ast.KindCallExpression, ast.KindNewExpression, ast.KindTaggedTemplateExpression:
		return loose.isInCall(code, taken)
	}
	return loose.isInParts(code)
}

// isHandedUnheard is whether code is a function that a call takes with no place for the promise the function gives, as
// `items.forEach(async (item) => { ... })` does, and that isn't caught itself. The call may start it at once, and then
// the promise fails with nobody there to hear, whatever `try` the call stands in. It goes by the type the call takes
// the function at. Where that says nothing of a function, as `unknown` does, the call isn't seen to start it.
func (loose loosePromises) isHandedUnheard(code *ast.Node) bool {
	switch code.Kind {
	case ast.KindArrowFunction, ast.KindFunctionExpression, ast.KindIdentifier, ast.KindPropertyAccessExpression:
	default:
		return false
	}
	argument := asHandedOver(code)
	call := argument.Parent
	if !ast.IsCallOrNewExpression(call) || !slices.Contains(call.Arguments(), argument) {
		return false
	}
	typeChecker := loose.judgment.ruleContext.TypeChecker
	givesPromise := slices.ContainsFunc(
		type_checking.CollectAllCallSignatures(typeChecker, typeChecker.GetTypeAtLocation(code)),
		func(signature *checker.Signature) bool {
			return type_checking.IsThenableType(typeChecker, code, typeChecker.GetReturnTypeOfSignature(signature))
		})
	if !givesPromise || loose.waitsForWhatItRuns(call) || !loose.isTakenAsPlain(argument) {
		return false
	}
	return !loose.judgment.isHandedOnCaught(loose.judgment.functionOf(code))
}

// asHandedOver is expression with any brackets and assertions around it, as it stands among a call's arguments.
func asHandedOver(expression *ast.Node) *ast.Node {
	argument := expression
	for ast.IsOuterExpression(argument.Parent, ast.OEKParentheses|ast.OEKAssertions) {
		argument = argument.Parent
	}
	return argument
}

// waitsForWhatItRuns is whether call is the `.finally(...)` of a promise, or its `.then` or `.catch`. The first is
// typed as if it waited for nothing, and its promise fails where the function it's handed does.
func (loose loosePromises) waitsForWhatItRuns(call *ast.Node) bool {
	if !ast.IsCallExpression(call) || !ast.IsPropertyAccessExpression(call.Expression()) {
		return false
	}
	receiver, _ := loose.takenByCall(call)
	return receiver == awaited
}

// isTakenAsPlain is whether the type function is wanted at is a function that gives back no promise, or the `Function`
// a timer of the DOM takes, which doesn't say.
func (loose loosePromises) isTakenAsPlain(function *ast.Node) bool {
	typeChecker := loose.judgment.ruleContext.TypeChecker
	wanted := checker.CheckerGetContextualType(typeChecker, function, checker.ContextFlagsNone)
	if wanted == nil {
		return false
	}
	isPlain := false
	for part := range type_checking.UnionTypePartsSequence(wanted) {
		if symbol := checker.SymbolOfType(part); symbol != nil && symbol.Name() == "Function" {
			isPlain = true
		}
		for _, signature := range type_checking.GetCallSignatures(typeChecker, part) {
			if unread_value.MayBePromise(typeChecker, function, typeChecker.GetReturnTypeOfSignature(signature)) {
				return false
			}
			isPlain = true
		}
	}
	return isPlain
}

// takenNext is what becomes of the promises that declaration, a variable's, starts with. One that isn't among other
// statements, as in `if (ready) var answer = load();` and in the head of a loop, is letGo. So is the one of
// `catch (error = load())`, which parses with no list around it, and only the checker rejects it.
func (loose loosePromises) takenNext(declaration *ast.Node) taking {
	list := declaration.Parent
	if !ast.IsVariableDeclarationList(list) || !ast.IsVariableStatement(list.Parent) ||
		!list.Parent.Parent.CanHaveStatements() {
		return letGo
	}
	beside := list.AsVariableDeclarationList().Declarations.Nodes
	if slices.ContainsFunc(beside[slices.Index(beside, declaration)+1:], func(later *ast.Node) bool {
		return findsInOwnCode(later, waitsOrLeaves)
	}) {
		return letGo
	}
	statements := list.Parent.Parent.Statements()
	kept := keptPromise{
		loose:    loose,
		variable: loose.judgment.ruleContext.TypeChecker.GetSymbolAtLocation(declaration.Name()),
	}
	return kept.nextIn(statements[slices.Index(statements, list.Parent)+1:])
}

// isInParts is isIn of each part of code, none of which is waited for.
func (loose loosePromises) isInParts(code *ast.Node) bool {
	return code.ForEachChild(func(part *ast.Node) bool { return loose.isIn(part, letGo) })
}

// isInFunction is isIn of a function, or a class's member, written inside the one asked about.
func (loose loosePromises) isInFunction(function *ast.Node) bool {
	return function.ForEachChild(func(part *ast.Node) bool {
		if part == function.Body() && part.Kind != ast.KindBlock {
			return loose.isIn(part, loose.returned)
		}
		return loose.isIn(part, letGo)
	})
}

// isInItem is isIn of an item of a list. An `await` of the list itself waits for nothing in it.
func (loose loosePromises) isInItem(element *ast.Node, list taking) bool {
	taken := letGo
	switch {
	case list == handedBack:
		taken = handedBack
	case list == allAwaited && ast.IsSpreadElement(element):
		taken = allAwaited
	case list == allAwaited:
		taken = awaited
	}
	if ast.IsSpreadElement(element) {
		return loose.isIn(element.Expression(), taken)
	}
	return loose.isIn(element, taken)
}

// isInCall is isIn of a call, a `new` or a tagged template: the promise it gives, and those made for what it is handed.
func (loose loosePromises) isInCall(call *ast.Node, taken taking) bool {
	typeChecker := loose.judgment.ruleContext.TypeChecker
	given := typeChecker.GetTypeAtLocation(call)
	if !isParse(call) && !loose.isHeard(call, given, taken) && unread_value.MayBePromise(typeChecker, call, given) {
		// One that catches everything itself has been looked through for that.
		return !loose.judgment.isCaught(call, standingInside(call))
	}
	if !ast.IsCallExpression(call) || !ast.IsPropertyAccessExpression(call.Expression()) {
		return loose.isInParts(call)
	}
	receiver, handed := loose.takenByCall(call)
	return loose.isIn(call.Expression().Expression(), receiver) ||
		slices.ContainsFunc(call.Arguments(), func(argument *ast.Node) bool { return loose.isIn(argument, handed) })
}

// takenByCall is what call, a method's, does with the promise it's called on and with the ones it's handed, where what
// call itself gives is waited for.
func (loose loosePromises) takenByCall(call *ast.Node) (receiver taking, handed taking) {
	typeChecker := loose.judgment.ruleContext.TypeChecker
	object := call.Expression().Expression()
	switch call.Expression().Name().Text() {
	case "then", "catch", "finally":
		if type_checking.IsThenableType(typeChecker, object, typeChecker.GetTypeAtLocation(object)) {
			// Its failure becomes that of the promise the call gives.
			return awaited, letGo
		}
	case "all", "allSettled", "any", "race":
		if ast.IsIdentifier(object) && object.Text() == "Promise" &&
			rule.IsFirstDeclaredInDeclarationFile(typeChecker.GetSymbolAtLocation(object)) {
			return letGo, allAwaited
		}
	}
	return letGo, letGo
}

// isHeard is whether taken waits for what a call gives, by its type: an `await` waits for a promise, and not for the
// promises in a list.
func (loose loosePromises) isHeard(call *ast.Node, given *checker.Type, taken taking) bool {
	switch taken {
	case allAwaited, handedBack:
		return true
	case awaited:
		typeChecker := loose.judgment.ruleContext.TypeChecker
		return !type_checking.ListHolds(typeChecker, given, func(item *checker.Type) bool {
			return type_checking.IsThenableType(typeChecker, call, item)
		})
	}
	return false
}

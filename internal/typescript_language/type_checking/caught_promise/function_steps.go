package caught_promise

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/unread_value"
)

// functionSteps judges the statements of a function one by one. Nothing gets out of the function where nothing gets out
// of any of them (#x2ds211).
//
// Each step answers only for its own failures. That a later one goes on after an earlier one has failed, and shows
// "Saved" of what wasn't, isn't seen.
type functionSteps struct {
	judgment *promiseJudgment

	// holdsCaught is whether a step was found that catches: a `try` with a `catch`, or one that waits for a promise or
	// gives one back that is caught itself. A function with nothing but plain work has none, and isn't seen to catch
	// anything.
	holdsCaught bool
}

// areCaught is whether each of statements lets nothing out.
func (steps *functionSteps) areCaught(statements []*ast.Node) bool {
	return !slices.ContainsFunc(statements, func(statement *ast.Node) bool { return !steps.isCaught(statement) })
}

// isCaught is whether statement lets nothing out. One that holds others does where each of them does, and what stands
// in its head is held to what plain work is: `if (await isReady())` may fail, whatever its branches catch.
func (steps *functionSteps) isCaught(statement *ast.Node) bool {
	switch statement.Kind {
	case ast.KindTryStatement:
		if statement.AsTryStatement().CatchClause != nil {
			steps.holdsCaught = true
			return steps.judgment.isTryCaught(statement.AsTryStatement())
		}
	case ast.KindBlock:
		return steps.areCaught(statement.Statements())
	case ast.KindLabeledStatement:
		return steps.isCaught(statement.AsLabeledStatement().Statement)
	case ast.KindIfStatement:
		choice := statement.AsIfStatement()
		return steps.isPlain(choice.Expression) && steps.isCaught(choice.ThenStatement) &&
			(choice.ElseStatement == nil || steps.isCaught(choice.ElseStatement))
	case ast.KindSwitchStatement:
		return steps.isSwitchCaught(statement.AsSwitchStatement())
	case ast.KindWhileStatement:
		return steps.isPlain(statement.Expression()) && steps.isCaught(statement.AsWhileStatement().Statement)
	case ast.KindDoStatement:
		return steps.isPlain(statement.Expression()) && steps.isCaught(statement.AsDoStatement().Statement)
	case ast.KindForStatement:
		loop := statement.AsForStatement()
		return steps.isPlain(loop.Initializer) && steps.isPlain(loop.Condition) && steps.isPlain(loop.Incrementor) &&
			steps.isCaught(loop.Statement)
	case ast.KindForInStatement, ast.KindForOfStatement:
		loop := statement.AsForInOrOfStatement()
		// `for await` waits for each item in its head, outside any `try` in its body.
		return loop.AwaitModifier == nil && steps.isPlain(loop.Initializer) && steps.isPlain(loop.Expression) &&
			steps.isCaught(loop.Statement)
	}
	return steps.isPlain(statement)
}

// isSwitchCaught is isCaught of a `switch`.
func (steps *functionSteps) isSwitchCaught(choice *ast.SwitchStatement) bool {
	return steps.isPlain(choice.Expression) &&
		!slices.ContainsFunc(choice.CaseBlock.AsCaseBlock().Clauses.Nodes, func(clause *ast.Node) bool {
			return ast.IsCaseClause(clause) && !steps.isPlain(clause.Expression()) ||
				!steps.areCaught(clause.Statements())
		})
}

// isPlain is whether code, a statement with no `try` to catch for it or a part of another's head, lets nothing out. It
// may wait for a promise that is caught itself. code is nil for a part left out, as each may be in `for (;;)`.
func (steps *functionSteps) isPlain(code *ast.Node) bool {
	if code == nil {
		return true
	}
	if !steps.judgment.isCalm(code, waitsForTheCaught) {
		return false
	}
	// It's calm, so what it waits for or gives back is caught.
	steps.holdsCaught = steps.holdsCaught || findsInOwnCode(code, steps.waitsOrGivesPromise)
	return true
}

// waitsOrGivesPromise is whether node is an `await`, or a `return` of what may be a promise.
func (steps *functionSteps) waitsOrGivesPromise(node *ast.Node) bool {
	if ast.IsReturnStatement(node) && node.Expression() != nil {
		typeChecker, given := steps.judgment.ruleContext.TypeChecker, node.Expression()
		return unread_value.MayBePromise(typeChecker, given, typeChecker.GetTypeAtLocation(given))
	}
	return ast.IsAwaitExpression(node)
}

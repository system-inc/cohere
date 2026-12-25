package typescript

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// noFloatingPromisesName is the rule that speaks of a promise nobody takes.
const noFloatingPromisesName = "@typescript-eslint/no-floating-promises"

// promiseChains tells whether somebody hears of the failure of a promise a call gives, by what is done with it in the
// expression around it (#22f3kh5).
//
// `open().catch(show).finally(close);` is why it's asked. The promise `finally` gives fails where `close` does, and
// nobody takes it. no-floating-promises looks past the `finally`, finds the `.catch` and is satisfied.
type promiseChains struct {
	ruleContext rule.Context

	// floating is no-floating-promises' look at a statement, saying whether it reports it, and nil where that rule is
	// off for the file, less severe than the one asking, or can't read its options. It is made once, and only where a
	// statement is asked about, since most files hold none.
	floating func() func(statement *ast.Node) bool
}

// newPromiseChains is promiseChains for asking, the rule that would speak where nobody hears.
func newPromiseChains(ruleContext rule.Context, asking string) promiseChains {
	return promiseChains{
		ruleContext: ruleContext,
		floating: sync.OnceValue(func() func(statement *ast.Node) bool {
			if !ruleContext.RuleAsSevereFor(noFloatingPromisesName, asking) {
				return nil
			}
			options, isTold := rule.RuleOptionsFor(ruleContext, NoFloatingPromises)
			if !isTold {
				return nil
			}
			// The rule itself is run over the statement, with its own options, and listened to. So it's relied on only
			// for what it really says.
			isReported := false
			listening := ruleContext
			listening.Report = func(rule.Diagnostic) { isReported = true }
			listen := NoFloatingPromises.Run(listening, options)[ast.KindExpressionStatement]
			return func(statement *ast.Node) bool {
				isReported = false
				listen(statement)
				return isReported
			}
		}),
	}
}

// isHeard is whether a failure of promise, an expression that gives one, comes to somebody. It does where a `.catch`
// after it takes it, where it's awaited, returned, kept or handed on, and where a `void` says that it's let go on
// purpose. Where all of it is a statement, nobody hears but no-floating-promises, if that rule reports it.
func (chains promiseChains) isHeard(promise *ast.Node) bool {
	given := promise
	for {
		around := given.Parent
		switch {
		case ast.IsExpressionStatement(around):
			look := chains.floating()
			return look != nil && look(around)
		case ast.IsAccessExpression(around) && ast.IsCallExpression(around.Parent):
			if !chains.isFailurePassedOn(around) {
				return true
			}
			given = around.Parent
		case isValuePassedOn(around, given):
			given = around
		default:
			return true
		}
	}
}

// isFailurePassedOn is whether the promise that method, the `open().then` of `open().then(show)`, is called on hands
// its failure to the one the call gives: a `finally`, and a `then` or a `catch` with no handler for it.
func (chains promiseChains) isFailurePassedOn(method *ast.Node) bool {
	name, _ := checker.CheckerGetAccessedPropertyName(chains.ruleContext.TypeChecker, method)
	given := len(method.Parent.Arguments())
	switch name {
	case "finally":
		return true
	case "then":
		return given < 2
	case "catch":
		return given < 1
	}
	return false
}

// isValuePassedOn is whether around, an expression, gives what value in it gives, or does so on one of its ways. What
// stands left of a comma is let go there, and is taken as if it weren't, since the statement around it is asked about.
func isValuePassedOn(around *ast.Node, value *ast.Node) bool {
	switch around.Kind {
	case ast.KindParenthesizedExpression, ast.KindAsExpression, ast.KindSatisfiesExpression,
		ast.KindTypeAssertionExpression, ast.KindNonNullExpression:
		return true
	case ast.KindConditionalExpression:
		return around.AsConditionalExpression().Condition != value
	case ast.KindBinaryExpression:
		switch around.AsBinaryExpression().OperatorToken.Kind {
		case ast.KindBarBarToken, ast.KindQuestionQuestionToken, ast.KindAmpersandAmpersandToken, ast.KindCommaToken:
			return true
		}
	}
	return false
}

package typescript

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// unwaitedFunctions tells of a function that gives back a promise, put where nothing waits for it, whether anything is
// lost by that. no-misused-promises asks before it reports one (#gz30c3q).
type unwaitedFunctions struct {
	ruleContext rule.Context

	// checked is the kinds of place the rule looks at.
	checked checkedVoidPlaces

	calls libraryCalls
}

// losesNothing is whether value, a function that gives back a promise where nothing waits for it, is seen to lose
// nothing by that, by three things that must all hold. A library calls it, so nobody could have waited. It has no
// answer to give. And every failure is caught inside it. The first is asked first, since it costs the least to see.
func (functions unwaitedFunctions) losesNothing(value *ast.Node) bool {
	return functions.fateOf(value) == caught_promise.Caught
}

// fateOf is what becomes of the failures of value, and GetsOut where more than a failure may be lost: an answer, or the
// waiting that code of our own could have done. value is nil for a class's member with no value yet.
func (functions unwaitedFunctions) fateOf(value *ast.Node) caught_promise.Fate {
	places := libraryPlaces{voidPlaces{typeChecker: functions.ruleContext.TypeChecker}}
	if value == nil || !places.isLibrarysPlace(value) ||
		!caught_promise.HasNothingToTell(functions.ruleContext, value) {
		return caught_promise.GetsOut
	}
	return functions.fateOfFailures(value)
}

// fateOfFailures is what becomes of the failures of value, a function, that the rule doesn't speak of elsewhere.
//
// `orders.forEach(async (order) => { ... })` in value may lose a failure too, whatever `try` it stands in. The rule
// says so at the function `forEach` is given, which is where it's mended, and once is enough (#x2ds211). So it's held
// against value only where the rule doesn't judge that place, by the kinds of place in checked. Nor is it where the
// call never runs what it's handed, as Node's `off` doesn't, since nothing is lost there whoever looks.
func (functions unwaitedFunctions) fateOfFailures(value *ast.Node) caught_promise.Fate {
	places := voidPlaces{typeChecker: functions.ruleContext.TypeChecker}
	fate, handedOn := caught_promise.FateOf(functions.ruleContext, value)
	if slices.ContainsFunc(handedOn, func(function *ast.Node) bool {
		return !places.isJudged(function, functions.checked) && !functions.calls.isLosslessFor(function)
	}) {
		return caught_promise.GetsOut
	}
	return fate
}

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
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// NothingGetsOut is whether every failure of given, a function where it is handed over or an object's or a class's
// method, is seen to be caught inside it.
//
// A plain call may fail anywhere, and is let pass before the `try`, after it and in the `catch`: `setError(error)`
// fails no more quietly there than in a callback that isn't `async`. `JSON.parse` and `new URL` are the two whose whole
// point is to throw on what they're given, so those are not.
func NothingGetsOut(ruleContext rule.Context, given *ast.Node) bool {
	judgment := &promiseJudgment{ruleContext: ruleContext, entered: map[*ast.Node]bool{}}
	return judgment.isFunctionCaught(judgment.functionOf(given))
}

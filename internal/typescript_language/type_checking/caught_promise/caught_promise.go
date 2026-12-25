// Package caught_promise answers whether anything can get out of a function that gives back a promise, where nothing
// waits for the promise (#gz30c3q).
//
// `setInterval(async () => { try { await poll(); } catch (error) { show(error); } }, 1000)` loses no failure, though
// nothing waits for it. What is seen here is the usual ways to write that: an `async` function each of whose steps
// catches its own failures, by a `try` with a `catch` or a `.catch`, with plain work around them (functionSteps), a
// promise with a `.catch` at its end, and a function that only calls one of those. Anything else is answered as if
// something could get out, so a rule that goes quiet by this answer goes quiet too seldom.
//
// A promise the function makes on the way counts too. One that isn't awaited where it's made fails after the `try` has
// been left, so nothing there hears of it (loosePromises). So does one that a function handed on makes, where the call
// that takes the function has no place for its promise: `items.forEach(async (item) => { ... })`.
//
// Only failures are looked at. One that is caught and told as a success, and what a way out in the middle leaves half
// done, are let go.
//
// It reads the function's own body and the ones that body calls in the same file. A function from another file, a
// parameter, a method and one taken out of a hook's result can't be seen.
package caught_promise

import (
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Fate is what becomes of the failures of a function that gives back a promise.
type Fate string

const (
	// GetsOut is a function some failure may get out of, and any that can't be seen to catch them all.
	GetsOut Fate = "GetsOut"

	// Unheard is one that would be Caught, but for the `.catch` at its end, which does nothing: `.catch(() => {})`, or
	// `.catch(() => null)`, with no comment to say why.
	Unheard Fate = "Unheard"

	// Caught is one whose every failure is caught inside it.
	Caught Fate = "Caught"
)

// FateOf is what is seen to become of every failure of given, a function where it is handed over or an object's or a
// class's method.
//
// A plain call may fail anywhere, and is let pass outside every `try` and in a `catch`: `setError(error)` fails no more
// quietly there than in a callback that isn't `async`. `JSON.parse` and `new URL` are the two whose whole point is to
// throw on what they're given, so those are not.
//
// handedOn is each function that given hands to a call with no place for its promise, and that isn't seen to catch
// everything itself: `save` in `items.forEach(save)`, as it stands among the call's arguments. fate leaves their
// failures out, and those do get out. Whether that is said of given or at the function handed on is the asking rule's
// to decide.
func FateOf(ruleContext rule.Context, given *ast.Node) (fate Fate, handedOn []*ast.Node) {
	judgment := newPromiseJudgment(ruleContext)
	return judgment.fateOf(given), judgment.handedOn
}

// FateOfCall is what is seen to become of every failure of the promise call gives, a call of a function by its name or
// where it's written, and of each promise made for what call hands over: `load(save())` makes two. A failure of a
// function handed on (FateOf) gets out here too, and is taken to where the call never runs that function, as Node's
// `off` doesn't: whose `off` it is isn't asked.
func FateOfCall(ruleContext rule.Context, call *ast.Node) Fate {
	judgment := newPromiseJudgment(ruleContext)
	if slices.ContainsFunc(call.Arguments(), func(argument *ast.Node) bool {
		return judgment.makesLoosePromise(argument, letGo)
	}) {
		return GetsOut
	}
	fate := judgment.fateOf(call.Expression())
	if len(judgment.handedOn) > 0 {
		return GetsOut
	}
	return fate
}

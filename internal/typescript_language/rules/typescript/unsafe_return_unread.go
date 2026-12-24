package typescript

import (
	"sync"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// isUnsafeReturnUnread is whether nothing need be said of the `any` returnNode gives back, since nobody reads it
// (#gz30c3q). reportingNode is where no-unsafe-return would point.
//
// That a place's type says `void` isn't enough by itself. `later(() => event.data)` does nothing at all, so somebody
// has to say something of it. It's left only where strict-void-return does, or where the value is kept.
//
// Mutates: unwanted hears the places the function around returnNode may stand in
func isUnsafeReturnUnread(
	ruleContext rule.Context,
	unwanted *unwantedReturns,
	returnNode *ast.Node,
	reportingNode *ast.Node,
) bool {
	function := type_checking.GetParentFunctionNode(returnNode)
	return isUnsafeReturnKept(ruleContext, function, returnNode) || unwanted.isReported(function, reportingNode)
}

// isUnsafeReturnKept is whether returnNode is an assignment, as in `later((event) => (last = event.data))`, in a
// function whose place says it gives back nothing. The value is kept in `last`, and that it's also given back is only
// how a short function is written. Whether `last` may hold it is no-unsafe-assignment's to say.
//
// A place that says `void | boolean` reads what it gets, so nothing but `void` counts.
func isUnsafeReturnKept(ruleContext rule.Context, function *ast.Node, returnNode *ast.Node) bool {
	if !ast.IsAssignmentExpression(ast.SkipParentheses(returnNode), false) {
		return false
	}
	places := &strictVoidReturnState{ruleContext: ruleContext}
	return places.isVoidReturningFunctionType(unsafeReturnFunctionType(ruleContext, function))
}

// unwantedReturns is the returns in one file that strict-void-return reports there as severely as no-unsafe-return
// would. "Nobody wants this value" is the nearer thing to say of one, and once that is mended there is no `any` left to
// speak of.
//
// The rule itself is run over the places a function may stand in, with its own options, and listened to. So this one is
// quiet only of what that one really says, whatever it comes to say.
//
// Each place is heard once. A place can hold any number of returns, as a table of handlers does, and that rule judges
// them all each time it hears the place.
type unwantedReturns struct {
	ruleContext rule.Context

	// listeners is strict-void-return's for the file, and nil where that rule is off, less severe, or can't read its
	// options. It is asked once and only where an `any` is given back, since most files hold none.
	listeners func() rule.Listeners

	// hearing is the place the rule is hearing now, heard every place it has heard, and reported what it said there.
	hearing  *ast.Node
	heard    map[*ast.Node]bool
	reported map[unwantedReturn]bool
}

// unwantedReturn is where a finding strict-void-return had of a place starts.
type unwantedReturn struct {
	place *ast.Node
	start int
}

func newUnwantedReturns(ruleContext rule.Context) *unwantedReturns {
	unwanted := &unwantedReturns{
		ruleContext: ruleContext,
		heard:       map[*ast.Node]bool{},
		reported:    map[unwantedReturn]bool{},
	}
	unwanted.listeners = sync.OnceValue(func() rule.Listeners {
		if !ruleContext.RuleAsSevereFor(strictVoidReturnName, noUnsafeReturnName) {
			return nil
		}
		options, isTold := rule.RuleOptionsFor(ruleContext, StrictVoidReturn)
		if !isTold {
			return nil
		}
		listening := ruleContext
		listening.Report = func(found rule.Diagnostic) {
			unwanted.reported[unwantedReturn{place: unwanted.hearing, start: found.Range.Pos()}] = true
		}
		return StrictVoidReturn.Run(listening, options)
	})
	return unwanted
}

// isReported is whether that rule reports the return at reportingNode, a `return` or the short body of function.
func (unwanted *unwantedReturns) isReported(function *ast.Node, reportingNode *ast.Node) bool {
	listeners := unwanted.listeners()
	if listeners == nil {
		return false
	}
	start := rule.TokenRange(unwanted.ruleContext.SourceFile, ast.SkipParentheses(reportingNode)).Pos()
	// A method is a place itself. Any other function stands in its parent, or in the object or the attribute around
	// that.
	place := function
	for range 3 {
		if place == nil {
			break
		}
		if listen := listeners[place.Kind]; listen != nil && !unwanted.heard[place] {
			unwanted.heard[place], unwanted.hearing = true, place
			listen(place)
		}
		if unwanted.reported[unwantedReturn{place: place, start: start}] {
			return true
		}
		place = place.Parent
	}
	return false
}

package typescript

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// isUnsafeReturnUnread is whether nothing need be said of the `any` returnNode gives back, since nobody reads it
// (#gz30c3q). reportingNode is where no-unsafe-return would point.
//
// That a place's type says `void` isn't enough by itself. `later(() => event.data)` does nothing at all, so somebody
// has to say something of it. It's left only where strict-void-return does, or where the value is kept.
func isUnsafeReturnUnread(ruleContext rule.Context, returnNode *ast.Node, reportingNode *ast.Node) bool {
	function := type_checking.GetParentFunctionNode(returnNode)
	return isUnsafeReturnKept(ruleContext, function, returnNode) ||
		isReportedAsUnwanted(ruleContext, function, reportingNode)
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

// isReportedAsUnwanted is whether strict-void-return reports the return at reportingNode, a `return` or the short body
// of function, in this file and as severely as no-unsafe-return would. "Nobody wants this value" is the nearer thing to
// say of it, and once that is mended there is no `any` left to speak of.
//
// The rule itself is run over the places function may stand in, with its own options, and listened to. So this one is
// quiet only of what that one really says, whatever it comes to say.
func isReportedAsUnwanted(ruleContext rule.Context, function *ast.Node, reportingNode *ast.Node) bool {
	if !ruleContext.RuleAsSevereFor(strictVoidReturnName, noUnsafeReturnName) {
		return false
	}
	options, isTold := rule.RuleOptionsFor(ruleContext, StrictVoidReturn)
	if !isTold {
		return false
	}
	start := rule.TokenRange(ruleContext.SourceFile, ast.SkipParentheses(reportingNode)).Pos()
	isReported := false
	listening := ruleContext
	listening.Report = func(found rule.Diagnostic) {
		isReported = isReported || found.Range.Pos() == start
	}
	listeners := StrictVoidReturn.Run(listening, options)
	// A method is a place itself. Any other function stands in its parent, or in the object or the attribute around
	// that.
	place := function
	for range 3 {
		if place == nil {
			break
		}
		if listen := listeners[place.Kind]; listen != nil {
			listen(place)
		}
		place = place.Parent
	}
	return isReported
}

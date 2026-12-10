package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// clockCapabilityJudgment is one file's state: nexus's Clock, read of the program on the first read of a clock-shaped
// name, since most files have none.
type clockCapabilityJudgment struct {
	capability *capabilityJudgment
}

// checkCall reports `Date.now()`, `performance.now()`, and a call of `setTimeout` or `setInterval`.
func (judgment *clockCapabilityJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == "now" {
		receiver := ast.SkipParentheses(callee.Expression())
		switch {
		case judgment.capability.isGlobal(receiver, "Date"):
			judgment.report(node, clockDateNow)
		case judgment.capability.isGlobal(receiver, "performance"):
			judgment.report(node, clockPerformanceNow)
		}
		return
	}
	switch {
	case judgment.capability.isGlobal(callee, "setTimeout"):
		judgment.report(callee, clockTimeout)
	case judgment.capability.isGlobal(callee, "setInterval"):
		judgment.report(callee, clockInterval)
	}
}

// checkNew reports `new Date()` with no argument; one with an argument converts a value and reads no clock.
func (judgment *clockCapabilityJudgment) checkNew(node *ast.Node) {
	expression := node.AsNewExpression()
	if expression.Arguments != nil && len(expression.Arguments.Nodes) > 0 {
		return
	}
	if judgment.capability.isGlobal(ast.SkipParentheses(expression.Expression), "Date") {
		judgment.report(node, clockNewDate)
	}
}

// report reports one read of the clock on node, with its fix where it has one: the read rewritten as its reading on the
// clock in effect, joined with the import `Clock` needs. A timer has none.
func (judgment *clockCapabilityJudgment) report(node *ast.Node, read clockRead) {
	ruleContext := judgment.capability.ruleContext
	message := rule.Message{
		Id:          read.id,
		Description: clockTexts[read.id].Render(map[string]string{"module": clockCapabilityModule}),
	}
	if read.replacement == "" {
		ruleContext.ReportNode(node, message)
		return
	}
	fix, fixable := judgment.capability.fix(node, read.replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

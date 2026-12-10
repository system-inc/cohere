package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// clockDoorJudgment is one file's state: the clock's door, read of the program on the first read of a clock-shaped
// name, since most files have none.
type clockDoorJudgment struct {
	door *doorJudgment
}

// checkCall reports `Date.now()`, `performance.now()`, and a call of `setTimeout` or `setInterval`.
func (judgment *clockDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == "now" {
		receiver := ast.SkipParentheses(callee.Expression())
		switch {
		case judgment.door.isGlobal(receiver, "Date"):
			judgment.report(node, clockDoorDateNow)
		case judgment.door.isGlobal(receiver, "performance"):
			judgment.report(node, clockDoorPerformanceNow)
		}
		return
	}
	switch {
	case judgment.door.isGlobal(callee, "setTimeout"):
		judgment.report(callee, clockDoorTimeout)
	case judgment.door.isGlobal(callee, "setInterval"):
		judgment.report(callee, clockDoorInterval)
	}
}

// checkNew reports `new Date()` with no argument; one with an argument converts a value and reads no clock.
func (judgment *clockDoorJudgment) checkNew(node *ast.Node) {
	expression := node.AsNewExpression()
	if expression.Arguments != nil && len(expression.Arguments.Nodes) > 0 {
		return
	}
	if judgment.door.isGlobal(ast.SkipParentheses(expression.Expression), "Date") {
		judgment.report(node, clockDoorNewDate)
	}
}

// report reports one read of the clock on node, with its fix where it has one: the read rewritten as its reading on
// the clock in effect, joined with the import its call needs. A timer has none.
func (judgment *clockDoorJudgment) report(node *ast.Node, read clockDoorRead) {
	ruleContext := judgment.door.ruleContext
	message := rule.Message{
		Id:          read.id,
		Description: clockDoorTexts[read.id].Render(map[string]string{"module": clockDoorModule}),
	}
	if read.replacement == "" {
		ruleContext.ReportNode(node, message)
		return
	}
	fix, fixable := judgment.door.fix(node, read.replacement, read.importName)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

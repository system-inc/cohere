package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// processEndCapabilityJudgment is one file's state: nexus's Process, read of the program on the first call of a
// `process`-shaped receiver, since most files have none.
type processEndCapabilityJudgment struct {
	capability *capabilityJudgment
}

// checkCall reports `process.exit(...)`, with any exit code or none.
func (judgment *processEndCapabilityJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier ||
		callee.Name().Text() != processEndExit {
		return
	}
	if !judgment.capability.isGlobal(ast.SkipParentheses(callee.Expression()), processEndGlobal) {
		return
	}
	ruleContext := judgment.capability.ruleContext
	ruleContext.ReportNode(node, rule.Message{
		Id:          processEndExitId,
		Description: processEndExitText.Render(map[string]string{"module": processEndCapabilityModule}),
	})
}

package nexus

import "github.com/microsoft/TypeScript/tsc/shim/ast"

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
	judgment.capability.report(node, capabilityFinding{message: processEndExitMessage})
}

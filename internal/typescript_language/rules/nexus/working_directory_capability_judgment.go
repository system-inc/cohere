package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// workingDirectoryDoorJudgment is one file's state: the working directory's door, read of the program on the first
// call of a `process`-shaped name, since most files have none.
type workingDirectoryCapabilityJudgment struct {
	capability *capabilityJudgment
}

// checkCall reports `process.cwd()` and `process.chdir(directory)`.
func (judgment *workingDirectoryCapabilityJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	receiver := ast.SkipParentheses(callee.Expression())
	switch callee.Name().Text() {
	case "cwd":
		if judgment.capability.isGlobal(receiver, workingDirectoryGlobal) {
			judgment.report(node, node, workingDirectoryRead)
		}
	case "chdir":
		// The callee alone is rewritten, so the directory and anything written among the arguments stay as they are.
		if judgment.capability.isGlobal(receiver, workingDirectoryGlobal) {
			judgment.report(node, callee, workingDirectoryChange)
		}
	}
}

// report reports one reach into the machine's working directory on node, with its fix where it has one: replaced,
// the part of node the fix rewrites, rewritten as the door's call or callee, joined with the import the door needs.
func (judgment *workingDirectoryCapabilityJudgment) report(
	node *ast.Node,
	replaced *ast.Node,
	reach workingDirectoryReach,
) {
	ruleContext := judgment.capability.ruleContext
	description := workingDirectoryTexts[reach.id].Render(map[string]string{"module": workingDirectoryCapabilityModule})
	message := rule.Message{Id: reach.id, Description: description}
	fix, fixable := judgment.capability.fix(replaced, reach.replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// workingDirectoryCapabilityJudgment is one file's state: nexus's Process, read of the program on the first call of a
// `process`-shaped name, since most files have none, and whether next.config loads the file, asked on its first reach.
type workingDirectoryCapabilityJudgment struct {
	capability *capabilityJudgment
	// isLoadedByConfiguration asks whether next.config loads the file, the rule's own read of its program, and
	// configurationRead and loadedByConfiguration are whether it was asked yet and its answer.
	isLoadedByConfiguration func() bool
	configurationRead       bool
	loadedByConfiguration   bool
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

// report reports one reach into the machine's working directory on node, with its fix where it has one: replaced, the
// part of node the fix rewrites, rewritten as the call or callee on `Process`, joined with the import `Process` needs.
func (judgment *workingDirectoryCapabilityJudgment) report(
	node *ast.Node,
	replaced *ast.Node,
	reach workingDirectoryReach,
) {
	ruleContext := judgment.capability.ruleContext
	if !judgment.configurationRead {
		judgment.loadedByConfiguration = judgment.isLoadedByConfiguration()
		judgment.configurationRead = true
	}
	if judgment.loadedByConfiguration {
		return
	}
	description := workingDirectoryTexts[reach.id].Render(map[string]string{"module": workingDirectoryCapabilityModule})
	message := rule.Message{Id: reach.id, Description: description}
	fix, fixable := judgment.capability.fix(replaced, reach.replacement)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

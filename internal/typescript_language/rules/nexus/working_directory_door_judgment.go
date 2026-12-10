package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// workingDirectoryDoorJudgment is one file's state: the working directory's door, read of the program on the first
// call of a `process`-shaped name, since most files have none.
type workingDirectoryDoorJudgment struct {
	door *doorJudgment
}

// checkCall reports `process.cwd()` and `process.chdir(directory)`.
func (judgment *workingDirectoryDoorJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier {
		return
	}
	receiver := ast.SkipParentheses(callee.Expression())
	switch callee.Name().Text() {
	case "cwd":
		if judgment.door.isGlobal(receiver, workingDirectoryDoorGlobal) {
			judgment.report(node, node, workingDirectoryDoorRead)
		}
	case "chdir":
		// The callee alone is rewritten, so the directory and anything written among the arguments stay as they are.
		if judgment.door.isGlobal(receiver, workingDirectoryDoorGlobal) {
			judgment.report(node, callee, workingDirectoryDoorChange)
		}
	}
}

// report reports one reach into the machine's working directory on node, with its fix where it has one: replaced,
// the part of node the fix rewrites, rewritten as the door's call or callee, joined with the import its name needs.
func (judgment *workingDirectoryDoorJudgment) report(
	node *ast.Node,
	replaced *ast.Node,
	reach workingDirectoryDoorReach,
) {
	ruleContext := judgment.door.ruleContext
	description := workingDirectoryDoorTexts[reach.id].Render(map[string]string{"module": workingDirectoryDoorModule})
	message := rule.Message{Id: reach.id, Description: description}
	fix, fixable := judgment.door.fix(replaced, reach.replacement, reach.importName)
	if !fixable {
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, fix)
}

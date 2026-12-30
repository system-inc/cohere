package nexus

import "github.com/microsoft/TypeScript/tsc/shim/ast"

// workingDirectoryCapabilityJudgment is one file's state: nexus's Process, read of the program on the first call of a
// `process`-shaped name, since most files have none, and whether the file is loaded before nexus can be, asked on its
// first reach.
type workingDirectoryCapabilityJudgment struct {
	capability *capabilityJudgment
	// isLoadedBeforeNexus asks whether the file is loaded where nothing of nexus's can be imported yet, by next.config
	// or before the loader that resolves aliases, the rule's own read of its program, and loadedBeforeRead and
	// loadedBeforeNexus are whether it was asked yet and its answer.
	isLoadedBeforeNexus func() bool
	loadedBeforeRead    bool
	loadedBeforeNexus   bool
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
	if !judgment.loadedBeforeRead {
		judgment.loadedBeforeNexus = judgment.isLoadedBeforeNexus()
		judgment.loadedBeforeRead = true
	}
	if judgment.loadedBeforeNexus {
		return
	}
	judgment.capability.report(node, capabilityFinding{
		message:     reach.message,
		replaced:    replaced,
		replacement: reach.replacement,
		called:      reach.called,
		texts:       workingDirectoryReplacementTexts,
	})
}

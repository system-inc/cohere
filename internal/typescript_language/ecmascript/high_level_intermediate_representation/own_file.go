package high_level_intermediate_representation

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// requireOwnFile panics when node sits in another file than the one ruleContext is on.
//
// The model reads the text, the comments and the places of the file its function sits in. A rule asking it about its
// own file reads nothing of another that a shape leaves out, so it may rest on shapes (rule.TypeReachShapes). Asked
// about another file's function the model would read that file's text unseen, and a cached finding would outlive an
// edit there. The guard on shapes takes a call that hands the model its rule's context at its word, and this holds it.
func requireOwnFile(ruleContext rule.Context, node *ast.Node) {
	if sourceFile := ast.GetSourceFileOfNode(node); sourceFile != ruleContext.SourceFile {
		// Invariant: every caller asks about a function of the file it judges.
		panic("high_level_intermediate_representation: asked about a function outside the file the rule judges")
	}
}

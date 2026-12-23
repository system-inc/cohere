package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// PragmaBinding claims TypeReach Shapes and asks the pragma reader about a bare callee, handing it the rule's own file
// as the React rules that call it do, and it reads its file's text through a node, which the scan can't tell from
// another file's, so the reader's call is the only way it reaches another file's declarations. On disk the scan admits the claim; the pragma probe's overlay hands the
// reader an arbitrary home instead, and the scan must refuse it.
var PragmaBinding = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/pragma-binding",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindCallExpression: func(node *ast.Node) {
				callee := node.AsCallExpression().Expression
				if callee == nil || callee.Kind != ast.KindIdentifier {
					return
				}
				if isPragmaCallee(ruleContext, callee) {
					ruleContext.Note("guard-overlay/pragma-call")
				}
			},
			ast.KindFunctionDeclaration: func(node *ast.Node) {
				if ast.GetSourceFileOfNode(node).Text() == "" {
					ruleContext.Note("guard-overlay/function-in-an-empty-file")
				}
			},
		}
	},
}

// isPragmaCallee asks the pragma reader whether callee, a bare identifier in the rule's own file, is bound by the React
// pragma, through a helper as the React rules ask it, so the scan follows the call into the rule's own code.
func isPragmaCallee(ruleContext rule.Context, callee *ast.Node) bool {
	return rule.IsReactPragmaBinding(ruleContext.SourceFile, ruleContext.TypeChecker, ruleContext.FileCache, callee)
}

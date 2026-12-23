package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/comments"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking"
)

// ReadsOwnComments claims TypeReach Shapes, reads the nodes of other files' declarations, and reads the comments of its
// own file, handing one reader its context and another that context's file, so the scan admits it. The probe's overlays
// hand each another file, and the scan must refuse the rule.
var ReadsOwnComments = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/reads-own-comments",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if isDeclaredWithABody(ruleContext, node) && len(comments.ForFile(ruleContext)) != 0 &&
					type_checking.HasCommentsInRange(ruleContext.SourceFile, node.Loc) {
					ruleContext.Note("guard-overlay/commented")
				}
			},
		}
	},
}

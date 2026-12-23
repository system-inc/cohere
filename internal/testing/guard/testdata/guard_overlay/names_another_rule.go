package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// NamesAnotherRule claims TypeReach Shapes and guards itself with a rule that reads imported text. It reads that rule's
// name and runs none of it, so the scan admits the claim.
var NamesAnotherRule = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/names-another-rule",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	Guards:           []string{ReadsImportedText.Name},
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if isDeclaredWithABody(ruleContext, node) {
					ruleContext.Note("guard-overlay/declaration-with-a-body")
				}
			},
		}
	},
}

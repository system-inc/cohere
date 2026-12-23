package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ReadsImportedText reaches the declarations the checker hands back for a name and reads the text of the files they sit
// in, so the TypeReach scan finds it reading imported text. On disk it claims nothing, which the scan admits; the
// TypeReach probe's overlay plants a Shapes claim, and the scan must see the claim.
var ReadsImportedText = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/reads-imported-text",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)
				if symbol == nil {
					return
				}
				for _, declaration := range symbol.Declarations() {
					if ast.GetSourceFileOfNode(declaration).Text() == "" {
						ruleContext.Note("guard-overlay/declaration-in-an-empty-file")
					}
				}
			},
		}
	},
}

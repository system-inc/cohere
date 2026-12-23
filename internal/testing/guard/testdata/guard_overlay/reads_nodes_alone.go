package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ReadsNodesAlone claims TypeReach Shapes and reads the kind of each declaration a name has, wherever it is, so the scan
// admits it with nothing to say. A probe's overlay puts another read in place of the kind, one that hands a rule another
// file's text by a road of its own, and the scan must refuse each.
var ReadsNodesAlone = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/reads-nodes-alone",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				symbol := ruleContext.TypeChecker.GetSymbolAtLocation(node)
				if symbol == nil {
					return
				}
				for _, declaration := range symbol.Declarations() {
					file := ast.GetSourceFileOfNode(declaration)
					words := declaration.Kind.String()
					if file != nil && words != "" {
						ruleContext.RecordNote("guard-overlay/words")
					}
				}
			},
		}
	},
}

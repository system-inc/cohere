package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ReadsOwnNodes claims TypeReach Shapes and reads the strings of its own file, so the scan admits it, and it reaches no
// other file. A probe's overlay reads another file off the disk in place of a string, and the scan must refuse each.
var ReadsOwnNodes = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/reads-own-nodes",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	ProgramReads:     rule.ReadsModuleResolution,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindStringLiteral: func(node *ast.Node) {
				words := node.Text()
				if words != "" {
					ruleContext.RecordNote("guard-overlay/words")
				}
			},
		}
	},
}

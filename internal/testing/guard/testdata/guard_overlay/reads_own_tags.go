package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/doc_tags"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ReadsOwnTags claims TypeReach Shapes and reads the doc tags of the file it judges, whose text every key it has holds,
// so the scan admits it. The probe's overlay hands the reader the file of another node, and the scan must refuse it.
var ReadsOwnTags = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/reads-own-tags",
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if isDeclaredWithABody(ruleContext, node) &&
					len(doc_tags.InFile(ruleContext.SourceFile, "exact")) != 0 {
					ruleContext.Note("guard-overlay/declaration-beside-a-tag")
				}
			},
		}
	},
}

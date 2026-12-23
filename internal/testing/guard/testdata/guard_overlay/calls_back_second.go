package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// CallsBackSecond enters the pair by the function that reads no text itself. See CallsBackFirst.
var CallsBackSecond = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/calls-back-second",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if isDeclaredWithABody(ruleContext, node) && climbs(node) {
					ruleContext.Note("guard-overlay/climbed")
				}
			},
		}
	},
}

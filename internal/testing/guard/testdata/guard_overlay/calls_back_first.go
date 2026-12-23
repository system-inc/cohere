package guard_overlay

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// CallsBackFirst and CallsBackSecond each enter one of two functions that call each other, and only one of the two reads
// a file's text itself. The scan must find the text from either, whichever rule it reads first.
var CallsBackFirst = rule.Rule[rule.NoOptions]{
	Name:             "guard-overlay/calls-back-first",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{
			ast.KindIdentifier: func(node *ast.Node) {
				if isDeclaredWithABody(ruleContext, node) && climbsReadingText(node) {
					ruleContext.Note("guard-overlay/climbed")
				}
			},
		}
	},
}

// climbsReadingText calls climbs before it reads the text, so climbs is met while this is half read.
func climbsReadingText(node *ast.Node) bool {
	return climbs(node.Parent) || ast.GetSourceFileOfNode(node).Text() == ""
}

// climbs reads no text itself, and climbsReadingText does for it.
func climbs(node *ast.Node) bool {
	return node != nil && climbsReadingText(node)
}

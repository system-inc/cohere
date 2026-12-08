package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// The aliases that point out of nexus and into the things built on top of it.
var outsideNexusAliases = []string{"@project", "@structure", "@base"}

// boundaryNoNexusOutsideImportText is the rule's message, whose wording lives in
// `policy/messages/boundary-no-nexus-outside-import.json`.
var boundaryNoNexusOutsideImportText = policy.MessageOf(
	"nexus/boundary-no-nexus-outside-import",
	"forbiddenOutsideImport",
)

func messageForbiddenOutsideImport() rule.Message {
	return rule.Message{
		Id:          "forbiddenOutsideImport",
		Description: boundaryNoNexusOutsideImportText.Render(nil),
	}
}

// BoundaryNoNexusOutsideImport keeps nexus self-contained.
//
//	valid (in libraries/nexus):   import { Thing } from './Thing'
//	invalid (in libraries/nexus): import { Thing } from '@structure/source/Thing'
//
// No fix, and there is no plausible one: the repair is either to move the imported code down into
// nexus or to invert the dependency, and neither is a text edit.
var BoundaryNoNexusOutsideImport = rule.Rule[rule.NoOptions]{
	Name: "nexus/boundary-no-nexus-outside-import",
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		// The whole rule is a question about where the file lives, so a file outside nexus declines
		// before a single node is visited. This is the cheapest a rule gets.
		if !isNexusSourceFile(ruleContext.SourceFile) {
			return nil
		}

		return imports.SourceVisitors(func(source string, node *ast.Node) {
			if isOutsideNexusAlias(source) {
				ruleContext.ReportNode(imports.SpecifierNode(node), messageForbiddenOutsideImport())
			}
		})
	},
}

// isNexusSourceFile reports whether a file is nexus's own, under a folder named `libraries/nexus`, where every
// project that carries nexus keeps it. The rules that hold nexus apart from the rest read a file this way:
// boundary-no-nexus-outside-import judges only nexus's files, and import-no-node-builtin never judges them.
func isNexusSourceFile(sourceFile *ast.SourceFile) bool {
	return strings.Contains(imports.NormalizedFileName(sourceFile), "/libraries/nexus/")
}

// isOutsideNexusAlias reports whether a specifier reaches out of nexus.
//
// The prefix has to end at a boundary. Matching the bare prefix would flag a package genuinely named
// "@projections", and a rule that fires on a name it never meant to claim is how rules get disabled.
func isOutsideNexusAlias(source string) bool {
	for _, alias := range outsideNexusAliases {
		if source == alias || strings.HasPrefix(source, alias+"/") {
			return true
		}
	}
	return false
}

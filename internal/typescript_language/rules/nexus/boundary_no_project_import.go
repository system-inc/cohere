package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// boundaryNoProjectImportText is the rule's message, whose wording lives in
// `policy/messages/typescript/boundary-no-project-import.json`.
var boundaryNoProjectImportText = policy.MessageOf("nexus/boundary-no-project-import", "forbiddenProjectImport")

func messageForbiddenProjectImport() rule.Message {
	return rule.Message{
		Id:          "forbiddenProjectImport",
		Description: boundaryNoProjectImportText.Render(nil),
	}
}

// BoundaryNoProjectImportOptions configures which library is guarded and what it may still read.
//
// Both fields are options rather than constants because base and structure each guard their own
// directory with their own whitelist, and this rule is meant to know about neither.
type BoundaryNoProjectImportOptions struct {
	// LibraryDirectory is the path fragment identifying the guarded library, matched against the
	// file's path from the project root. "/libraries/base/", say. Files outside it are never visited. Empty, the
	// whole project is the library, which is how a library judged from its own root is configured.
	LibraryDirectory string `json:"libraryDirectory"`

	// Allowed are the exact '@project/...' specifiers this library may import.
	Allowed []string `json:"allowed"`
}

// BoundaryNoProjectImport blocks '@project/*' imports inside a framework library.
//
//	valid:   import { thing } from '@structure/source/Thing'   (inside /libraries/base/)
//	valid:   import { Project } from '@project/Project' when named in Allowed
//	invalid: import { helper } from '@project/source/Helper'
//	invalid: const x = require('@project/source/Helper')
//
// A few project files exist precisely for the framework to read. Project is the usual one:
// the project answers questions the framework's own interface asks. Those are named in Allowed
// rather than reached through a runtime path read, which would dodge this rule while giving up
// types, refactoring, and go-to-definition.
//
// The whitelist match is exact, not a prefix. A prefix would let '@project/Project' admit
// '@project/ProjectSecret', so a whitelist entry would quietly widen over time as files
// were added beside the one that was actually approved.
//
// The rule has two forms. The consumer form names LibraryDirectory, for a project that carries a
// library inside it (cohere:system-inc/structure and base): files outside that directory are the
// project's own source, free to import from '@project', and are declined before any node is
// visited. The bare form names no directory, for a library checked from its own root: there every
// file is the library's, so every file is judged, and only Allowed passes.
var BoundaryNoProjectImport = rule.Rule[BoundaryNoProjectImportOptions]{
	Name: "nexus/boundary-no-project-import",
	// LibraryDirectory is matched against the file's path from the project root, which reads where the tsconfig
	// sits.
	ProgramReads: rule.ReadsCompilerOptions,
	Run: func(ruleContext rule.Context, options rule.Given[BoundaryNoProjectImportOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil {
			return nil
		}

		// Handed no options, the rule runs as the bare form with nothing allowed.
		// From the project root, never the absolute name: the library's folder above the root names only where the
		// checkout sits, and a project checked out under one had every file judged as the library's (#cqzwpnc).
		settings, _ := options.Read()
		if settings.LibraryDirectory != "" &&
			!strings.Contains(ruleContext.FilePathFromRoot(), settings.LibraryDirectory) {
			return nil
		}

		allowed := make(map[string]bool, len(settings.Allowed))
		for _, specifier := range settings.Allowed {
			allowed[specifier] = true
		}

		return imports.SourceVisitors(func(source string, node *ast.Node) {
			if isProjectAlias(source) && !allowed[source] {
				ruleContext.ReportNode(imports.SpecifierNode(node), messageForbiddenProjectImport())
			}
		})
	},
}

// isProjectAlias reports whether a specifier reaches through the '@project' alias.
//
// The prefix has to end at a boundary. A bare prefix test would flag an unrelated package named
// "@projector", and a boundary rule that fires on a name it never meant to claim teaches people to
// disable it.
func isProjectAlias(source string) bool {
	return source == "@project" || strings.HasPrefix(source, "@project/")
}

// Package library_names reads which modules of Nexus and Structure a finding names, and whether its project can import
// them. Whoever installs cohere has neither library, so a message, a fix or a suggestion that names one tells them to
// use a package they don't have. rule_testing asks it of every fixture of every rule.
//
// It sits here and not in rule_testing because it tests a finding's text, and the guard on absolute file names follows
// a file's name into every message a rule writes one in.
package library_names

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// libraryModule is one of either library's modules, by the name a file imports it as.
var libraryModule = regexp.MustCompile(`@(?:nexus|structure)/source/[\w./-]*\w`)

// libraryAlias is the start of either library's name as a tsconfig's `paths` writes it.
var libraryAlias = regexp.MustCompile(`"@(nexus|structure)/`)

// namedAnyway is each rule whose finding may name a module the fixture's project can't import, with why.
var namedAnyway = map[string]string{
	"nexus/import-require-path-alias": "it writes a file the import already reaches by the name the project's own " +
		"`paths` give it, whether or not a fixture holds that file",

	// These name a library in our own sets alone, and don't ask yet.
	"nexus/import-no-forbidden-source":           "it is in no set a project without Structure gets",
	"nexus/import-no-node-builtin":               "it asks for one of nexus's modules and names others",
	"structure/network-no-direct-fetch":          "it asks for one of Structure's modules and names nexus's Http too",
	"structure/react-element-no-anchor":          "it is in no set a project without Structure gets",
	"structure/react-element-no-horizontal-rule": "it is in no set a project without Structure gets",
	"structure/storage-no-direct-local-storage":  "it is in no set a project without Structure gets",
}

// OutOfReach is a sentence for each library module diagnostics name that program can't import, in order. A module the
// file itself names is no news to whoever wrote it, so a finding may repeat it. A nil program can import neither
// library.
func OutOfReach(program rule.Program, sourceFile *ast.SourceFile, diagnostics []rule.Diagnostic) []string {
	var complaints []string
	for _, diagnostic := range diagnostics {
		if namedAnyway[diagnostic.RuleName] != "" {
			continue
		}
		for _, module := range Named(diagnostic) {
			if strings.Contains(sourceFile.Text(), module) || mapped_module.CanImport(program, module) {
				continue
			}
			complaints = append(complaints, fmt.Sprintf("%s (%s) names %s in a project that can't import it; say the "+
				"plain way there, or report nothing (mapped_module.CanImport)", diagnostic.RuleName,
				diagnostic.Message.Id, module))
		}
	}
	return complaints
}

// Named is each library module a finding's message, fixes or suggestions name, once each, in order.
func Named(diagnostic rule.Diagnostic) []string {
	texts := []string{diagnostic.Message.Description}
	for _, fix := range diagnostic.Fixes {
		texts = append(texts, fix.Text)
	}
	for _, suggestion := range diagnostic.Suggestions {
		texts = append(texts, suggestion.Message.Description)
		for _, fix := range suggestion.Fixes {
			texts = append(texts, fix.Text)
		}
	}
	var named []string
	for _, text := range texts {
		// Most findings name neither, so the pattern is run on none of them.
		if !strings.Contains(text, "@nexus/") && !strings.Contains(text, "@structure/") {
			continue
		}
		for _, module := range libraryModule.FindAllString(text, -1) {
			if !slices.Contains(named, module) {
				named = append(named, module)
			}
		}
	}
	return named
}

// WithoutEither is a tsconfig's text with neither library's alias in its `paths`, so its project can import neither.
func WithoutEither(configuration string) string {
	return libraryAlias.ReplaceAllString(configuration, `"@absent-$1/`)
}

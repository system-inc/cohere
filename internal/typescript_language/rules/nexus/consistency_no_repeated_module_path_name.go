package nexus

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/policy"
)

// consistencyNoRepeatedModulePathNameText is the rule's message, whose wording lives in
// `policy/messages/typescript/consistency-no-repeated-module-path-name.json`.
var consistencyNoRepeatedModulePathNameText = policy.MessageOf(
	"nexus/consistency-no-repeated-module-path-name",
	"repeatedModulePathName",
)

// defaultDomainRootNames are the folder names a domain root goes by when the config names none: Structure's and
// nexus's `source`, and an application's `modules`. The census of 2026-12-09 read a large project, Structure and nexus
// with these two alone (#f7hk2gy).
var defaultDomainRootNames = []string{"source", "modules"}

// modulePathNameSeparators removes the hyphens and underscores from a folder's or a file stem's name, so
// `standard-streams` and `standard_streams` read as the one name `StandardStreams` spells (foldedModulePathName).
var modulePathNameSeparators = strings.NewReplacer("-", "", "_", "")

// ConsistencyNoRepeatedModulePathNameOptions names the folders a domain root goes by. It is decoded at the project
// root the run discovered (decodeConsistencyNoRepeatedModulePathNameOptions), which is never written in a config.
type ConsistencyNoRepeatedModulePathNameOptions struct {
	// DomainRootNames are the folder names a domain root goes by, defaultDomainRootNames when the config names none.
	DomainRootNames []string `json:"domainRootNames"`

	// ProjectRoot is the project's absolute root, spelled as tspath spells a file name, so only the files inside the
	// project are judged, and none under a folder of someone else's.
	ProjectRoot string `json:"-"`
}

// decodeConsistencyNoRepeatedModulePathNameOptions reads the root names, defaultDomainRootNames for a bare severity
// or a config that writes none, and takes the project root from the run.
//
// An empty list is refused rather than read as no roots, since a rule with no root judges no file and that silence
// reads the same as a tree with nothing to report. With no project root known it fails, and the config layer then
// runs the rule unconfigured, which judges nothing, as decodeProjectRootOptions does.
func decodeConsistencyNoRepeatedModulePathNameOptions(
	raw []byte,
	base rule.OptionsBase,
) (ConsistencyNoRepeatedModulePathNameOptions, error) {
	var settings ConsistencyNoRepeatedModulePathNameOptions
	if len(raw) > 0 {
		decoded, decodeOptionsError := rule.DecodeOptionsInto[ConsistencyNoRepeatedModulePathNameOptions]()(raw)
		if decodeOptionsError != nil {
			return ConsistencyNoRepeatedModulePathNameOptions{}, decodeOptionsError
		}
		settings = decoded
	}
	switch {
	case settings.DomainRootNames == nil:
		settings.DomainRootNames = defaultDomainRootNames
	case len(settings.DomainRootNames) == 0:
		return ConsistencyNoRepeatedModulePathNameOptions{}, fmt.Errorf(
			"domainRootNames is empty, so no file would sit under a domain root and the rule would report " +
				"nothing. Name the folders a domain root goes by, or leave the option out for `source` and `modules`",
		)
	}
	for _, name := range settings.DomainRootNames {
		if name == "" || strings.Contains(name, "/") {
			return ConsistencyNoRepeatedModulePathNameOptions{}, fmt.Errorf(
				"domainRootNames holds %q, which is no folder's name. Name each root by its folder alone, "+
					"such as \"source\"",
				name,
			)
		}
	}
	if base.ProjectRoot == "" {
		return ConsistencyNoRepeatedModulePathNameOptions{}, fmt.Errorf(
			"no project root is known, so no folder inside the project could be told from one above it",
		)
	}
	settings.ProjectRoot = tspath.NormalizePath(base.ProjectRoot)
	return settings, nil
}

// ConsistencyNoRepeatedModulePathName reports a module whose file is named for its own folder, so the path a caller
// imports says one name twice: `serialization/json/Json.ts` is imported as `serialization/json/Json`, and asks to
// move up to `serialization/Json.ts` (#f7hk2gy). A module sits in its domain's folder. A lowercase folder beside it
// named for it, `system/machine/` beside `system/Machine.ts`, holds only what the module is made of, the files no
// caller imports.
//
// The names are compared with their hyphens, underscores and case removed (foldedModulePathName), so
// `system/standard-streams/StandardStreams.ts`, `system/standard_streams/StandardStreams.ts` and
// `utilities/next/Next.ts` are each reported. The file's name is read up to its first dot, as
// nexus/consistency-require-pascal-case-file-name reads its stem.
//
// A domain is the first folder under a domain root, and a domain root is the nearest folder above the file whose
// name is one of DomainRootNames, `source` or `modules` by default. A domain may hold a module of its own name, since
// the domain is the first word of every path in it: `source/environment/Environment.ts` passes, as does
// `modules/catalog/Catalog.ts`, while `modules/shop/systems/shelves/Shelves.ts` is reported. A file directly in a
// domain root passes for the same reason, the root being the first word of every path in it.
//
// Only a production module is judged: the files the other file-name rules judge (typeScriptFileNameWords), written in
// TypeScript, under a domain root, and none of test material (test_material.IsTestMaterial), a test, a
// scenes file or a file inside a `tests` folder, nor a declaration file, since no caller imports those by a path a
// person chose.
//
// The rule decides on the path before any node is visited, and reports once, at the file's start. No fix: moving a
// module moves every import of it, which is a change for its author.
var ConsistencyNoRepeatedModulePathName = rule.Rule[ConsistencyNoRepeatedModulePathNameOptions]{
	Name:       "nexus/consistency-no-repeated-module-path-name",
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,
	// Whether the file is test material reads its path from the project root and the `tests` folders Next serves as
	// routes, both the program's compiler options (test_material.IsTestMaterial).
	ProgramReads: rule.ReadsCompilerOptions,
	Run: func(
		ruleContext rule.Context,
		options rule.Given[ConsistencyNoRepeatedModulePathNameOptions],
	) rule.Listeners {
		if ruleContext.SourceFile == nil || ruleContext.SourceFile.IsDeclarationFile {
			return nil
		}
		settings, configured := options.Read()
		if !configured {
			// No root was handed in, so a folder of someone else's inside the project cannot be told from the
			// checkout's own folders, as the file-name rules decline then too.
			return nil
		}
		// Test material is no production module, read before the path, since it reads the program's routes.
		if test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			return nil
		}
		values, repeated := repeatedModulePathName(settings, ruleContext.SourceFile.FileName().AsString())
		if !repeated {
			// Declining costs one walk of the path. Listening would cost a walk of the whole file to learn the
			// same thing.
			return nil
		}
		return rule.Listeners{
			ast.KindSourceFile: func(node *ast.Node) {
				ruleContext.ReportRange(node.Loc.WithEnd(node.Loc.Pos()), rule.Message{
					Id:          consistencyNoRepeatedModulePathNameText.Id,
					Description: consistencyNoRepeatedModulePathNameText.Render(values),
				})
			},
		}
	},
}

// repeatedModulePathName is the message's values for a production module named for its own folder below a domain,
// and false for every file the rule leaves alone (ConsistencyNoRepeatedModulePathName names each). The values name
// the module's path from the folder above its own, the path it moves up to, and its own folder.
func repeatedModulePathName(
	settings ConsistencyNoRepeatedModulePathNameOptions,
	filePath string,
) (map[string]string, bool) {
	fileName, _, judged := typeScriptFileNameWords(settings.ProjectRoot, filePath)
	if !judged || !slices.Contains(pascalCaseFileExtensions, path.Ext(fileName)) {
		return nil, false
	}
	folders, _ := foldersInProject(settings.ProjectRoot, filePath)
	rootIndex := -1
	for index := len(folders) - 1; index >= 0; index-- {
		if slices.Contains(settings.DomainRootNames, folders[index]) {
			rootIndex = index
			break
		}
	}
	// The file's own folder is judged only below a domain, two or more folders under the root: the root and the
	// domain are each the first word of every path in them.
	folderIndex := len(folders) - 1
	if rootIndex < 0 || folderIndex < rootIndex+2 {
		return nil, false
	}
	stem, _, _ := strings.Cut(fileName, ".")
	if foldedModulePathName(stem) != foldedModulePathName(folders[folderIndex]) {
		return nil, false
	}
	parentPath := folders[folderIndex-1]
	return map[string]string{
		"modulePath":  parentPath + "/" + folders[folderIndex] + "/" + fileName,
		"replacement": parentPath + "/" + fileName,
		"folder":      folders[folderIndex],
	}, true
}

// foldedModulePathName is a folder's or a file stem's name with its hyphens and underscores removed and its letters
// lowercased (modulePathNameSeparators).
func foldedModulePathName(name string) string {
	return strings.ToLower(modulePathNameSeparators.Replace(name))
}

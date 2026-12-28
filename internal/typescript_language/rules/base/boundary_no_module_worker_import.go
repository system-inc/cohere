package base

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// baseWorkerRuntimeModules are the names of the module a Base project is recognized by: the class every worker of a
// Base project runs through, reached by Base's own `@base/*` alias, where Base keeps it and where a Base with a
// foundation folder does. A project whose `paths` reach no file at either has no Base workers for a module to import
// from.
var baseWorkerRuntimeModules = []string{
	"@base/source/worker/BaseWorkerRuntime",
	"@base/source/foundation/base/BaseWorkerRuntime",
}

// boundaryNoModuleWorkerImportMessage is the rule's one message, whose wording lives in
// `policy/messages/typescript/boundary-no-module-worker-import.json`.
var boundaryNoModuleWorkerImportMessage = policy.MessageOf(
	"base/boundary-no-module-worker-import",
	"moduleImportsWorker",
)

// BaseFoldersOptions is never written in a config: its decoder refuses any option. It carries the folders the run
// read from the project's package.json, the one place the rule learns them.
type BaseFoldersOptions struct {
	// ProjectDirectory is the directory of the project's settings file, absolute and slash separated, which a message
	// names files from.
	ProjectDirectory string `json:"-"`

	// ModulesFolder is the project's modules folder, absolute and slash separated (rule.OptionsBase.BaseModulesFolder).
	ModulesFolder string `json:"-"`

	// WorkersFolder is the project's workers folder, absolute and slash separated (rule.OptionsBase.BaseWorkersFolder).
	WorkersFolder string `json:"-"`
}

// decodeBaseFoldersOptions takes the project's folders from the run, for a bare severity, and refuses any option
// element. A run that read no folders decodes to none, and the rule then judges nothing.
func decodeBaseFoldersOptions(raw []byte, base rule.OptionsBase) (BaseFoldersOptions, error) {
	if len(raw) > 0 {
		return BaseFoldersOptions{}, fmt.Errorf(
			"the rule takes no options, and the config gives it %s, which it would never read. "+
				"The modules folder is Base's source/modules and the workers folder is package.json's "+
				"base.workersFolder, so remove the options or write the bare severity",
			raw,
		)
	}
	projectDirectory := base.ConfigurationDirectory
	if projectDirectory == "" {
		projectDirectory = base.ProjectRoot
	}
	return BaseFoldersOptions{
		ProjectDirectory: strings.TrimSuffix(strings.ReplaceAll(projectDirectory, `\`, "/"), "/"),
		ModulesFolder:    strings.TrimSuffix(strings.ReplaceAll(base.BaseModulesFolder, `\`, "/"), "/"),
		WorkersFolder:    strings.TrimSuffix(strings.ReplaceAll(base.BaseWorkersFolder, `\`, "/"), "/"),
	}, nil
}

// baseFoldersNest says whether one folder holds the other, or they are one folder: then no file is a module importing
// from outside the modules into the workers, and the rule has no boundary to judge. Base's own fallback when a project
// has no `workers` folder is the project's root, which holds the modules folder, and a package.json naming `.` says
// the same.
func baseFoldersNest(modulesFolder string, workersFolder string) bool {
	return modulesFolder == workersFolder || strings.HasPrefix(modulesFolder, workersFolder+"/") ||
		strings.HasPrefix(workersFolder, modulesFolder+"/")
}

// BoundaryNoModuleWorkerImport reports an import from a Base project's modules folder into its workers folder that
// wrangler's bundle keeps.
//
//	invalid: import { ApiWorker } from '@project/workers/api/ApiWorker';        (in source/modules/commerce/...)
//	invalid: import { WorkerRegistries } from '@project/workers/WorkerRegistries';
//	valid:   import type { OrderEmailProperties } from '@project/workers/email/...';
//	valid:   import { ApiWorker } from '@project/workers/api/ApiWorker';        (in a test)
//
// # Why
//
// A module is registered by the workers that want it, and names none of them. An import from a worker drags that
// worker's whole graph into the bundle of every other worker that registers the module. Shared code belongs in a
// module, or is handed in.
//
// # Which folders
//
// The modules folder is Base's `source/modules`, and the workers folder is package.json's `base.workersFolder`, else
// `workers`, each from the project's settings file's directory, as Base reads them (settings_file.ReadBaseFolders).
// The workers folder, not each worker's own directory, is the boundary: it holds WorkerRegistries.ts, which names
// every worker. When the two folders nest, Base's fallback to the project root among them, the rule judges nothing.
//
// # Which imports
//
// Only an import the bundle keeps, as wrangler's esbuild decides it (imports.EsbuildKeeps): a value import, a
// side-effect import, a re-export not written `type`, and `import()`. An `import type`, an `export type`, and an
// import whose bindings are used only as types are erased from the bundle and drag nothing. Test material, a
// test, a scenes file or a file in a `tests` folder (test_material.IsTestMaterial), is in no worker's bundle, so it is
// never judged.
//
// # Which programs
//
// Only a Base program: one whose `paths` reach Base's worker runtime (baseWorkerRuntimeModules). The rule's program
// fingerprint holds that module's files and both folders, so an edit to package.json's workers folder judges every
// file again.
var BoundaryNoModuleWorkerImport = rule.Rule[BaseFoldersOptions]{
	Name: "base/boundary-no-module-worker-import",

	// Not for types: the binder's scopes, which come with the checked program, say which imports are used as values.
	NeedsTypeChecker: true,
	TypeReach:        rule.TypeReachShapes,

	// Where this file's imports resolve, and whether the program's `paths` reach Base's worker runtime, a compiler
	// option and a file the program holds.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: boundaryNoModuleWorkerImportFingerprint,

	// A program that isn't Base's, a file outside the modules folder, and test material are declined.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[BaseFoldersOptions]) rule.Listeners {
		settings, configured := options.Read()
		if !configured || settings.ModulesFolder == "" || settings.WorkersFolder == "" ||
			ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		fileName := ruleContext.SourceFile.FileName().AsString()
		if !strings.HasPrefix(fileName, settings.ModulesFolder+"/") ||
			test_material.IsTestMaterial(
				ruleContext.SourceFile.FileName().AsString(),
				ruleContext.FilePathFromRoot(),
				ruleContext.TestsRoutes(),
			) ||
			baseFoldersNest(settings.ModulesFolder, settings.WorkersFolder) {
			return nil
		}
		if !slices.ContainsFunc(baseWorkerRuntimeModules, func(module string) bool {
			return mapped_module.ProgramHas(ruleContext.Program, module)
		}) {
			return nil
		}
		if !ruleContext.SourceFile.IsBound() {
			// Unbound, every import would read as used as a value, and a type-only import would be reported.
			ruleContext.Skip("the file is not bound, so which imports are used as values is unknown")
			return nil
		}
		verbatimModuleSyntax := ruleContext.Program.Options().VerbatimModuleSyntax.IsTrue()
		// The names the file uses as values, read on the first import that asks, so a file walks its tree once.
		var valueUses map[string]bool
		valueUsesOfFile := func() map[string]bool {
			if valueUses == nil {
				valueUses = imports.ValueUsedImports(ruleContext.SourceFile)
			}
			return valueUses
		}
		check := func(specifier *ast.Node) {
			if specifier == nil || specifier.Kind != ast.KindStringLiteral ||
				!imports.EsbuildKeeps(ruleContext.SourceFile, specifier, verbatimModuleSyntax, valueUsesOfFile) {
				return
			}
			resolved := ruleContext.Program.ResolveModule(ruleContext.SourceFile, specifier)
			if !resolved.IsResolved() || resolved.IsExternalLibraryImport {
				return
			}
			target := strings.ReplaceAll(resolved.ResolvedFileName, `\`, "/")
			if !strings.HasPrefix(target, settings.WorkersFolder+"/") {
				return
			}
			ruleContext.ReportNode(specifier, rule.Message{
				Id: boundaryNoModuleWorkerImportMessage.Id,
				Description: boundaryNoModuleWorkerImportMessage.Render(map[string]string{
					"file":          projectRelative(settings.ProjectDirectory, target),
					"workersFolder": projectRelative(settings.ProjectDirectory, settings.WorkersFolder),
				}),
			})
		}
		return rule.Listeners{
			ast.KindImportDeclaration: func(node *ast.Node) {
				check(node.AsImportDeclaration().ModuleSpecifier)
			},
			ast.KindExportDeclaration: func(node *ast.Node) {
				check(node.AsExportDeclaration().ModuleSpecifier)
			},
			ast.KindCallExpression: func(node *ast.Node) {
				call := node.AsCallExpression()
				if !ast.IsImportCall(node) || call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
					return
				}
				check(call.Arguments.Nodes[0])
			},
		}
	},
}

// projectRelative is path from the project's directory, or path itself when it lies outside it.
func projectRelative(projectDirectory string, path string) string {
	if relative, inside := strings.CutPrefix(path, projectDirectory+"/"); inside && projectDirectory != "" {
		return relative
	}
	return path
}

// boundaryNoModuleWorkerImportFingerprint is the rule's program fingerprint: the files Base's worker runtime maps to,
// which decide whether the program is Base's, and both folders, which decide which files and imports are judged.
func boundaryNoModuleWorkerImportFingerprint(
	program rule.Program,
	options rule.Given[BaseFoldersOptions],
) [sha256.Size]byte {
	runtime := mapped_module.FilesFingerprint(program, baseWorkerRuntimeModules)
	hash := sha256.New()
	hash.Write(runtime[:])
	if settings, configured := options.Read(); configured {
		hash.Write([]byte("modules\x00" + rule.FingerprintPath(program, settings.ModulesFolder) + "\x00"))
		hash.Write([]byte("workers\x00" + rule.FingerprintPath(program, settings.WorkersFolder) + "\x00"))
	}
	var combined [sha256.Size]byte
	copy(combined[:], hash.Sum(nil))
	return combined
}

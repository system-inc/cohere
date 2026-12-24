package nexus

import (
	"crypto/sha256"
	"maps"
	"slices"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/source_name"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// nodeWrappingNexusModule is the module that says a program's nexus wraps Node: its File, where nexus wraps Node's
// file system. A nexus that predates it wraps none of Node, so a program without it has nothing to use instead.
const nodeWrappingNexusModule = "@nexus/source/file-system/File"

// importNoNodeBuiltinGeneralId is the message for a built-in nexus has no one module in place of.
const importNoNodeBuiltinGeneralId = "nodeBuiltinImport"

// importNoNodeBuiltinReplacementIds are the built-ins nexus has a direct replacement for, by the message that names
// it, each in its bare spelling.
var importNoNodeBuiltinReplacementIds = map[string]string{
	"fs":            "fileSystemImport",
	"fs/promises":   "fileSystemImport",
	"path":          "pathImport",
	"path/posix":    "pathImport",
	"child_process": "childProcessImport",
	"perf_hooks":    "performanceImport",
	"os":            "operatingSystemImport",
	"crypto":        "cryptographyImport",
}

// importNoNodeBuiltinModules are nexus's modules each of those messages names. A nexus that lacks one gets the general
// message, since it has none in the built-in's place yet.
var importNoNodeBuiltinModules = map[string][]string{
	"fileSystemImport":      {nodeWrappingNexusModule, "@nexus/source/file-system/Directory"},
	"pathImport":            {"@nexus/source/file-system/Path"},
	"childProcessImport":    {"@nexus/source/system/Program"},
	"performanceImport":     {clockCapabilityModule},
	"operatingSystemImport": {"@nexus/source/system/Machine", "@nexus/source/file-system/Directory"},
	"cryptographyImport":    {"@nexus/source/encoding/Hash"},
}

// importNoNodeBuiltinTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/import-no-node-builtin.json`.
var importNoNodeBuiltinTexts = func() map[string]policy.MessageHandle {
	texts := map[string]policy.MessageHandle{}
	for _, id := range []string{
		importNoNodeBuiltinGeneralId,
		"fileSystemImport",
		"pathImport",
		"childProcessImport",
		"performanceImport",
		"operatingSystemImport",
		"cryptographyImport",
	} {
		texts[id] = policy.MessageOf("nexus/import-no-node-builtin", id)
	}
	return texts
}()

// ImportNoNodeBuiltin reports a Node built-in imported outside nexus, in a project whose nexus wraps Node. nexus is
// our standard library: it wraps every Node built-in, so the rest of the code reaches Node through nexus and
// runs wherever nexus does, and an import that nexus can't yet replace carries a reasoned
// `cohere-disable-next-line`, which the unused-disable check takes out once the import goes.
//
//	invalid: import * as NodeFileSystem from 'node:fs';
//	invalid: import { type Stats } from 'fs';
//	invalid: export { join } from 'node:path';
//	invalid: import NodeOs = require('node:os');
//	invalid: const NodeFileSystem = await import('node:fs');
//	invalid: const NodePath = require('path');
//	invalid: const NodeOs = process.getBuiltinModule('node:os');
//	valid:   import { File } from '@nexus/source/file-system/File';
//	valid:   import type * as NodeHttp from 'node:http';
//	valid:   type FileSystem = typeof import('node:fs');
//	valid:   const name = 'node:fs';
//
// # Which specifiers
//
// A string-literal specifier that is a built-in as import-require-node-namespace reads one under everyNodeImport
// (isNodeBuiltin): any `node:` specifier, or a bare name Node also loads without the prefix (`fs`, `path`,
// `fs/promises`). A bare `fsevents`, `buffer/` or `./fs` is a package or a file, not Node. The specifier is read in
// every form that loads a module: a static import, `export ... from`, `import x = require(...)`, a dynamic
// `import(...)`, `require(...)` and `process.getBuiltinModule(...)`. A string anywhere else, a test's data or a
// message that names a module, is never a specifier, so it is never read.
//
// A type-only form is never reported, since it emits nothing and so carries no Node dependency: `import type`,
// `import type x = require(...)`, `export type ... from`, and an import type, `typeof import(...)` or
// `import(...).Stats`. A third-party API typed by Node's own types (ws takes Node's request and socket) can only be
// typed that way. An import whose every name carries an inline `type`, `import { type Stats } from 'node:fs'`, is
// still reported: under `verbatimModuleSyntax` it compiles to `import {} from 'node:fs'`, which loads the module, and
// typescript-eslint's no-import-type-side-effects already asks for the `type` to move to the top, where this rule
// leaves it.
//
// The finding names nexus's replacement where there is one module in its place: File and Directory for `fs` and
// `fs/promises`, Path for `path` and `path/posix`, Program for `child_process`, Clock for `perf_hooks`
// (Clock.elapsedInMilliseconds for `performance.now()`), Machine and Directory.createTemporary for `os`, and Hash
// for `crypto`'s hashes (Hash.digest, or its asynchronous twin where Web Crypto runs). Any other built-in gets the
// general message, and so does one whose replacement the program's nexus lacks (mapped_module.CanImport).
//
// # Which programs
//
// Only a program whose nexus wraps Node: one whose `paths` map `@nexus/source/file-system/File` to a file in the
// program, read through mapped_module.ProgramHas. A project with no nexus, or whose nexus predates it, has nothing to
// use instead, and isn't judged. That read is of the program, so the files the module's name maps to, and which of the
// modules the messages name the program can import, are the rule's program fingerprint: the run after a project gains
// one judges every file again.
//
// Nexus's own source is never judged (source_name.IsNexusFile), since nexus is where Node is wrapped and so imports it.
//
// Nor is a file Next loads its configuration through, next.config at the project root and every file it loads by a
// relative specifier, transitively (isInNextConfigurationClosure). Next loads it before the program's path aliases
// resolve (Next issue 74140), so nexus can't be reached there, and a built-in is the only way it has to reach Node. The
// closure is read from the program, so its members' paths join the program fingerprint.
//
// # No fix
//
// nexus's modules answer a failure as a value where Node's functions throw it, so their API is not Node's, and a
// specifier rewritten to one would leave every binding naming a function that isn't there.
var ImportNoNodeBuiltin = rule.Rule[rule.NoOptions]{
	Name: "nexus/import-no-node-builtin",

	// Whether the program's nexus wraps Node is where its `paths` map the module's name, a compiler option, and
	// whether a file sits there, a read of the program's other files. Whether the file is one next.config loads is
	// where next.config's imports resolve, this file's own when it is next.config.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: importNoNodeBuiltinFingerprint,
	TypeReach:          rule.TypeReachShapes,

	// Nexus's own source is declined by its path.
	NoListener: rule.NoListenerDeclinesIrrelevantFiles,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.SourceFile == nil || source_name.IsNexusFile(ruleContext.FilePathFromRoot()) {
			return nil
		}
		// Whether the program's nexus wraps Node, and whether next.config loads this file, each read once and only
		// for a file that names a built-in, since most files import none.
		programWrapsNode, programRead := false, false
		loadedByConfiguration, configurationRead := false, false
		report := func(specifier *ast.Node) {
			if specifier == nil || !ast.IsStringLiteralLike(specifier) || !isNodeBuiltin(specifier.Text(), true) {
				return
			}
			if !programRead {
				programWrapsNode = mapped_module.ProgramHas(ruleContext.Program, nodeWrappingNexusModule)
				programRead = true
			}
			if !programWrapsNode {
				return
			}
			if !configurationRead {
				loadedByConfiguration, configurationRead = isInNextConfigurationClosure(
					ruleContext.Program,
					ruleContext.SourceFile,
				), true
			}
			if loadedByConfiguration {
				return
			}
			id, hasReplacement := importNoNodeBuiltinReplacementIds[bareModuleName(specifier.Text())]
			if !hasReplacement || slices.ContainsFunc(importNoNodeBuiltinModules[id], func(module string) bool {
				return !mapped_module.CanImport(ruleContext.Program, module)
			}) {
				id = importNoNodeBuiltinGeneralId
			}
			ruleContext.ReportNode(specifier, rule.Message{
				Id:          id,
				Description: importNoNodeBuiltinTexts[id].Render(map[string]string{"module": specifier.Text()}),
			})
		}

		return rule.Listeners{
			// A static import. `import type` emits nothing, so it is left.
			ast.KindImportDeclaration: func(node *ast.Node) {
				if ast.IsExclusivelyTypeOnlyImportOrExport(node) {
					return
				}
				report(node.AsImportDeclaration().ModuleSpecifier)
			},
			// `export ... from`, which loads the module as an import does. An export with no `from` has no
			// specifier, and `export type ... from` emits nothing.
			ast.KindExportDeclaration: func(node *ast.Node) {
				if ast.IsExclusivelyTypeOnlyImportOrExport(node) {
					return
				}
				report(node.AsExportDeclaration().ModuleSpecifier)
			},
			// `import x = require('...')`, unless written `import type x = require('...')`, which emits nothing.
			// The other form, `import x = Namespace.Member`, names no module.
			ast.KindImportEqualsDeclaration: func(node *ast.Node) {
				if node.IsTypeOnly() {
					return
				}
				moduleReference := node.AsImportEqualsDeclaration().ModuleReference
				if moduleReference == nil || moduleReference.Kind != ast.KindExternalModuleReference {
					return
				}
				report(moduleReference.AsExternalModuleReference().Expression)
			},
			// A dynamic `import(...)`, `require(...)` and `process.getBuiltinModule(...)`.
			ast.KindCallExpression: func(node *ast.Node) {
				if _, isImport := imports.CallExpressionSource(node); isImport || isGetBuiltinModuleCall(node) {
					report(imports.SpecifierNode(node))
				}
			},
		}
	},
}

// isGetBuiltinModuleCall says whether a call is `process.getBuiltinModule(...)`, which loads a built-in by its name
// as `require` does, with at least one argument.
func isGetBuiltinModuleCall(node *ast.Node) bool {
	call := node.AsCallExpression()
	if call.Arguments == nil || len(call.Arguments.Nodes) == 0 {
		return false
	}
	callee := ast.SkipParentheses(call.Expression)
	if callee.Kind != ast.KindPropertyAccessExpression {
		return false
	}
	receiver := ast.SkipParentheses(callee.Expression())
	return callee.Name().Text() == "getBuiltinModule" && receiver.Kind == ast.KindIdentifier &&
		receiver.Text() == "process"
}

// importNoNodeBuiltinFingerprint is the rule's program fingerprint: the path of each file nexus's File maps to and of
// each file next.config loads, and which of the modules a message names the program can import.
func importNoNodeBuiltinFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	var named []string
	for _, id := range slices.Sorted(maps.Keys(importNoNodeBuiltinModules)) {
		named = append(named, importNoNodeBuiltinModules[id]...)
	}
	wrapping := mapped_module.FilesFingerprint(program, []string{nodeWrappingNexusModule})
	importable := mapped_module.CanImportFingerprint(program, named)
	return nextConfigurationClosureFingerprint(program, sha256.Sum256(append(wrapping[:], importable[:]...)))
}

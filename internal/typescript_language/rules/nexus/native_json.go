package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/ecmascript/imports"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// Raw JSON's home: the one small file of nexus that calls the platform's `JSON`, for `Json` to be built on and for the
// few files that can't import `Json`. Two kinds can't: a file `Json` itself loads, which would import in a circle, and
// a file Node loads before the loader that resolves our aliases, since `Json` is reached by one.
//
// nexus/correctness-no-raw-json judges who imports the home, and nexus/import-require-path-alias lets a file of the
// second kind reach it by a relative path of any depth. Both ask importsValueThroughAlias, so one never asks for an
// import the other refuses.

// nativeJsonModule is raw JSON's home as every file imports it.
const nativeJsonModule = "@nexus/source/serialization/NativeJson"

// nativeJsonPaths are where the program's `paths` map the home, each without an extension, and none when they don't.
// A caller declares ReadsCompilerOptions.
func nativeJsonPaths(program rule.Program) []string {
	return mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), nativeJsonModule)
}

// importsNativeJson says whether a specifier of file resolved to the home, which modulePaths, from nativeJsonPaths,
// say where to find. It goes by the file the compiler reached, so `./NativeJson` and `./NativeJson.ts` are the same
// import, and a project's own file of that name is another. A home the program doesn't have resolves to nothing. A
// caller declares ReadsCompilerOptions and ReadsModuleResolution.
func importsNativeJson(program rule.Program, file *ast.SourceFile, modulePaths []string, specifier *ast.Node) bool {
	if len(modulePaths) == 0 {
		return false
	}
	resolved := program.ResolveModule(file, specifier)
	return resolved.IsResolved() &&
		mapped_module.IsFile(modulePaths, program.UseCaseSensitiveFileNames(), resolved.ResolvedFileName)
}

// importsValueThroughAlias says whether file loads a module through one of the program's aliases before it runs, which
// is proof the loader that resolves aliases is already there, so the file could import `Json` the same way. An
// `import('@nexus/...')` is no such proof, since a file that starts the loader can write one to run afterwards. A
// caller declares ReadsCompilerOptions and ReadsModuleResolution.
func importsValueThroughAlias(program rule.Program, file *ast.SourceFile) bool {
	for _, specifier := range file.Imports() {
		if loadsBeforeItsFile(specifier) && isThroughAlias(program, file, specifier) {
			return true
		}
	}
	return false
}

// loadsBeforeItsFile says whether a specifier among a file's imports loads its module before the file runs: an import
// or a re-export not written `import type` or `export type`, or an `import x = require(...)`. Node resolves each before
// the file's first line. One whose names are all written `type`, `import { type A } from`, is among them, since Node
// strips the names and loads the module all the same.
func loadsBeforeItsFile(specifier *ast.Node) bool {
	return specifier != nil && ast.IsStringLiteralLike(specifier) && imports.SpecifierLoads(specifier) &&
		specifier.Parent.Kind != ast.KindCallExpression
}

// isThroughAlias says whether the compiler reached a specifier's module through a key of the program's `paths`: a key
// matches the specifier, and the module sits where that key maps it, as the file itself or inside a mapped folder. A
// package is not, though a key as wide as `*` matches its name, since Node finds it without our loader.
func isThroughAlias(program rule.Program, file *ast.SourceFile, specifier *ast.Node) bool {
	if tspath.IsExternalModuleNameRelative(specifier.Text()) {
		return false
	}
	mappedPaths := mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), specifier.Text())
	if len(mappedPaths) == 0 {
		return false
	}
	resolved := program.ResolveModule(file, specifier)
	if !resolved.IsResolved() {
		return false
	}
	return slices.ContainsFunc(mappedPaths, func(mappedPath string) bool {
		// What follows the mapped path is the file's extension, or the rest of its path inside a mapped folder.
		rest, isUnder := strings.CutPrefix(resolved.ResolvedFileName, tspath.RemoveFileExtension(mappedPath))
		return isUnder && (rest == "" || rest[0] == '.' || rest[0] == '/')
	})
}

// loadedBefore are roots and every file they load before they run, each followed the same way (loadsBeforeItsFile). A
// file among them that imported a root would go round in a circle. A package is not entered. A caller declares
// ReadsOtherFiles and ReadsModuleResolution, and keeps the roots' import closure in its program fingerprint, which
// holds how each file writes its imports and where they resolve.
func loadedBefore(program rule.Program, roots []*ast.SourceFile) map[*ast.SourceFile]bool {
	loaded := make(map[*ast.SourceFile]bool, len(roots))
	queue := slices.Clone(roots)
	for len(queue) > 0 {
		file := queue[0]
		queue = queue[1:]
		if loaded[file] {
			continue
		}
		loaded[file] = true
		for _, specifier := range file.Imports() {
			if !loadsBeforeItsFile(specifier) {
				continue
			}
			resolved := program.ResolveModule(file, specifier)
			if !resolved.IsResolved() || resolved.IsExternalLibraryImport {
				continue
			}
			if target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName); target != nil {
				queue = append(queue, target)
			}
		}
	}
	return loaded
}

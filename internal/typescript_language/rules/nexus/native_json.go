package nexus

import (
	"crypto/sha256"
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

// hasNativeJson says whether the program has a file where modulePaths, from nativeJsonPaths, say the home is. A caller
// declares ReadsOtherFiles, and keeps the answer in its program fingerprint.
func hasNativeJson(program rule.Program, modulePaths []string) bool {
	return len(mapped_module.Files(program, modulePaths)) > 0
}

// writtenExtensions are the extensions an import may write for a TypeScript file it compiles to.
var writtenExtensions = []string{".js", ".mjs", ".cjs"}

// namesNativeJson says whether a relative specifier of file names the home by its path, in a program that has it
// (hasNativeJson). The compiler looks at the path an import names before anywhere else, so naming it is reaching it. It
// goes by that path, so `./NativeJson`, `./NativeJson.ts` and `./NativeJson.js` are the same import, and a project's
// own file of that name is another. A caller declares ReadsCompilerOptions.
func namesNativeJson(program rule.Program, file *ast.SourceFile, modulePaths []string, specifier *ast.Node) bool {
	if len(modulePaths) == 0 || !tspath.IsExternalModuleNameRelative(specifier.Text()) {
		return false
	}
	path := tspath.ResolvePath(tspath.GetDirectoryPath(file.FileName().AsString()), specifier.Text())
	for _, extension := range writtenExtensions {
		if stem, isWritten := strings.CutSuffix(path, extension); isWritten {
			path = stem
			break
		}
	}
	return mapped_module.IsFile(modulePaths, program.UseCaseSensitiveFileNames(), path)
}

// importsNativeJson says whether a specifier of file reaches the home, by its path or by a name, in a program that has
// it (hasNativeJson). A caller declares ReadsCompilerOptions and ReadsModuleResolution.
func importsNativeJson(program rule.Program, file *ast.SourceFile, modulePaths []string, specifier *ast.Node) bool {
	if tspath.IsExternalModuleNameRelative(specifier.Text()) {
		return namesNativeJson(program, file, modulePaths, specifier)
	}
	resolved := program.ResolveModule(file, specifier)
	return resolved.IsResolved() &&
		mapped_module.IsFile(modulePaths, program.UseCaseSensitiveFileNames(), resolved.ResolvedFileName)
}

// reachesNativeJsonByPath says whether a relative specifier of file may stand though it climbs, since it names the home
// from a file that loads nothing through an alias. It asks for the path first, which settles nearly every import. A
// caller declares ReadsCompilerOptions and ReadsOtherFiles, and keeps nativeJsonReachFingerprint in its program
// fingerprint.
func reachesNativeJsonByPath(program rule.Program, file *ast.SourceFile, specifier *ast.Node) bool {
	modulePaths := nativeJsonPaths(program)
	return namesNativeJson(program, file, modulePaths, specifier) && hasNativeJson(program, modulePaths) &&
		!importsValueThroughAlias(program, file)
}

// nativeJsonReachFingerprint is a hash of what reachesNativeJsonByPath reads beyond a file: the path of each of the
// program's files whose answer is yes, none where it has no home. So the home coming or going moves it, and so does a
// file's alias that starts or stops reaching a module.
func nativeJsonReachFingerprint(program rule.Program) [sha256.Size]byte {
	hash := sha256.New()
	modulePaths := nativeJsonPaths(program)
	if hasNativeJson(program, modulePaths) {
		names := []string{}
		for _, file := range program.SourceFiles() {
			if slices.ContainsFunc(file.Imports(), func(specifier *ast.Node) bool {
				return specifier != nil && ast.IsStringLiteralLike(specifier) &&
					namesNativeJson(program, file, modulePaths, specifier)
			}) && !importsValueThroughAlias(program, file) {
				names = append(names, rule.FingerprintPath(program, file.FileName().AsString()))
			}
		}
		slices.Sort(names)
		for _, name := range names {
			hash.Write([]byte(name))
			hash.Write([]byte{0})
		}
	}
	var fingerprint [sha256.Size]byte
	copy(fingerprint[:], hash.Sum(nil))
	return fingerprint
}

// importsValueThroughAlias says whether file loads a module through one of the program's aliases before it runs, which
// is proof the loader that resolves aliases is already there, so the file could import `Json` the same way. An
// `import('@nexus/...')` is no such proof, since a file that starts the loader can write one to run afterwards. A
// caller declares ReadsCompilerOptions and ReadsOtherFiles.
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
// package is not, though a key as wide as `*` matches its name, since Node finds it without our loader. It asks the
// compiler's resolver rather than what the program holds of file's imports, so a rule that reads no types can call it.
func isThroughAlias(program rule.Program, file *ast.SourceFile, specifier *ast.Node) bool {
	if tspath.IsExternalModuleNameRelative(specifier.Text()) {
		return false
	}
	if mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), specifier.Text()) == nil {
		return false
	}
	resolved := program.ResolveModuleNameInPlaceOf(file, specifier, specifier.Text())
	return resolved.IsResolved() &&
		mapped_module.IsReachedThroughPaths(program, specifier.Text(), resolved.ResolvedFileName)
}

// loadedBefore are roots and every file they load before they run, each followed the same way (loadsBeforeItsFile). A
// file among them that imported a root would go round in a circle. A caller declares ReadsOtherFiles and
// ReadsModuleResolution, and keeps the roots' import closure in its program fingerprint, which holds how each file
// writes its imports and where they resolve.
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
			if !resolved.IsResolved() {
				continue
			}
			if target := program.GetSourceFileForResolvedModule(resolved.ResolvedFileName); target != nil {
				queue = append(queue, target)
			}
		}
	}
	return loaded
}

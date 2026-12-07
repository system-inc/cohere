package nexus

import (
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/core"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// How a rule asks whether its program has one of nexus's modules: where the program's `paths` map the module's
// name, and which of the program's files sit there. Every file reaches nexus by its alias, so a program whose
// `paths` don't map the name, or map it to no file in the program, has no such module for a file to use.
// nexus/correctness-require-narrow-catch reads its defect check's module this way, and
// nexus/import-no-forbidden-source the module an entry points to instead.
//
// Both are reads beyond the file a rule was handed: the `paths` are ReadsCompilerOptions, and a file looked up by
// name is ReadsOtherFiles, so a rule calling these declares both and puts the files it found in its program
// fingerprint.

// mappedModuleExtensions are the extensions a file a module's name maps to is written with, Adamic's `.a` among
// them, the declaration file's first so its `.ts` is cut whole.
var mappedModuleExtensions = []string{".d.ts", ".ts", ".tsx", ".mts", ".cts", ".a"}

// mappedModuleFiles are the program's files a module's name maps to, looked up by name: each mapped path, or the
// index of a mapped directory, with each of the module's extensions.
func mappedModuleFiles(program rule.Program, modulePaths []string) []*ast.SourceFile {
	moduleFiles := []*ast.SourceFile{}
	for _, modulePath := range modulePaths {
		for _, stem := range []string{modulePath, modulePath + "/index"} {
			for _, extension := range mappedModuleExtensions {
				if moduleFile := program.GetSourceFile(stem + extension); moduleFile != nil {
					moduleFiles = append(moduleFiles, moduleFile)
				}
			}
		}
	}
	return moduleFiles
}

// mappedModulePaths maps a module's name through compiler `paths` as the compiler does: a key equal to the name
// wins, else the wildcard key with the longest prefix that matches, and its targets are taken in order, resolved
// against the directory of the tsconfig that wrote them. Each comes without an extension. Nil when no key matches,
// which means the file's program can't import the module by its alias.
func mappedModulePaths(options *core.CompilerOptions, currentDirectory string, moduleName string) []string {
	if options == nil || options.Paths.Size() == 0 {
		return nil
	}
	var matchedTargets []string
	matchedWildcard := ""
	longestPrefix := -1
	for pattern, targets := range options.Paths.Entries() {
		if pattern == moduleName {
			matchedTargets, matchedWildcard = targets, ""
			break
		}
		star := strings.IndexByte(pattern, '*')
		if star < 0 || strings.Count(pattern, "*") != 1 {
			continue
		}
		prefix, suffix := pattern[:star], pattern[star+1:]
		if len(moduleName) < len(prefix)+len(suffix) ||
			!strings.HasPrefix(moduleName, prefix) ||
			!strings.HasSuffix(moduleName, suffix) ||
			len(prefix) <= longestPrefix {
			continue
		}
		longestPrefix = len(prefix)
		matchedTargets = targets
		matchedWildcard = moduleName[len(prefix) : len(moduleName)-len(suffix)]
	}
	if len(matchedTargets) == 0 {
		return nil
	}
	basePath := normalizedPathText(options.GetPathsBasePath(tspath.RootedDirectoryPath(currentDirectory)).AsString())
	paths := make([]string, 0, len(matchedTargets))
	for _, target := range matchedTargets {
		substituted := strings.Replace(target, "*", matchedWildcard, 1)
		paths = append(paths, tspath.NormalizePath(tspath.ResolvePath(basePath, substituted)))
	}
	return paths
}

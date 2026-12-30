package nexus

import (
	"slices"
	"strings"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
)

// nexusRootModule is a module at nexus's own root as every file would import it, so where the program's `paths` map it
// is the folder nexus's source sits in. It needn't exist, since only its folder is read.
const nexusRootModule = "@nexus/source/Root"

// nodeResolvedExtensions are the endings Node asks for in an import of a TypeScript file it loads by itself.
var nodeResolvedExtensions = []string{".ts", ".mts", ".cts"}

// isNexusFileBeforeLoader says whether a file is one of nexus's own that Node may load before the loader that resolves
// the program's aliases, as the runtime that installs the loader is, and a reporter Node starts by its path. Nothing
// nexus reaches through an alias can be imported there. It is told by how the file imports, which has to be both:
//
//   - It loads no module through an alias before it runs (importsValueThroughAlias).
//   - It loads one of the program's files by a relative path with its ending, `'./TestFileSeals.ts'`, the one form Node
//     finds with no loader. A small module that imports nothing is loaded by whoever asks for it, usually long after
//     the loader is there, so having no alias alone says nothing of when a file runs.
//
// Only nexus's own files are asked: a project's code runs under nexus, whatever its imports look like. A caller declares
// ReadsCompilerOptions and ReadsModuleResolution.
func isNexusFileBeforeLoader(program rule.Program, file *ast.SourceFile) bool {
	if program == nil || file == nil {
		return false
	}
	fileName := file.FileName().AsString()
	sensitivity := tspath.CaseInsensitive
	if program.UseCaseSensitiveFileNames() {
		sensitivity = tspath.CaseSensitive
	}
	isNexusOwn := slices.ContainsFunc(
		mapped_module.Paths(program.Options(), program.GetCurrentDirectory(), nexusRootModule),
		func(rootModule string) bool {
			return tspath.ContainsPath(tspath.GetDirectoryPath(rootModule), fileName, sensitivity)
		},
	)
	return isNexusOwn && slices.ContainsFunc(file.Imports(), namesFileAsNodeDoes) &&
		!importsValueThroughAlias(program, file)
}

// namesFileAsNodeDoes says whether a specifier loads a TypeScript file before its own file runs, by a relative path
// with the file's ending.
func namesFileAsNodeDoes(specifier *ast.Node) bool {
	return loadsBeforeItsFile(specifier) && tspath.IsExternalModuleNameRelative(specifier.Text()) &&
		slices.ContainsFunc(nodeResolvedExtensions, func(extension string) bool {
			return strings.HasSuffix(specifier.Text(), extension)
		})
}

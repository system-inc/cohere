// Package next_configuration reads a project's next.config through its program: which file it is, and what it turns
// on. nexus's rules ask File for the file Next loads its configuration through, and the React rules ask
// ReactCompilerFor whether Next runs the React Compiler on a file, and how, and ServerComponentsOnly whether only
// Next's server compilation, where the compiler never runs, holds it.
//
// It sits on type_checking's shelf, beside mapped_module, because rule packages in two namespaces ask it and a rule
// package imports only leaf packages (TestRulePackagesStayLeaves), and because the guard that counts what each rule
// reads of its Program follows a Program handed to a helper here.
package next_configuration

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// FileNames are the names Next loads its configuration from at the project root, in the order it looks:
// `CONFIG_FILES` in next/dist/shared/lib/constants (Next 16.5), next.config.mts where Node strips types.
var FileNames = []string{"next.config.js", "next.config.mjs", "next.config.ts", "next.config.mts"}

// File is the program's next.config at the project root, the first of Next's names the program holds, or nil when it
// holds none. The project root is the directory the program's tsconfig sits in (rule.ProjectRoot), so a rule calling
// this reads the compiler options and other files.
func File(program rule.Program) *ast.SourceFile {
	for _, name := range FileNames {
		if file := program.GetSourceFile(tspath.CombinePaths(rule.ProjectRoot(program), name)); file != nil {
			return file
		}
	}
	return nil
}

// Present reports whether the project at projectDirectory has a next.config at its root, asked of fileExists so the
// answer reaches whatever records what a run read.
func Present(fileExists func(path string) bool, projectDirectory string) bool {
	for _, name := range FileNames {
		if fileExists(tspath.CombinePaths(projectDirectory, name)) {
			return true
		}
	}
	return false
}

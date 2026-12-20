package structure

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/next_configuration"
)

// What the two rules judging React Compiler's output share: structure/react-component-no-compiler-bailout and
// structure/react-hook-no-redundant-memoization both read hir.Compilation, so both decline the same files. They key
// their cached findings on the same readings too, through next_configuration.CompilerVerdictFingerprint.

// reactCompilerCompilesFile is whether React Compiler can compile anything in sourceFile. It is off for the file by
// next.config or by next_configuration.ReactCompilerFor's per-file reading, as in a project with no next.config or a
// file importing `server-only`, and it never runs on a module only server components import
// (next_configuration.ServerComponentsOnly), which ReactCompilerFor reads On because it reads one file, while Next
// compiles such a module only for the server. program is the calling rule's ctx.Program, so the call names it.
func reactCompilerCompilesFile(program rule.Program, sourceFile *ast.SourceFile) bool {
	reactCompiler := next_configuration.ReactCompilerFor(program, sourceFile)
	return reactCompiler.State != next_configuration.ReactCompilerOff &&
		!next_configuration.ServerComponentsOnly(program, sourceFile)
}

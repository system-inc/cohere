package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
)

// heldFilesHost is a program's host, which hands each file back as the program already holds it.
type heldFilesHost struct {
	compiler.CompilerHost
	built *compiler.Program
}

func newHeldFilesHost(built *compiler.Program) *heldFilesHost {
	return &heldFilesHost{CompilerHost: built.Host(), built: built}
}

func (host *heldFilesHost) GetSourceFile(options ast.SourceFileParseOptions) *ast.SourceFile {
	if held := host.built.GetSourceFile(options.FileName); held != nil && held.ParseOptions() == options {
		return held
	}
	return host.CompilerHost.GetSourceFile(options)
}

package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/bundled"
	"github.com/microsoft/TypeScript/tsc/shim/compiler"
	"github.com/microsoft/TypeScript/tsc/shim/tspath"
)

// batchParsesHost serves a disk file from the shared cache and loads everything else as the host beneath it does:
// the bundled libs, which LibraryParses owns, and every file the record overlays.
type batchParsesHost struct {
	compiler.CompilerHost
	batch   *BatchFiles
	parses  *BatchParses
	overlay map[string]struct{}
}

// newBatchParsesHost keeps the paths a build serves from memory, normalized as the overlay file system keys them.
func newBatchParsesHost(
	host compiler.CompilerHost,
	batch *BatchFiles,
	parses *BatchParses,
	overlay map[string]string,
	extraRoots []tspath.RootedFilePath,
) *batchParsesHost {
	overlaid := make(map[string]struct{}, len(overlay)+len(extraRoots))
	for path := range overlay {
		overlaid[tspath.NormalizePath(path)] = struct{}{}
	}
	for _, root := range extraRoots {
		overlaid[tspath.NormalizePath(root.AsString())] = struct{}{}
	}
	return &batchParsesHost{CompilerHost: host, batch: batch, parses: parses, overlay: overlaid}
}

func (host *batchParsesHost) GetSourceFile(options ast.SourceFileParseOptions) *ast.SourceFile {
	name := options.FileName.AsString()
	if bundled.IsBundled(name) {
		return host.CompilerHost.GetSourceFile(options)
	}
	if _, overlaid := host.overlay[tspath.NormalizePath(name)]; overlaid {
		return host.CompilerHost.GetSourceFile(options)
	}
	read := host.batch.read(options.FileName)
	if !read.ok {
		return host.CompilerHost.GetSourceFile(options)
	}
	if file, shared := host.parses.parse(options, read); shared {
		return file
	}
	return host.CompilerHost.GetSourceFile(options)
}

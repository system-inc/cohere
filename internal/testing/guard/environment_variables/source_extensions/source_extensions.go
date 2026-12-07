// Package source_extensions names the kinds of file the environment variables' guard reads as sources (#t46aak9), in
// one place both readers of the list import: the guard, whose walk reads every file of one of these kinds outside
// testdata, and command/steward, whose whole tree reader for the guard judges every file of these kinds by content, so
// the walk and its key read one list and can't drift apart.
package source_extensions

import "github.com/system-inc/cohere/internal/typescript_language/source_name"

// Extensions are the files a program a test starts may be written in, each with its leading dot as filepath.Ext gives
// it: cohere and its tools, cohere-swift, scripts, and the editor extensions. Adamic's `.a` is TypeScript under its own
// name (source_name), so it counts wherever `.ts` does. `.a` is also a static library's extension, which a walk with no
// program can't tell apart, so it would read a library as text; the tree tracks no `.a` file, and the guard's walk
// leaves out the TypeScript submodule, testdata and dot directories, where a built one could lie.
var Extensions = []string{
	".go", ".swift", ".sh", ".zsh", ".bash", ".js", ".mjs", ".cjs", ".ts", source_name.AdamicExtension, ".py",
}

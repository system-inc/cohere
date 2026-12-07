// Package source_extensions names the kinds of file the environment variables' guard reads as sources (#t46aak9), in
// one place both readers of the list import: the guard, whose walk reads every file of one of these kinds outside
// testdata, and command/steward, whose whole tree reader for the guard judges every file of these kinds by content, so
// the walk and its key read one list and can't drift apart.
package source_extensions

// Extensions are the files a program a test starts may be written in, each with its leading dot as filepath.Ext gives
// it: cohere and its tools, cohere-swift, scripts, and the editor extensions.
var Extensions = []string{".go", ".swift", ".sh", ".zsh", ".bash", ".js", ".mjs", ".cjs", ".ts", ".py"}

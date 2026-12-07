// Package source_extensions names the kinds of file the environment variables' guard reads as sources (#t46aak9), and
// the directories it leaves out by name (#sh1e777), in one place both readers of the lists import: the guard, whose
// walk reads every file of one of these kinds outside testdata and those directories, and command/steward, whose whole
// tree reader for the guard judges every file of these kinds by content and leaves those directories out of its key,
// so the walk and its key read one list and can't drift apart.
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

// LeftOut are the directories, each a slash path from the repository's root, the guard's walk never enters, whatever
// they hold. adamic/ is cohere's port written in Adamic: nothing in it runs while it sits ignored until Adamic is ready
// (#3xnakvg), so a name it mentions is read by no program cohere starts. Its entry comes out when the port's programs
// run. The list is the guard's own, never read from Cohere.jsonc, since a lint setting doesn't move what a guard
// judges.
var LeftOut = []string{"adamic"}

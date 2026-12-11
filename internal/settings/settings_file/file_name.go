package settings_file

import (
	"path/filepath"
	"slices"
)

// FileName is the settings file a project keeps at its root: TypeScript, one object literal its own type check holds
// to cohere's shape, read as data (#znqn563).
const FileName = "Cohere.ts"

// JsoncFileName is the settings file's other name, JSON with comments, read where a directory holds no FileName.
const JsoncFileName = "Cohere.jsonc"

// FileNames are the names a directory's settings file may have, in the order PathIn looks for them.
var FileNames = []string{FileName, JsoncFileName}

// NexusFileName is the Nexus tier as a file, the copy the Nexus repository keeps for its ESLint twin. No chain names
// it: ours reach the tier as the set cohere carries.
const NexusFileName = "NexusCohere.jsonc"

// IsFileName reports whether name, a file's base name, is one a settings file may have.
func IsFileName(name string) bool {
	return slices.Contains(FileNames, name)
}

// PathIn is the path of the settings file directory holds: the first of FileNames there as a regular file, or else
// FileName's path, the one a project writes. Every reader looking for a project's settings asks it, so which file
// that is gets decided in one place. A directory holding both is refused by Refuse, which every such reader asks
// first.
func PathIn(directory string) string {
	for _, name := range FileNames {
		if path := filepath.Join(directory, name); isRegularFile(path) {
			return path
		}
	}
	return filepath.Join(directory, FileName)
}

// CandidatesIn is the path of every name directory's settings file may have, for a record of what a run read: a key
// that names only the file a directory held would miss the other one appearing, which changes the settings as an
// edit does.
func CandidatesIn(directory string) []string {
	candidates := make([]string, 0, len(FileNames))
	for _, name := range FileNames {
		candidates = append(candidates, filepath.Join(directory, name))
	}
	return candidates
}

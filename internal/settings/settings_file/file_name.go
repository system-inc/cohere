package settings_file

import (
	"path/filepath"
	"slices"
)

// FileName is the settings file a project keeps at its root: TypeScript, one object literal its own type check holds
// to cohere's shape, read as data (#znqn563).
const FileName = "Cohere.ts"

// JsoncFileName is the settings file's earlier name, JSON with comments. It is never read as settings: a directory
// holding one is refused (Refuse), naming the converter that writes FileName from it, which reads it.
const JsoncFileName = "Cohere.jsonc"

// FileNames are the names whose presence in a directory decides its settings: FileName, read, and JsoncFileName,
// refused. A record of what a run read names both, since either appearing changes the run.
var FileNames = []string{FileName, JsoncFileName}

// NexusFileName is the Nexus tier as a file, the copy the Nexus repository keeps for its ESLint twin. No chain names
// it: ours reach the tier as the set cohere carries.
const NexusFileName = "NexusCohere.jsonc"

// IsFileName reports whether name, a file's base name, is one of FileNames.
func IsFileName(name string) bool {
	return slices.Contains(FileNames, name)
}

// PathIn is the path of the settings file in directory, FileName's, whether or not it is there. Every reader looking
// for a project's settings asks it, so which file that is gets decided in one place. A directory holding
// JsoncFileName is refused by Refuse, which every such reader asks first.
func PathIn(directory string) string {
	return filepath.Join(directory, FileName)
}

// CandidatesIn is the path of each of FileNames in directory, for a record of what a run read: a key that names only
// the file a directory held would miss the other one appearing, which changes the run as an edit does.
func CandidatesIn(directory string) []string {
	candidates := make([]string, 0, len(FileNames))
	for _, name := range FileNames {
		candidates = append(candidates, filepath.Join(directory, name))
	}
	return candidates
}

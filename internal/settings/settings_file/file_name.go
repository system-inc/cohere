package settings_file

import "path/filepath"

// FileName is the settings file a project keeps at its root.
const FileName = "Cohere.jsonc"

// NexusFileName is the Nexus tier as a file, the copy the Nexus repository keeps for its ESLint twin. No chain names
// it: ours reach the tier as the set cohere carries.
const NexusFileName = "NexusCohere.jsonc"

// PathIn is the path of the settings file directory holds, there or not: every reader looking for a project's
// settings asks it, so the file's name is decided in one place.
func PathIn(directory string) string {
	return filepath.Join(directory, FileName)
}

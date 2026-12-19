package driver

import (
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// operatingSystemTree is the operating system's tree, as go_directories.IsPackageFolder reads it for the folder check
// (isGoPackageFolder).
type operatingSystemTree struct{}

// Files are the names of the files directly in directory. A directory that cannot be read lists none, so it is no
// package, and its files are judged as any `tests` folder's are.
func (operatingSystemTree) Files(directory string) []string {
	entries, readDirectoryError := os.ReadDir(filepath.FromSlash(directory))
	if readDirectoryError != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if !entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names
}

// Holds reports whether a file or a directory sits at held.
func (operatingSystemTree) Holds(held string) bool {
	_, statError := os.Stat(filepath.FromSlash(held))
	return statError == nil
}

// IgnoreDirectives are the paths the go.mod at moduleRoot names in `ignore` directives, as the Go side's census reads
// them (project.ReadIgnoreDirectives). A go.mod that does not read or parse names none here, as the TypeScript folder
// rules read one: the Go side's run reads the same file, and fails on it by name.
func (operatingSystemTree) IgnoreDirectives(moduleRoot string) []string {
	directives, readIgnoreDirectivesError := project.ReadIgnoreDirectives(filepath.FromSlash(moduleRoot))
	if readIgnoreDirectivesError != nil {
		return nil
	}
	return directives
}

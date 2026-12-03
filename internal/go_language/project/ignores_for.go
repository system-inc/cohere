package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings"
)

// settingsFileName is the settings file whose ignorePatterns govern a Go root, the one the format walk reads.
const settingsFileName = "Cohere.jsonc"

// IgnoresFor is the ignore entries that govern the Go root at root, for TakeCensus: those of the settings file
// explicitPath names when the front door named one, or else of the nearest Cohere.jsonc at root or above it, never
// above the repository root lies in. That is how the format walk finds the settings governing a directory
// (format_options.Resolver, and format_files' repository boundary), so a module nested in a larger project, adamic's
// bench/game with a go.mod of its own, is governed by the project's file, and the two walks leave out the same files
// (#en9z6vh). None found is a scope with no entries.
func IgnoresFor(root string, explicitPath string) (settings.IgnoreScope, error) {
	file := explicitPath
	if file == "" {
		found, findError := governingSettingsFile(root)
		if findError != nil || found == "" {
			return settings.IgnoreScope{}, findError
		}
		file = found
	}
	entries, entriesError := settings.IgnoreEntriesOf(file)
	if entriesError != nil {
		return settings.IgnoreScope{}, fmt.Errorf("reading the ignorePatterns of %s: %w", file, entriesError)
	}
	return settings.IgnoreScope{File: file, From: filepath.Dir(file), Entries: entries}, nil
}

// governingSettingsFile is the nearest Cohere.jsonc at root or above it, up to the repository root lies in, or up to
// the file system's root where root lies in none, and "" when there is none.
func governingSettingsFile(root string) (string, error) {
	repository := gitignore.RepositoryOf(root)
	for directory := filepath.Clean(root); ; {
		candidate := filepath.Join(directory, settingsFileName)
		information, statError := os.Stat(candidate)
		if statError == nil && information.Mode().IsRegular() {
			return candidate, nil
		}
		if statError != nil && !errors.Is(statError, fs.ErrNotExist) {
			return "", fmt.Errorf("looking for the settings that govern %s: %w", root, statError)
		}
		parent := filepath.Dir(directory)
		if directory == repository || parent == directory {
			return "", nil
		}
		directory = parent
	}
}

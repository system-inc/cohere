package project

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/system-inc/cohere/internal/gitignore"
	"github.com/system-inc/cohere/internal/settings/settings_chain"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// IgnoreReads are the paths IgnoresFor read to decide a root's ignore entries, for the run's inputs record: Files the
// settings files it read, the governing file and every file its `extends` chain reads, and Absent each settings file
// name it looked for and did not find, between the root and the governing file, so one created there moves the key as
// an edit to one read does. A replay keyed on less would serve a verdict the entries no longer give (#en9z6vh).
type IgnoreReads struct {
	Files  []string
	Absent []string
}

// IgnoresFor is the ignore entries that govern the Go root at root, for TakeCensus, and every path it read to decide
// them: those of the settings file explicitPath names when the driver named one, or else of the nearest settings file,
// Cohere.ts or Cohere.jsonc, at root or above it, never above the repository root lies in. That is how the format walk
// finds the settings governing a directory (format_options.Resolver, format_files' repository boundary), so a module
// nested in a larger project, adamic's bench/game with a go.mod of its own, is governed by the project's file, and the
// two walks leave out the same files (#en9z6vh). None found is a scope with no entries.
func IgnoresFor(root string, explicitPath string) (settings_file.IgnoreScope, IgnoreReads, error) {
	reads := IgnoreReads{}
	file := explicitPath
	if file == "" {
		found, absent, findError := governingSettingsFile(root)
		reads.Absent = absent
		if findError != nil || found == "" {
			return settings_file.IgnoreScope{}, reads, findError
		}
		file = found
	}
	entries, entriesError := settings_chain.IgnoreEntriesOf(file)
	if entriesError != nil {
		return settings_file.IgnoreScope{}, reads, fmt.Errorf(
			"reading the ignorePatterns of %s: %w",
			file,
			entriesError,
		)
	}
	sources, sourcesError := settings_chain.SourcesOf(file)
	if sourcesError != nil {
		return settings_file.IgnoreScope{}, reads, fmt.Errorf("reading the settings %s extends: %w", file, sourcesError)
	}
	reads.Files = settings_file.SourcesOnDisk(sources)
	return settings_file.IgnoreScope{File: file, From: filepath.Dir(file), Entries: entries}, reads, nil
}

// governingSettingsFile is the nearest settings file at root or above it, up to the repository root lies in, or up to
// the file system's root where root lies in none, "" when there is none, and each candidate it found absent on the
// way, each of its names, in order, the governing file's other name among them.
func governingSettingsFile(root string) (string, []string, error) {
	repository := gitignore.RepositoryOf(root)
	var absent []string
	for directory := filepath.Clean(root); ; {
		// A directory holding both names is refused here, as the format walk refuses it, never read for one of them.
		if refusal := settings_file.Refuse(directory); refusal != nil {
			return "", absent, refusal
		}
		candidate := settings_file.PathIn(directory)
		information, statError := os.Stat(candidate)
		if statError == nil && information.Mode().IsRegular() {
			// The governing file's other name is absent beside it, and one created there is refused by the next run,
			// so it moves the key as the governing file's own edit does.
			for _, other := range settings_file.CandidatesIn(directory) {
				if other != candidate {
					absent = append(absent, other)
				}
			}
			return candidate, absent, nil
		}
		if statError != nil && !errors.Is(statError, fs.ErrNotExist) {
			return "", absent, fmt.Errorf("looking for the settings that govern %s: %w", root, statError)
		}
		absent = append(absent, settings_file.CandidatesIn(directory)...)
		parent := filepath.Dir(directory)
		if directory == repository || parent == directory {
			return "", absent, nil
		}
		directory = parent
	}
}

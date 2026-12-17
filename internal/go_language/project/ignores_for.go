package project

import (
	"fmt"
	"path/filepath"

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
// them: those of the settings file explicitPath names when the driver named one, or else of the Cohere.ts at the root
// of the repository root lies in, or outside every repository the nearest at or above root
// (settings_file.GoverningResolver, #r1wsj43). That is the file the format walk reads a directory's options and ignores
// from, so a module nested in a larger project, adamic's bench/game with a go.mod of its own, is governed by the
// project's file, and the two walks leave out the same files (#en9z6vh). A settings file in a folder between root and
// that file is refused by name. None found is a scope with no entries.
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
	entries, entriesError := settings_chain.IgnoreEntriesOf(file, "")
	if entriesError != nil {
		return settings_file.IgnoreScope{}, reads, fmt.Errorf(
			"reading the ignorePatterns of %s: %w",
			file,
			entriesError,
		)
	}
	sources, sourcesError := settings_chain.SourcesOf(file, "", "")
	if sourcesError != nil {
		return settings_file.IgnoreScope{}, reads, fmt.Errorf("reading the settings %s extends: %w", file, sourcesError)
	}
	reads.Files = settings_file.SourcesOnDisk(sources)
	return settings_file.IgnoreScope{File: file, From: filepath.Dir(file), Entries: entries}, reads, nil
}

// governingSettingsFile is the settings file that governs root, "" when there is none, and each candidate it found
// absent on the way: each name in every folder from root up to the governing file's directory, and the governing
// file's other name beside it, so one created in any of them moves the key, as a refusal or as the file read.
func governingSettingsFile(root string) (string, []string, error) {
	governing, governingError := settings_file.NewGoverningResolver(root).For(root)
	if governingError != nil {
		return "", nil, governingError
	}
	if refusal := settings_file.RefusePlainFolders(governing, governing.Directory); refusal != nil {
		return "", nil, refusal
	}
	var absent []string
	for directory := filepath.Clean(root); ; directory = filepath.Dir(directory) {
		for _, candidate := range settings_file.CandidatesIn(directory) {
			if candidate != governing.File || !governing.Present {
				absent = append(absent, candidate)
			}
		}
		if directory == governing.Directory || filepath.Dir(directory) == directory {
			break
		}
	}
	if !governing.Present {
		return "", absent, nil
	}
	return governing.File, absent, nil
}

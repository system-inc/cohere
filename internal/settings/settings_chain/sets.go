// Package settings_chain reads a settings file and everything it extends, the rule sets cohere carries among them.
// A package of its own, beside settings_file's names, globs and types, and one that holds no set's bytes: a program
// hands it the sets at its start (carried_sets.Install), so only a package that installs them links
// internal/settings/sets. An edit to a set then rebuilds the tests of the packages that read a set, not of every
// package that reads a settings file (#12tv194, #fhsb5ay).
package settings_chain

import (
	"errors"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// setFiles is what the sets are read from: nil until a program installs them with UseSets, and a test's own
// through ReplaceSetFilesForTest.
var setFiles fs.ReadFileFS

// ErrorNoSetsInstalled is why a set can't be read before UseSets: the program that reads it never installed them. A
// caller that reads settings without installing the sets on purpose, as steward does, tells this refusal from a
// settings file that doesn't read.
var ErrorNoSetsInstalled = errors.New("no sets were installed; a program that reads settings installs cohere's sets " +
	"with carried_sets.Install at its start")

// UseSets has every later read of a set read from files, each named as the embedded tree names it
// (`typescript.json`). It is for a program's start and a TestMain alone, before anything reads settings, so no read
// races its write: a program calls it through carried_sets.Install, which writes once per process however many runs
// call it, and a test that needs sets of its own swaps them in with ReplaceSetFilesForTest.
func UseSets(files fs.ReadFileFS) {
	setFiles = files
}

// ReplaceSetFilesForTest has the sets read from files, each named as the embedded tree names it
// (`typescript.json`), until test ends. Exported for the lint configuration's tests, which load chains through
// sets of their own. Every test that reads a set sees the replacement, so one calling this runs alone.
func ReplaceSetFilesForTest(test testing.TB, files fs.ReadFileFS) {
	test.Helper()
	original := setFiles
	setFiles = files
	test.Cleanup(func() { setFiles = original })
}

// SourceContents returns the bytes of one source in a configuration's chain: an embedded set's text,
// or a file's.
//
// Everything that keys on a configuration's bytes reads them through this, so a chain ending in a set
// hashes the set's text exactly as it would a base file's.
func SourceContents(source string) ([]byte, error) {
	// A file is read as JSON with comments, its comments and trailing commas made spaces at their offsets (#jxjbf8z):
	// what keys on it keys on what it says, and a set, which is ours and holds none, reads as it is.
	if !settings_file.IsSet(source) {
		return settings_file.Read(source)
	}
	if setFiles == nil {
		return nil, fmt.Errorf("%s names a rule set cohere carries, and %w", source, ErrorNoSetsInstalled)
	}
	contents, readFileError := setFiles.ReadFile(setFilePath(strings.TrimPrefix(source, settings_file.SetPrefix)))
	if readFileError != nil {
		names, setNamesError := SetNames()
		if setNamesError != nil {
			return nil, fmt.Errorf("%s is not a rule set cohere carries, and %w", source, setNamesError)
		}
		return nil, fmt.Errorf("%s is not a rule set cohere carries; the sets are %s", source,
			strings.Join(names, ", "))
	}
	return contents, nil
}

// SetNames returns every installed set's name, prefixed and sorted. With no sets installed it is an error, never an
// empty list, which would read as cohere carrying none.
func SetNames() ([]string, error) {
	if setFiles == nil {
		return nil, fmt.Errorf("the rule sets cohere carries were listed, and %w", ErrorNoSetsInstalled)
	}
	var names []string
	walkError := fs.WalkDir(setFiles, ".", func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return pathError
		}
		names = append(names, settings_file.SetPrefix+strings.TrimSuffix(path, ".json"))
		return nil
	})
	if walkError != nil {
		return nil, fmt.Errorf("the rule sets cohere carries can't be listed: %w", walkError)
	}
	sort.Strings(names)
	return names, nil
}

func setFilePath(name string) string {
	return name + ".json"
}

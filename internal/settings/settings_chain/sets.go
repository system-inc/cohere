// Package settings_chain reads a settings file and everything it extends, the rule sets cohere carries among them.
// A package of its own, beside settings_file's names, globs and types, since it is the one that holds the sets' bytes
// (internal/settings/sets): only a package that reads settings links them, so a change to a set rebuilds only the
// tests of the packages that read settings, not of every package that names a settings file (#12tv194).
package settings_chain

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/sets"
	"github.com/system-inc/cohere/internal/settings/settings_file"
)

// setFiles is what the sets are read from: the embedded tree, which a test replaces with its own through
// ReplaceSetFilesForTest.
var setFiles fs.ReadFileFS = sets.Files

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
	contents, readFileError := setFiles.ReadFile(setFilePath(strings.TrimPrefix(source, settings_file.SetPrefix)))
	if readFileError != nil {
		return nil, fmt.Errorf("%s is not a rule set cohere carries; the sets are %s",
			source, strings.Join(SetNames(), ", "))
	}
	return contents, nil
}

// SetNames returns every embedded set's name, prefixed and sorted.
func SetNames() []string {
	var names []string
	// Ignored: the walk reads only the embedded tree, which the build checked exists, so it cannot fail.
	_ = fs.WalkDir(setFiles, ".", func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return pathError
		}
		names = append(names, settings_file.SetPrefix+strings.TrimSuffix(path, ".json"))
		return nil
	})
	sort.Strings(names)
	return names
}

func setFilePath(name string) string {
	return name + ".json"
}

package settings_chain

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/written_project"
)

// A chain may hold both kinds of file: a Cohere.ts extending a base written as JSON with comments reads the base's
// ignore entries first, each stamped with its own file, as a chain of one kind does.
func TestAChainReadsCohereTsAndJsoncAlike(test *testing.T) {
	test.Parallel()
	directory := written_project.Files(test, map[string]string{
		"Cohere.ts": typeScriptSettings(
			"{ extends: './shared/Base.jsonc', ignorePatterns: ['own/**'] }"),
		"shared/Base.jsonc": `{
			// The base's own ignore.
			"ignorePatterns": ["base/**"],
		}`,
	})
	entries, entriesError := IgnoreEntriesOf(filepath.Join(directory, "Cohere.ts"), "")
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	want := []settings_file.IgnoreEntry{
		{Pattern: "base/**", File: filepath.Join(directory, "shared", "Base.jsonc")},
		{Pattern: "own/**", File: filepath.Join(directory, "Cohere.ts")},
	}
	if !slices.Equal(entries, want) {
		test.Errorf("IgnoreEntriesOf gave %+v, want %+v", entries, want)
	}
}

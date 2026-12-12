package settings_file

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// typeScriptSettings is a Cohere.ts holding object as its settings.
func typeScriptSettings(object string) string {
	return "import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';\n\n" +
		"export default " + object + " satisfies CohereConfigurationInterface;\n"
}

// writeFiles writes each file below directory, by its slash path.
func writeFiles(test *testing.T, directory string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// A directory's settings file is its Cohere.ts whatever the directory holds, a Cohere.jsonc included, which is refused
// and never read in its place, and a record of what a run read names both names either way.
func TestPathInNamesCohereTsWhateverTheDirectoryHolds(test *testing.T) {
	test.Parallel()
	for _, holding := range []struct {
		name  string
		files []string
		want  string
	}{
		{"Cohere.ts alone", []string{"Cohere.ts"}, "Cohere.ts"},
		{"Cohere.jsonc alone", []string{"Cohere.jsonc"}, "Cohere.ts"},
		{"neither", nil, "Cohere.ts"},
		{"both", []string{"Cohere.ts", "Cohere.jsonc"}, "Cohere.ts"},
	} {
		test.Run(holding.name, func(test *testing.T) {
			test.Parallel()
			directory := test.TempDir()
			for _, file := range holding.files {
				writeFiles(test, directory, map[string]string{file: "{}"})
			}
			if got := PathIn(directory); got != filepath.Join(directory, holding.want) {
				test.Errorf("PathIn is %s, want %s", got, filepath.Join(directory, holding.want))
			}
			want := []string{filepath.Join(directory, "Cohere.ts"), filepath.Join(directory, "Cohere.jsonc")}
			if got := CandidatesIn(directory); !slices.Equal(got, want) {
				test.Errorf("CandidatesIn is %v, want %v", got, want)
			}
		})
	}
}

// A directory holding both names is refused in words that say which one is read and which to delete, since the other
// would read as settings in force while applying to nothing.
func TestADirectoryHoldingBothSettingsNamesIsRefused(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeFiles(test, directory, map[string]string{"Cohere.ts": "{}", "Cohere.jsonc": "{}"})
	refusal := Refuse(directory)
	want := directory + " holds both Cohere.ts and Cohere.jsonc: cohere reads Cohere.ts alone, so delete " +
		"Cohere.jsonc, whose settings apply to nothing beside it"
	if refusal == nil || refusal.Error() != want || !errors.Is(refusal, ErrorBothSettingsFiles) {
		test.Fatalf("got %v, want %q wrapping ErrorBothSettingsFiles", refusal, want)
	}
}

// A retired settings file beside a Cohere.ts is not refused, as one beside a Cohere.jsonc is not: the project's
// settings file replaced it under either name.
func TestARetiredSettingsFileBesideCohereTsIsNotRefused(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeFiles(test, directory, map[string]string{"CohereSettings.json": "{}", "Cohere.ts": "{}"})
	if refusal := Refuse(directory); refusal != nil {
		test.Fatalf("refused: %v", refusal)
	}
}

// Read takes a Cohere.ts as TypeScript and gives the same JSON a Cohere.jsonc saying the same thing gives, its
// refusals naming no file, as the reader of JSON with comments names none.
func TestReadTakesCohereTsAsTypeScript(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeFiles(test, directory, map[string]string{
		"Cohere.ts":     typeScriptSettings("{ rules: { 'no-debugger': 'error' }, /* why */ ignorePatterns: [] }"),
		"bad/Cohere.ts": typeScriptSettings("{ rules: rules }"),
	})
	contents, readError := Read(filepath.Join(directory, "Cohere.ts"))
	if readError != nil {
		test.Fatal(readError)
	}
	if want := `{"rules":{"no-debugger":"error"},"ignorePatterns":[]}`; string(contents) != want {
		test.Errorf("Read gave %s, want %s", contents, want)
	}
	_, refusal := Read(filepath.Join(directory, "bad", "Cohere.ts"))
	want := "line 3, column 25: an identifier: cohere reads its settings without running them, so write the value " +
		"itself"
	if refusal == nil || refusal.Error() != want {
		test.Errorf("Read refused with %v, want %q", refusal, want)
	}
}

// A chain may hold both kinds of file: a Cohere.ts extending a base written as JSON with comments reads the base's
// ignore entries first, each stamped with its own file, as a chain of one kind does.
func TestAChainReadsCohereTsAndJsoncAlike(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeFiles(test, directory, map[string]string{
		"Cohere.ts": typeScriptSettings(
			"{ extends: './shared/Base.jsonc', ignorePatterns: ['own/**'] }"),
		"shared/Base.jsonc": `{
			// The base's own ignore.
			"ignorePatterns": ["base/**"],
		}`,
	})
	entries, entriesError := IgnoreEntriesOf(filepath.Join(directory, "Cohere.ts"))
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	want := []IgnoreEntry{
		{Pattern: "base/**", File: filepath.Join(directory, "shared", "Base.jsonc")},
		{Pattern: "own/**", File: filepath.Join(directory, "Cohere.ts")},
	}
	if !slices.Equal(entries, want) {
		test.Errorf("IgnoreEntriesOf gave %+v, want %+v", entries, want)
	}
}

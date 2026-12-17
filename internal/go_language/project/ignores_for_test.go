package project

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings/settings_file"
	"github.com/system-inc/cohere/internal/testing/settings_fixture"
)

// ignoredSettings is a settings file leaving vendored/ out, its pattern a brace list, as adamic's bench entry is.
const ignoredSettings = `{"ignorePatterns": [{"pattern": "vendored/{plain,brace}/**", "reason": "Vendored.", ` +
	`"kind": "ThirdParty"}], "rules": {}}`

// writeTree writes files, by slash-separated path under root, each with contents.
func writeTree(test *testing.T, root string, files map[string]string) {
	test.Helper()
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
}

// The settings governing a Go root are the Cohere.ts at the root of the repository it lies in, never one above it, or
// the one the driver named, as the format walk finds them (#en9z6vh, #r1wsj43). A module nested in a larger project
// with no settings of its own, adamic's bench/game, is governed by the project's, and one beside a module's go.mod
// below its repository's root is a plain folder's, refused by name. Outside every repository the nearest at or above
// the root governs, as it always did.
func TestIgnoresForFindsTheSettingsTheFormatWalkReads(test *testing.T) {
	test.Parallel()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeTree(test, base, map[string]string{
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"ignorePatterns": ["above/**"], "rules": {}}`,
		),
		"repository/.git/HEAD":    "ref: refs/heads/main\n",
		"repository/Cohere.ts":    settings_fixture.CohereTypeScript(ignoredSettings),
		"repository/bench/go.mod": "module example.com/bench\n",
		"repository/own/Cohere.ts": settings_fixture.CohereTypeScript(
			`{"ignorePatterns": ["own/**"], "rules": {}}`,
		),
		"repository/named/Cohere.ts": settings_fixture.CohereTypeScript(
			`{"ignorePatterns": ["named/**"], "rules": {}}`,
		),
		"bare/go.mod":                     "module example.com/bare\n",
		"repository/unsettled/.git/HEAD":  "ref: refs/heads/main\n",
		"repository/unsettled/sub/go.mod": "module example.com/unsettled\n",
	})
	repository := filepath.Join(base, "repository")
	for _, row := range []struct {
		name, root, explicit, wantFile string
		wantPatterns                   []string
		refused                        bool
	}{
		{"at the root", repository, "", "repository/Cohere.ts", []string{"vendored/{plain,brace}/**"},
			false},
		{"a nested module, its project's", filepath.Join(repository, "bench"), "", "repository/Cohere.ts",
			[]string{"vendored/{plain,brace}/**"}, false},
		{"its own beside it, a plain folder's, refused", filepath.Join(repository, "own"), "", "", nil, true},
		{"the one named", repository, filepath.Join(repository, "named", "Cohere.ts"),
			"repository/named/Cohere.ts", []string{"named/**"}, false},
		{"none inside its repository, never the one above it", filepath.Join(repository, "unsettled", "sub"), "",
			"", nil, false},
		{"in no repository, the nearest up to the file system's root", filepath.Join(base, "bare"), "",
			"Cohere.ts", []string{"above/**"}, false},
	} {
		// Not parallel: each reads the tree just written, a few microseconds.
		test.Run(row.name, func(test *testing.T) {
			scope, _, scopeError := IgnoresFor(row.root, row.explicit)
			if row.refused {
				if !errors.Is(scopeError, settings_file.ErrorPlainFolderSettings) {
					test.Fatalf("got %v, want the refusal of a plain folder's settings file", scopeError)
				}
				return
			}
			if scopeError != nil {
				test.Fatal(scopeError)
			}
			wantFile, wantFrom := "", ""
			if row.wantFile != "" {
				wantFile = filepath.Join(base, filepath.FromSlash(row.wantFile))
				wantFrom = filepath.Dir(wantFile)
			}
			if scope.File != wantFile || scope.From != wantFrom ||
				!slices.Equal(settings_file.IgnorePatternsFrom(scope.Entries), row.wantPatterns) {
				test.Errorf("scope %s from %s, patterns %v; want %s from %s, %v", scope.File, scope.From,
					settings_file.IgnorePatternsFrom(scope.Entries), wantFile, wantFrom, row.wantPatterns)
			}
		})
	}
}

// A file the scope leaves out is counted and not ours, with the reason naming its entry's kind and the source naming
// the settings file and the pattern, beside a file it leaves in, which stays ours.
func TestTakeCensusExcludesWhatTheIgnorePatternsMatch(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeTree(test, root, map[string]string{
		"go.mod":                  "module example.com/ignored\n\ngo 1.27\n",
		"Cohere.ts":               settings_fixture.CohereTypeScript(ignoredSettings),
		"kept/kept.go":            "package kept\n",
		"vendored/plain/plain.go": "package plain\n",
		"vendored/brace/brace.go": "package brace\n",
	})
	workspace, readError := ReadWorkspace(root)
	if readError != nil {
		test.Fatal(readError)
	}
	scope, _, scopeError := IgnoresFor(root, "")
	if scopeError != nil {
		test.Fatal(scopeError)
	}
	census, censusError := TakeCensus(workspace, scope)
	if censusError != nil {
		test.Fatal(censusError)
	}
	if want := []string{filepath.Join(root, "kept", "kept.go")}; !slices.Equal(census.Ours, want) {
		test.Errorf("ours %v, want %v", census.Ours, want)
	}
	source := `Cohere.ts "vendored/{plain,brace}/**"`
	reason := IgnoredReason(settings_file.IgnoreKindThirdParty)
	want := []Exclusion{
		{File: filepath.Join(root, "vendored", "brace", "brace.go"), Reason: reason, Source: source},
		{File: filepath.Join(root, "vendored", "plain", "plain.go"), Reason: reason, Source: source},
	}
	if !slices.Equal(census.Excluded, want) {
		test.Errorf("excluded %+v, want %+v", census.Excluded, want)
	}
	if kind, ignored := IgnoredKindOf(reason); !ignored || kind != string(settings_file.IgnoreKindThirdParty) {
		test.Errorf("IgnoredKindOf(%q) is %q, %t", reason, kind, ignored)
	}
}

// An entry a base the settings file extends wrote is named by the base in the exclusion's source, so a reader finds the
// file that holds it, and IgnoresFor reads both files, the base's included, for the run's inputs record (#en9z6vh).
func TestAnExclusionNamesTheFileThatWroteItsEntry(test *testing.T) {
	test.Parallel()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeTree(test, root, map[string]string{
		"go.mod": "module example.com/based\n\ngo 1.27\n",
		"Cohere.ts": settings_fixture.CohereTypeScript(
			`{"extends": "./settings/Base.jsonc", "rules": {}}`,
		),
		"settings/Base.jsonc":     `{"ignorePatterns": ["vendored/**"]}`,
		"vendored/plain/plain.go": "package plain\n",
	})
	workspace, readError := ReadWorkspace(root)
	if readError != nil {
		test.Fatal(readError)
	}
	scope, reads, scopeError := IgnoresFor(root, "")
	if scopeError != nil {
		test.Fatal(scopeError)
	}
	base := filepath.Join(root, "settings", "Base.jsonc")
	if !slices.Contains(reads.Files, base) || !slices.Contains(reads.Files, filepath.Join(root, "Cohere.ts")) {
		test.Errorf("IgnoresFor read %v, want the settings file and its base", reads.Files)
	}
	census, censusError := TakeCensus(workspace, scope)
	if censusError != nil {
		test.Fatal(censusError)
	}
	if len(census.Excluded) != 1 || census.Excluded[0].Source != `settings/Base.jsonc "vendored/**"` {
		test.Errorf("excluded %+v, want vendored/plain/plain.go named by settings/Base.jsonc", census.Excluded)
	}
}

// IgnoresFor names each settings file name it looked for between the root and the governing file and did not find,
// the governing file's other name beside it among them, so the run's key moves when one is created there, and the
// governing file as one it read.
func TestIgnoresForNamesWhatItLookedForAndFoundAbsent(test *testing.T) {
	test.Parallel()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeTree(test, base, map[string]string{
		".git/HEAD":         "ref: refs/heads/main\n",
		"Cohere.ts":         settings_fixture.CohereTypeScript(ignoredSettings),
		"bench/game/go.mod": "module example.com/game\n",
	})
	_, reads, scopeError := IgnoresFor(filepath.Join(base, "bench", "game"), "")
	if scopeError != nil {
		test.Fatal(scopeError)
	}
	governing := filepath.Join(base, "Cohere.ts")
	// Each directory's every name, so a settings file appearing under either moves the key.
	wantAbsent := []string{
		filepath.Join(base, "bench", "game", "Cohere.ts"),
		filepath.Join(base, "bench", "game", "Cohere.jsonc"),
		filepath.Join(base, "bench", "Cohere.ts"),
		filepath.Join(base, "bench", "Cohere.jsonc"),
		filepath.Join(base, "Cohere.jsonc"),
	}
	if !slices.Equal(reads.Absent, wantAbsent) || !slices.Equal(reads.Files, []string{governing}) {
		test.Errorf("read %v and found absent %v, want %v and %v", reads.Files, reads.Absent, governing,
			wantAbsent)
	}
}

// A governing directory holding both of the settings file's names is refused in Refuse's words, never read for one of
// them: the census would otherwise read Cohere.ts and leave out what the Cohere.jsonc beside it says (#znqn563).
func TestIgnoresForRefusesAGoverningDirectoryHoldingBothNames(test *testing.T) {
	test.Parallel()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeTree(test, base, map[string]string{
		".git/HEAD":         "ref: refs/heads/main\n",
		"Cohere.jsonc":      ignoredSettings,
		"Cohere.ts":         "export default {};\n",
		"bench/game/go.mod": "module example.com/game\n",
	})
	_, _, scopeError := IgnoresFor(filepath.Join(base, "bench", "game"), "")
	if !errors.Is(scopeError, settings_file.ErrorBothSettingsFiles) {
		test.Fatalf("got %v, want a refusal wrapping ErrorBothSettingsFiles", scopeError)
	}
}

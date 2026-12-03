package project

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/settings"
)

// ignoredSettings is a settings file leaving vendored/ out, its pattern a brace list, as adamic's bench entry is.
const ignoredSettings = `{"ignorePatterns": [{"pattern": "vendored/{plain,brace}/**", "reason": "Vendored.", ` +
	`"kind": "thirdParty"}], "rules": {}}`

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

// The settings governing a Go root are the nearest Cohere.jsonc at it or above it, never above the repository it lies
// in, or the one the front door named, as the format walk finds them (#en9z6vh). A module nested in a larger project
// with no settings of its own, adamic's bench/game, is governed by the project's.
func TestIgnoresForFindsTheSettingsTheFormatWalkReads(test *testing.T) {
	test.Parallel()
	base, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeTree(test, base, map[string]string{
		"Cohere.jsonc":                    `{"ignorePatterns": ["above/**"], "rules": {}}`,
		"repository/.git/HEAD":            "ref: refs/heads/main\n",
		"repository/Cohere.jsonc":         ignoredSettings,
		"repository/bench/go.mod":         "module example.com/bench\n",
		"repository/own/Cohere.jsonc":     `{"ignorePatterns": ["own/**"], "rules": {}}`,
		"repository/named/Cohere.jsonc":   `{"ignorePatterns": ["named/**"], "rules": {}}`,
		"bare/go.mod":                     "module example.com/bare\n",
		"repository/unsettled/.git/HEAD":  "ref: refs/heads/main\n",
		"repository/unsettled/sub/go.mod": "module example.com/unsettled\n",
	})
	repository := filepath.Join(base, "repository")
	for _, row := range []struct {
		name, root, explicit, wantFile string
		wantPatterns                   []string
	}{
		{"at the root", repository, "", "repository/Cohere.jsonc", []string{"vendored/{plain,brace}/**"}},
		{"a nested module, its project's", filepath.Join(repository, "bench"), "", "repository/Cohere.jsonc",
			[]string{"vendored/{plain,brace}/**"}},
		{"its own beside it", filepath.Join(repository, "own"), "", "repository/own/Cohere.jsonc",
			[]string{"own/**"}},
		{"the one named", repository, filepath.Join(repository, "named", "Cohere.jsonc"),
			"repository/named/Cohere.jsonc", []string{"named/**"}},
		{"none inside its repository, never the one above it", filepath.Join(repository, "unsettled", "sub"), "",
			"", nil},
		{"in no repository, the nearest up to the file system's root", filepath.Join(base, "bare"), "",
			"Cohere.jsonc", []string{"above/**"}},
	} {
		// Not parallel: each reads the tree just written, a few microseconds.
		test.Run(row.name, func(test *testing.T) {
			scope, scopeError := IgnoresFor(row.root, row.explicit)
			if scopeError != nil {
				test.Fatal(scopeError)
			}
			wantFile, wantFrom := "", ""
			if row.wantFile != "" {
				wantFile = filepath.Join(base, filepath.FromSlash(row.wantFile))
				wantFrom = filepath.Dir(wantFile)
			}
			if scope.File != wantFile || scope.From != wantFrom ||
				!slices.Equal(settings.IgnorePatternsFrom(scope.Entries), row.wantPatterns) {
				test.Errorf("scope %s from %s, patterns %v; want %s from %s, %v", scope.File, scope.From,
					settings.IgnorePatternsFrom(scope.Entries), wantFile, wantFrom, row.wantPatterns)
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
		"Cohere.jsonc":            ignoredSettings,
		"kept/kept.go":            "package kept\n",
		"vendored/plain/plain.go": "package plain\n",
		"vendored/brace/brace.go": "package brace\n",
	})
	workspace, readError := ReadWorkspace(root)
	if readError != nil {
		test.Fatal(readError)
	}
	scope, scopeError := IgnoresFor(root, "")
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
	source := `Cohere.jsonc "vendored/{plain,brace}/**"`
	reason := IgnoredReason(settings.IgnoreKindThirdParty)
	want := []Exclusion{
		{File: filepath.Join(root, "vendored", "brace", "brace.go"), Reason: reason, Source: source},
		{File: filepath.Join(root, "vendored", "plain", "plain.go"), Reason: reason, Source: source},
	}
	if !slices.Equal(census.Excluded, want) {
		test.Errorf("excluded %+v, want %+v", census.Excluded, want)
	}
	if kind, ignored := IgnoredKindOf(reason); !ignored || kind != string(settings.IgnoreKindThirdParty) {
		test.Errorf("IgnoredKindOf(%q) is %q, %t", reason, kind, ignored)
	}
}

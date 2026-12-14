package settings_file

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/settings/sets"
)

// referenceMatch is Match as it was before patterns were compiled (#hsd2dfb): braces expanded and both
// sides split on every call. The compiled path must answer exactly as it does.
func referenceMatch(pattern string, path string) bool {
	for _, expanded := range expandBraces(pattern) {
		if matchSegments(SplitPath(expanded), SplitPath(path)) {
			return true
		}
	}
	return false
}

// A brace form and a doubled star are the two shapes most easily compiled wrong, so they are pinned on
// their own beside the sets' forms, through MatchAny's single split.
func TestCompiledGlobFormsMatchAsBefore(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		pattern string
		paths   []string
	}{
		{
			"**/generated/**/*.{ts,tsx}",
			[]string{"a/generated/b/c.ts", "generated/c.tsx", "a/generated/c.js", "generated.ts"},
		},
		{"modules/*", []string{"modules/os", "modules/os/Os.ts", "modules"}},
		{"node_modules/**", []string{"node_modules", "node_modules/a/b.js", "x/node_modules"}},
		{"{a,{b,c}}/x.ts", []string{"a/x.ts", "b/x.ts", "c/x.ts", "d/x.ts"}},
		{"*.d.ts", []string{"types.d.ts", "a/types.d.ts", "d.ts"}},
		{"?.ts", []string{"a.ts", "ab.ts"}},
	} {
		for _, path := range testCase.paths {
			want := referenceMatch(testCase.pattern, path)
			if got := MatchAny([]string{"never/**", testCase.pattern}, path); got != want {
				test.Errorf("MatchAny(%q, %q) = %v, want %v", testCase.pattern, path, got, want)
			}
		}
	}
}

// globProbePaths are paths each glob form is asked about: a path built from each of the pattern's brace
// alternatives, so a pattern meets at least one path it should match, and a fixed set of shapes from the trees
// cohere checks.
func globProbePaths(patterns []string) []string {
	paths := []string{
		"index.ts", "source/Thing.ts", "source/Thing.tsx", "source/Thing.test.ts", "source/deep/nested/Thing.ts",
		"app/page.tsx", "app/(group)/route/page.tsx", "modules/os/Os.ts", "libraries/structure/source/api/Fetch.ts",
		"source/api/graphql/generated/Types.generated.ts", "workers/email/Template.tsx", "types.d.ts",
		"scripts/build.cjs", "next.config.mjs", "node_modules/package/index.js", ".cache/x.json",
	}
	for _, pattern := range patterns {
		for _, alternative := range expandBraces(pattern) {
			concrete := strings.NewReplacer("**", "a/b", "*", "x", "?", "q").Replace(alternative)
			paths = append(paths, strings.Trim(concrete, "/"))
		}
	}
	return paths
}

// Every glob a set cohere carries writes, ignore pattern and override alike, answers through Match as the
// uncompiled reference does, on paths built from the globs themselves and on shapes from the trees cohere checks.
// The lint configuration's compiled matching is held to Match on the same globs, so the two together hold it to the
// reference.
func TestMatchAnswersAsTheReferenceForEveryGlobTheSetsCarry(test *testing.T) {
	test.Parallel()
	var patterns []string
	// Each set read on its own, as what it writes: a set's bases are sets too, so every glob a chain of them holds is
	// met when its own set is read.
	walkError := fs.WalkDir(sets.Files, ".", func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || entry.IsDir() || !strings.HasSuffix(path, ".json") {
			return pathError
		}
		contents, readFileError := sets.Files.ReadFile(path)
		if readFileError != nil {
			return readFileError
		}
		var raw RawConfiguration
		if decodeError := json.Unmarshal(contents, &raw); decodeError != nil {
			return fmt.Errorf("decoding %s: %w", path, decodeError)
		}
		patterns = append(patterns, IgnorePatternsFrom(raw.IgnorePatterns)...)
		for _, override := range raw.Overrides {
			patterns = append(patterns, override.Files...)
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	// The control: the sets carry glob forms at all, so the loop below compares something.
	if len(patterns) == 0 {
		test.Fatal("no set carries an ignore pattern or an override, so nothing was compared")
	}
	for _, path := range globProbePaths(patterns) {
		for _, pattern := range patterns {
			if Match(pattern, path) != referenceMatch(pattern, path) {
				test.Errorf("Match(%q, %q) disagrees with the reference", pattern, path)
			}
		}
	}
}

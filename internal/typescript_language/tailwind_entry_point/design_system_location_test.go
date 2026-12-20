package tailwind_entry_point

import (
	"encoding/json"
	"slices"
	"testing"
)

// TestFindPathRecursiveIsUpstreamsSearch pins the port of async-utils/fs.js: the path against start,
// then the same file name a directory up, stopping at the filesystem root or once the directory
// searched is cwd.
func TestFindPathRecursiveIsUpstreamsSearch(test *testing.T) {
	test.Parallel()
	present := map[string]bool{
		"/repo/styles/theme.css":   true,
		"/repo/theme.css":          true,
		"/outside/brand.css":       true,
		"/repo/packages/web/a.css": true,
	}
	exists := func(path string) bool { return present[path] }
	testCases := []struct {
		name, cwd, entry, want string
	}{
		{"found where written", "/repo", "styles/theme.css", "/repo/styles/theme.css"},
		{"found one directory up, keeping the name", "/repo", "missing/theme.css", "/repo/theme.css"},
		{"not searched above cwd", "/repo/packages", "x/brand.css", ""},
		{"an absolute path stands", "/repo", "/outside/brand.css", "/outside/brand.css"},
		{"nested", "/repo/packages/web", "a.css", "/repo/packages/web/a.css"},
	}
	for _, testCase := range testCases {
		if got := findPathRecursive(testCase.cwd, testCase.cwd, testCase.entry, exists); got != testCase.want {
			test.Errorf("%s: found %q, want %q", testCase.name, got, testCase.want)
		}
	}
}

// entryPoint reads as one path or a list of candidates, and a list that names nothing is refused by name rather
// than read as unset. Every candidate is looked for in order, the first found read.
func TestEntryPointIsOnePathOrCandidatesInOrder(test *testing.T) {
	test.Parallel()
	decoded := map[string][]string{
		`"./theme.css"`:          {"./theme.css"},
		`""`:                     nil,
		`["./a.css", "./b.css"]`: {"./a.css", "./b.css"},
		`["./only.css"]`:         {"./only.css"},
	}
	for raw, want := range decoded {
		var paths EntryPointPaths
		if decodeError := json.Unmarshal([]byte(raw), &paths); decodeError != nil {
			test.Errorf("%s was refused: %v", raw, decodeError)
			continue
		}
		if !slices.Equal(paths, want) {
			test.Errorf("%s read as %q, want %q", raw, paths, want)
		}
	}
	for _, raw := range []string{`[]`, `["./a.css", ""]`, `["./a.css", 7]`, `7`, `{"path": "./a.css"}`} {
		var paths EntryPointPaths
		if json.Unmarshal([]byte(raw), &paths) == nil {
			test.Errorf("%s was read as %q, and names no stylesheet", raw, paths)
		}
	}

	present := map[string]bool{
		"/repo/node_modules/tailwindcss/index.css": true,
		"/repo/node_modules/tailwindcss/theme.css": true,
		"/repo/app/_theme/styles/theme.css":        true,
		"/repo/source/theme/styles/theme.css":      true,
	}
	exists := func(path string) bool { return present[path] }
	location := func(paths ...string) DesignSystemLocation {
		return LocationOf("/repo", EntryPointPaths(paths), "", "", "")
	}
	found := map[string]DesignSystemLocation{
		"/repo/source/theme/styles/theme.css": location(
			"./source/theme/styles/theme.css",
			"./app/_theme/styles/theme.css",
		),
		"/repo/app/_theme/styles/theme.css":        location("./missing/styles/x.css", "./app/_theme/styles/theme.css"),
		"/repo/node_modules/tailwindcss/theme.css": location("./missing/styles/x.css", "./also/missing.css"),
	}
	for want, at := range found {
		entryPoint, _, configuredEntryPointError := ConfiguredEntryPoint("/repo", at, exists)
		if configuredEntryPointError != nil || entryPoint != want {
			test.Errorf(
				"%q found %q (%v), want %q",
				at.ConfigurationPaths.List(),
				entryPoint,
				configuredEntryPointError,
				want,
			)
		}
	}
	// Every candidate is asked through fileExists, the absent ones before the one found included, so a caller that
	// hands it the program's recording filesystem keys its cache on each: creating an earlier candidate recomputes.
	var asked []string
	recording := func(path string) bool {
		asked = append(asked, path)
		return present[path]
	}
	if _, _, configuredEntryPointError := ConfiguredEntryPoint(
		"/repo",
		location("./missing/styles/x.css", "./app/_theme/styles/theme.css"),
		recording,
	); configuredEntryPointError != nil {
		test.Fatal(configuredEntryPointError)
	}
	for _, path := range []string{"/repo/missing/styles/x.css", "/repo/app/_theme/styles/theme.css"} {
		if !slices.Contains(asked, path) {
			test.Errorf("%s was never asked about, so a cache keyed on what was asked misses it: %q", path, asked)
		}
	}

	if !location().IsDefault() || location("./a.css").IsDefault() {
		test.Error("a location with no candidate should be the default, and one with a candidate should not")
	}
}

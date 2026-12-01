package class_lists

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The harvest keeps whole lists of two or more distinct classes from the source files it reads, once
// each, sorted, and a maximum cuts that order rather than the walk's, so a short harvest is a prefix of
// a long one. That prefix is what a test pairing the generator's answers with a tree relies on.
func TestHarvestKeepsWholeListsSortedAndCutsAPrefix(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	files := map[string]string{
		"Beta.tsx": `<div className="px-4 flex" /><div className="flex" /><div className="mt-2 mt-2" />` +
			`<div className={clsx("hidden block")} />`,
		"Alpha.tsx":                 `<div className="px-4 flex" /><span class="block items-center gap-2" />`,
		"notes.md":                  `<div className="z-10 hidden" />`,
		"node_modules/Vendor.tsx":   `<div className="z-10 hidden" />`,
		"nested/Gamma.ts":           `const view = '<b className="text-sm font-bold">'`,
		"nested/Delta.jsx":          `<i className="grid   gap-1" />`,
		"nested/Interpolated.js":    "<i className=\"p-${size} m-1\" />",
		"nested/deeper/Epsilon.tsx": `<i className="gap-1 grid" />`,
	}
	for name, contents := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
		if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}

	everything, harvestError := Harvest(root, 0)
	if harvestError != nil {
		test.Fatal(harvestError)
	}
	got := make([]string, 0, len(everything))
	for _, classes := range everything {
		got = append(got, strings.Join(classes, " "))
	}
	// A single class, a repeat, an interpolation, a non-source file and node_modules are each left out, and
	// the list two files share is kept once.
	want := []string{"block items-center gap-2", "gap-1 grid", "grid gap-1", "px-4 flex", "text-sm font-bold"}
	if !slices.Equal(got, want) {
		test.Fatalf("harvested %q, want %q", got, want)
	}

	prefix, prefixError := Harvest(root, 2)
	if prefixError != nil {
		test.Fatal(prefixError)
	}
	if len(prefix) != 2 || Sha256(prefix) != Sha256(everything[:2]) {
		test.Errorf("a harvest of two lists is %q, not the first two of the whole harvest", prefix)
	}
	if Sha256(prefix) == Sha256(everything) {
		test.Error("two different sets of lists share a digest, so a stale answer set could not be told apart")
	}

	// Answered pairs answers with the lists they were recorded for, and nothing else.
	if _, answeredError := Answered(root, 2, Sha256(everything[:2])); answeredError != nil {
		test.Errorf("the first two lists under their own digest were refused: %v", answeredError)
	}
	if _, answeredError := Answered(root, 2, Sha256(everything[1:3])); answeredError == nil {
		test.Error("answers recorded for other lists were paired with the tree's first two")
	}
	if _, answeredError := Answered(root, len(everything)+1, Sha256(everything)); answeredError == nil {
		test.Error("answers for more lists than the tree holds were accepted")
	}
}

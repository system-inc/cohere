//go:build unix

package main

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/go_language/load/build"
)

// preprocessedAssembly is an `.S` file, assembly go/build reads the `//go:build` line of as it reads an `.s` file's.
const preprocessedAssembly = "// Assembly the reader's tree holds.\n\nTEXT nothing(SB), 0, $0-0\n\tRET\n"

// A reader that judges the build line kinds (JudgesBuildLineKinds) is keyed over a tree that holds none of most of
// them, where a judges pattern naming each would be refused, and judges an `.S` file by its bytes once the tree holds
// one: its key moves when the file lands and again when only its build line does, and its read proof vouches the
// file's open. A reader without the field keys the same edit alike and refuses that open, so it is the field that
// judges the file. Red with the build line kinds left out of JudgedBy.
func TestABuildLineKindIsJudgedByContentOnceTheTreeHoldsOne(test *testing.T) {
	test.Parallel()
	judging := keyedReader
	judging.JudgesBuildLineKinds = true
	key := func(test *testing.T, files map[string]string, reader whole_tree_readers.Reader) string {
		test.Helper()
		root, listing := committedTree(test, files)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "" }, "b", "r", nil, nil,
			nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatalf("a reader that judges the build line kinds gave no key over a tree of %d files: %v",
				len(files), keyError)
		}
		return key
	}
	const assemblyPath = "internal/native/start.S"
	holding := maps.Clone(keyedTree)
	holding[assemblyPath] = preprocessedAssembly
	ignored := maps.Clone(holding)
	ignored[assemblyPath] = "//go:build ignore\n\n" + preprocessedAssembly
	none, held, edited := key(test, keyedTree, judging), key(test, holding, judging), key(test, ignored, judging)
	if held == none || edited == held {
		test.Errorf("an .S file landing moved the key %t, and its build line edited moved it %t, want both",
			held != none, edited != held)
	}
	if key(test, holding, keyedReader) != key(test, ignored, keyedReader) {
		test.Error("an .S file's build line edited moved the key of a reader that doesn't judge the build line kinds")
	}
	root, listing := committedTree(test, holding)
	assemblyOnDisk := filepath.Join(root, filepath.FromSlash(assemblyPath))
	if why := treeReadUnvouched(root, listing, judging, wholeTreeOutside{}, assemblyOnDisk, false); why != "" {
		test.Errorf("the open of %s is refused for a reader that judges the build line kinds: %s", assemblyPath, why)
	}
	if why := treeReadUnvouched(root, listing, keyedReader, wholeTreeOutside{}, assemblyOnDisk, false); why == "" {
		test.Errorf("the open of %s is vouched for a reader that doesn't judge the build line kinds", assemblyPath)
	}
	// The field leaves the refusal of a written pattern as it was: one matching nothing still gives no key.
	matchingNothing := judging
	matchingNothing.Judges = append(slices.Clone(judging.Judges), "nowhere/**")
	if deadKey, _, keyError := wholeTreeKey(root, listing, matchingNothing, func(string) string { return "" }, "b",
		"r", nil, nil, nil, nil, nil, "26B131"); keyError == nil {
		test.Errorf("a judges pattern matching nothing keyed %s for a reader that judges the build line kinds", deadKey)
	}
}

// Load's entry judges every kind go/build reads a build line of through JudgesBuildLineKinds, and names none of them
// in its judges, so each kind is judged once and from go/build's own list, never a hand copy of it. Red with the
// field left unset on load's entry.
func TestLoadJudgesEveryBuildLineKind(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(whole_tree_readers.Readers, func(reader whole_tree_readers.Reader) bool {
		return reader.Directory == "internal/go_language/load"
	})
	if index < 0 {
		test.Fatal("no whole tree reader is load's")
	}
	if !whole_tree_readers.Readers[index].JudgesBuildLineKinds {
		test.Error("load's entry doesn't judge the build line kinds, so an edit to an .S file's build line would " +
			"replay its verdict")
	}
	for _, extension := range build.BuildLineExtensions {
		if slices.Contains(whole_tree_readers.Readers[index].Judges, "**/*"+extension) {
			test.Errorf("load's judges name **/*%s, which judgesBuildLineKinds judges already", extension)
		}
		if pattern, isJudged := whole_tree_readers.Readers[index].JudgedBy("internal/kind" + extension); !isJudged ||
			pattern != "**/*"+extension {
			test.Errorf("load judges internal/kind%s %t, by %q, want by **/*%s", extension, isJudged, pattern,
				extension)
		}
	}
}

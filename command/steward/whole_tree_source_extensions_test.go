//go:build unix

package main

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/testing/guard/environment_variables/source_extensions"
)

// The environment variables' guard is judged by every kind of file its walk reads (#t46aak9): each extension of
// source_extensions.Extensions is judged at the root and below it, so an edit to any file the walk reads moves the
// guard's key, and its judges name none of them, so each kind is judged from the walk's own list and never a hand
// copy of it, which can drift: a hand-written list that left out .ts, .py, .bash and .cjs, which the walk read, would
// replay a stale pass on an edit to one, refused only by the read proof once a job ran it. Red with the entry's
// JudgesExtensions left unset.
func TestTheEnvironmentVariablesReaderJudgesEveryKindItsWalkReads(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(whole_tree_readers.Readers, func(reader whole_tree_readers.Reader) bool {
		return reader.Directory == "internal/testing/guard/environment_variables"
	})
	if index < 0 {
		test.Fatal("no whole tree reader is the environment variables' guard")
	}
	unjudged := []string{}
	for _, extension := range source_extensions.Extensions {
		for _, entryPath := range []string{"source" + extension, "internal/kind/source" + extension} {
			if _, isJudged := whole_tree_readers.Readers[index].JudgedBy(entryPath); !isJudged {
				unjudged = append(unjudged, entryPath)
			}
		}
	}
	if len(unjudged) > 0 {
		test.Errorf("the environment variables' guard reads every file of %q outside testdata, and its entry "+
			"judges none of %q, so an edit to one replays its last pass", source_extensions.Extensions, unjudged)
	}
	for _, extension := range source_extensions.Extensions {
		if slices.Contains(whole_tree_readers.Readers[index].Judges, "**/*"+extension) {
			test.Errorf("the environment variables' guard's judges name **/*%s, a hand copy of the list its "+
				"walk reads by, which judgesExtensions judges already", extension)
		}
	}
}

// A reader that judges extensions (JudgesExtensions) is keyed over a tree that holds no file of one of them, where a
// judges pattern naming it would be refused, and judges a file of that kind by its bytes once the tree holds one: its
// key moves when the file lands and again when it is edited, and its read proof vouches the file's open. A reader
// without the field keys the same edit alike and refuses that open, so it is the field that judges the file. Red with
// JudgesExtensions left out of JudgedBy.
func TestAnExtensionIsJudgedByContentOnceTheTreeHoldsOne(test *testing.T) {
	test.Parallel()
	judging := keyedReader
	judging.JudgesExtensions = []string{".py"}
	key := func(test *testing.T, files map[string]string, reader whole_tree_readers.Reader) string {
		test.Helper()
		root, listing := committedTree(test, files)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "" }, "b", "r", nil, nil,
			nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatalf("a reader that judges extensions gave no key over a tree of %d files: %v", len(files),
				keyError)
		}
		return key
	}
	const scriptPath = "scripts/tool.py"
	holding := maps.Clone(keyedTree)
	holding[scriptPath] = "print('tool')\n"
	edited := maps.Clone(holding)
	edited[scriptPath] = "print('edited')\n"
	none, held, moved := key(test, keyedTree, judging), key(test, holding, judging), key(test, edited, judging)
	if held == none || moved == held {
		test.Errorf("a .py file landing moved the key %t, and its edit moved it %t, want both", held != none,
			moved != held)
	}
	if key(test, holding, keyedReader) != key(test, edited, keyedReader) {
		test.Error("a .py file's edit moved the key of a reader that doesn't judge .py")
	}
	root, listing := committedTree(test, holding)
	scriptOnDisk := filepath.Join(root, filepath.FromSlash(scriptPath))
	if why := treeReadUnvouched(root, listing, judging, wholeTreeOutside{}, scriptOnDisk, false); why != "" {
		test.Errorf("the open of %s is refused for a reader that judges .py: %s", scriptPath, why)
	}
	if why := treeReadUnvouched(root, listing, keyedReader, wholeTreeOutside{}, scriptOnDisk, false); why == "" {
		test.Errorf("the open of %s is vouched for a reader that doesn't judge .py", scriptPath)
	}
}

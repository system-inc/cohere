//go:build unix

package main

import (
	"maps"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/steward-go/source/gotest"
)

// dottedTree is keyedTree with a dot directory holding a workflow and a script, as cohere's `.github` does.
func dottedTree() map[string]string {
	files := maps.Clone(keyedTree)
	files[".github/workflows/release.yml"] = "name: release\n"
	files[".github/scripts/check.sh"] = "#!/bin/sh\necho check\n"
	return files
}

// dotSkippingReader is keyedReader judging scripts too, whose walks skip dot directories, and walkingReader the same
// reader without saying so, keyed over the whole tree.
var (
	walkingReader = whole_tree_readers.Reader{
		Directory:   "internal/reader",
		Keyed:       true,
		Judges:      []string{"**/*.go", "**/*.sh", "internal/reader/testdata/**"},
		Environment: []string{"PWD"},
		Reason:      "a fixture",
	}
	dotSkippingReader = func() whole_tree_readers.Reader {
		reader := walkingReader
		reader.SkipsDotDirectories = true
		return reader
	}()
)

// A reader whose walks skip dot directories is keyed only on what its walks read (#wk51swm): a change only below a
// dot directory, a workflow added and a script it would judge elsewhere edited and added, replays it, as a change only
// to `.github` should have replayed J-wtaf7fz's seven readers, while the same reader keyed over the whole tree moves.
// A dot directory's own name is in its parent's listing, which the walk reads, so one added at the root or deeper
// moves both, and so does a change outside any dot directory.
func TestADotDirectoryOnlyChangeReplaysAReaderWhoseWalksSkipThem(test *testing.T) {
	test.Parallel()
	key := func(test *testing.T, files map[string]string, reader whole_tree_readers.Reader) string {
		test.Helper()
		root, listing := committedTree(test, files)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "v" },
			"b1", "r1", nil, nil, nil, nil, nil, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	changed := func(change func(files map[string]string)) map[string]string {
		files := dottedTree()
		change(files)
		return files
	}
	for _, row := range []struct {
		name         string
		files        map[string]string
		skipperMoves bool
	}{
		{name: "only the dot directory changed", files: changed(func(files map[string]string) {
			files[".github/workflows/ci.yml"] = "name: ci\n"
			files[".github/scripts/check.sh"] = "#!/bin/sh\necho checked\n"
			files[".github/scripts/more.sh"] = "#!/bin/sh\necho more\n"
		})},
		{name: "a dot directory added at the root", files: changed(func(files map[string]string) {
			files[".loom/settings.json"] = "{}\n"
		}), skipperMoves: true},
		{name: "a dot directory added below a directory it walks", files: changed(func(files map[string]string) {
			files["internal/.cache/entry"] = "entry\n"
		}), skipperMoves: true},
		{name: "a document added outside any dot directory", files: changed(func(files map[string]string) {
			files["documentation/new.md"] = "# new\n"
		}), skipperMoves: true},
		{name: "a script it judges edited outside any dot directory", files: changed(func(files map[string]string) {
			files["scripts/run.sh"] = "#!/bin/sh\necho ran\n"
		}), skipperMoves: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if moved := key(test, row.files, dotSkippingReader) != key(test, dottedTree(),
				dotSkippingReader); moved != row.skipperMoves {
				test.Errorf("the key of the reader whose walks skip dot directories moved: %t, want %t", moved,
					row.skipperMoves)
			}
			if moved := key(test, row.files, walkingReader) != key(test, dottedTree(), walkingReader); !moved {
				test.Error("the key of the reader keyed over the whole tree stayed, want it moved by every change here")
			}
		})
	}
}

// The declaration is proven, never trusted (#wk51swm): for a reader whose walks skip dot directories, the proof
// refuses a read of a dot directory, its listing or its stat, and of any path below one, a file it would judge
// elsewhere and an absence among them, since its key holds none of them; so a walk that comes to enter one refuses the
// job. The root's listing, which names the dot directory, and the absence of a dot directory the tree doesn't hold,
// which that listing keys, are vouched for, and a reader keyed over the whole tree is vouched for each read below.
func TestTheProofRefusesAReadInADotDirectoryAReaderSkips(test *testing.T) {
	test.Parallel()
	root, listing := committedTree(test, dottedTree())
	for _, read := range []struct {
		name           string
		line           string
		skipperRefused bool
	}{
		{name: "the root's listing", line: "open ../.."},
		{name: "an absent dot directory at the root", line: "stat ../../.hidden"},
		{name: "a dot directory's listing", line: "open ../../.github", skipperRefused: true},
		{name: "a dot directory's stat", line: "stat ../../.github", skipperRefused: true},
		{name: "a directory below one", line: "open ../../.github/scripts", skipperRefused: true},
		{name: "a script it judges elsewhere", line: "open ../../.github/scripts/check.sh", skipperRefused: true},
		{name: "an absence below one", line: "stat ../../.github/workflows/missing.yml", skipperRefused: true},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			log := []string{gotest.LogHeaderLine, read.line}
			outside := wholeTreeReadsOutside(root, listing, dotSkippingReader, wholeTreeOutside{}, log)
			if refused := len(outside) > 0; refused != read.skipperRefused {
				test.Errorf("the reader whose walks skip dot directories was refused %t, want %t: %q", refused,
					read.skipperRefused, outside)
			}
			if outside := wholeTreeReadsOutside(root, listing, walkingReader, wholeTreeOutside{}, log); len(outside) >
				0 {
				test.Errorf("the reader keyed over the whole tree was refused: %q", outside)
			}
		})
	}
}

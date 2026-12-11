//go:build unix

package main

import (
	"maps"
	"slices"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/steward-go/source/gotest"
)

// portedTree is keyedTree with a folder its readers' walks may skip by name, holding a port's source and a script,
// as cohere's adamic/ does, and TypeScript outside it, which a reader judging TypeScript reads.
func portedTree() map[string]string {
	files := maps.Clone(keyedTree)
	files["editor/extension.ts"] = "export const extension = 1\n"
	files["adamic/source/port.ts"] = "export const port = 'COHERE_PORT'\n"
	files["adamic/scripts/check.sh"] = "#!/bin/sh\necho check\n"
	return files
}

// directorySkippingReader is walkingReader whose walks skip adamic/ by name, judging TypeScript too, and
// portWalkingReader the same reader without saying so, keyed over the whole tree.
var (
	portWalkingReader = func() whole_tree_readers.Reader {
		reader := walkingReader
		reader.Judges = append([]string{"**/*.ts"}, walkingReader.Judges...)
		return reader
	}()
	directorySkippingReader = func() whole_tree_readers.Reader {
		reader := portWalkingReader
		reader.SkipsDirectories = []string{"adamic"}
		return reader
	}()
)

// A reader whose walks skip a directory by name is keyed only on what its walks read (#sh1e777): a change only below
// that directory, a source edited and one added, replays it, so an edit to cohere's Adamic port reruns no guard that
// never reads it, while the same reader keyed over the whole tree moves. The directory's own name is in its parent's
// listing, which the walk reads, so the directory removed moves both, and so does a change outside it, a file of the
// same name one level down among them.
func TestAChangeOnlyInASkippedDirectoryReplaysAReaderWhoseWalksSkipIt(test *testing.T) {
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
		files := portedTree()
		change(files)
		return files
	}
	for _, row := range []struct {
		name         string
		files        map[string]string
		skipperMoves bool
	}{
		{name: "only the skipped directory changed", files: changed(func(files map[string]string) {
			files["adamic/source/port.ts"] = "export const port = 'COHERE_OTHER_PORT'\n"
			files["adamic/source/more.ts"] = "export const more = 1\n"
			files["adamic/scripts/check.sh"] = "#!/bin/sh\necho checked\n"
		})},
		{name: "the skipped directory removed", files: changed(func(files map[string]string) {
			delete(files, "adamic/source/port.ts")
			delete(files, "adamic/scripts/check.sh")
		}), skipperMoves: true},
		{name: "a directory of its name below the root", files: changed(func(files map[string]string) {
			files["internal/adamic/port.ts"] = "export const port = 1\n"
		}), skipperMoves: true},
		{name: "a script it judges edited outside it", files: changed(func(files map[string]string) {
			files["scripts/run.sh"] = "#!/bin/sh\necho ran\n"
		}), skipperMoves: true},
		{name: "TypeScript it judges edited outside it", files: changed(func(files map[string]string) {
			files["editor/extension.ts"] = "export const extension = 2\n"
		}), skipperMoves: true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			if moved := key(test, row.files, directorySkippingReader) != key(test, portedTree(),
				directorySkippingReader); moved != row.skipperMoves {
				test.Errorf("the key of the reader whose walks skip adamic/ moved: %t, want %t", moved,
					row.skipperMoves)
			}
			if moved := key(test, row.files, portWalkingReader) != key(test, portedTree(),
				portWalkingReader); !moved {
				test.Error("the key of the reader keyed over the whole tree stayed, want it moved by every change here")
			}
		})
	}
}

// The declaration is proven, never trusted (#sh1e777): for a reader whose walks skip a directory by name, the proof
// refuses a read of that directory, its listing or its stat, and of any path below it, a file it would judge
// elsewhere and an absence among them, since its key holds none of them; so a walk that comes to enter it refuses the
// job. The root's listing, which names the directory, and a file of the same name one level down, which the walk
// reads, are vouched for, and a reader keyed over the whole tree is vouched for each read below.
func TestTheProofRefusesAReadInADirectoryAReaderSkipsByName(test *testing.T) {
	test.Parallel()
	files := portedTree()
	files["internal/adamic/port.ts"] = "export const port = 1\n"
	root, listing := committedTree(test, files)
	for _, read := range []struct {
		name           string
		line           string
		skipperRefused bool
	}{
		{name: "the root's listing", line: "open ../.."},
		{name: "a directory of its name below the root", line: "open ../../internal/adamic/port.ts"},
		{name: "the skipped directory's listing", line: "open ../../adamic", skipperRefused: true},
		{name: "the skipped directory's stat", line: "stat ../../adamic", skipperRefused: true},
		{name: "a directory below it", line: "open ../../adamic/source", skipperRefused: true},
		{name: "a file it judges elsewhere", line: "open ../../adamic/source/port.ts", skipperRefused: true},
		{name: "an absence below it", line: "stat ../../adamic/source/missing.ts", skipperRefused: true},
	} {
		test.Run(read.name, func(test *testing.T) {
			test.Parallel()
			log := []string{gotest.LogHeaderLine, read.line}
			outside := wholeTreeReadsOutside(root, listing, directorySkippingReader, wholeTreeOutside{}, log)
			if refused := len(outside) > 0; refused != read.skipperRefused {
				test.Errorf("the reader whose walks skip adamic/ was refused %t, want %t: %q", refused,
					read.skipperRefused, outside)
			}
			if outside := wholeTreeReadsOutside(root, listing, portWalkingReader, wholeTreeOutside{}, log); len(
				outside) > 0 {
				test.Errorf("the reader keyed over the whole tree was refused: %q", outside)
			}
		})
	}
}

// The environment variables guard's key leaves out every directory its walk leaves out by name
// (source_extensions.LeftOut, #sh1e777): over a tree holding the Adamic port, an edit only to the port's TypeScript
// leaves its key, an edit to TypeScript outside it moves the key, and its proof refuses the port's open, so a walk
// that comes to read the port refuses the job. Red with the entry's SkipsDirectories left unset, whose key moves with
// every port edit.
func TestTheEnvironmentVariablesKeyLeavesOutThePort(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(whole_tree_readers.Readers, func(reader whole_tree_readers.Reader) bool {
		return reader.Directory == "internal/testing/guard/environment_variables"
	})
	if index < 0 {
		test.Fatal("no whole tree reader is the environment variables' guard")
	}
	const portPath = "adamic/source/port.ts"
	files := map[string]string{
		"go.mod":              "module example.com/variables\n\ngo 1.27\n",
		"top.go":              "package top\n",
		"scripts/tool.ts":     "export const tool = 1\n",
		portPath:              "export const port = 'COHERE_PORT'\n",
		"adamic/README.md":    "# port\n",
		"adamic/scripts/x.sh": "#!/bin/sh\necho x\n",
	}
	key := func(test *testing.T, files map[string]string) string {
		test.Helper()
		root, listing := committedTree(test, files)
		key, _, keyError := wholeTreeKey(
			root,
			listing,
			whole_tree_readers.Readers[index],
			func(string) string { return "" },
			"b",
			"r",
			nil,
			nil,
			nil,
			nil,
			nil,
			"26B131",
		)
		if keyError != nil {
			test.Fatalf("the environment variables guard gave no key over a tree holding the port: %v", keyError)
		}
		return key
	}
	portEdited := maps.Clone(files)
	portEdited[portPath] = "export const port = 'COHERE_OTHER_PORT'\n"
	portEdited["adamic/scripts/x.sh"] = "#!/bin/sh\necho y\n"
	outsideEdited := maps.Clone(files)
	outsideEdited["scripts/tool.ts"] = "export const tool = 2\n"
	held := key(test, files)
	if key(test, portEdited) != held {
		test.Error("an edit only below adamic/ moved the environment variables guard's key, so a port edit reruns it")
	}
	if key(test, outsideEdited) == held {
		test.Error("an edit to TypeScript outside adamic/ left the environment variables guard's key")
	}
	root, listing := committedTree(test, files)
	log := []string{gotest.LogHeaderLine, "open ../../../../" + portPath}
	if refused := wholeTreeReadsOutside(root, listing, whole_tree_readers.Readers[index], wholeTreeOutside{},
		log); len(refused) == 0 {
		test.Errorf("the proof vouched the open of %s, which the guard's key leaves out", portPath)
	}
}

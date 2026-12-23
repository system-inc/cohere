//go:build unix

package main

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// recordedReadsDirectory is the reader that hears what every rule reads (#qca0fjc).
const recordedReadsDirectory = "internal/go_language/check/recorded_reads"

// recordedReadsTree is a tree with a rule and a package outside the go_language directory a rule imports, each with a
// function whose body the child that hears compiles.
var recordedReadsTree = map[string]string{
	"internal/go_language/check/recorded_reads/doc.go": "package recorded_reads\n",
	"internal/go_language/rules/shift/analyzer.go": "package shift\n\nimport \"example.com/tree/internal/text\"\n\n" +
		"func run() bool { return text.IsEmpty(\"\") }\n",
	"internal/text/text.go": "package text\n\nfunc IsEmpty(value string) bool { return value == \"\" }\n",
}

// A line changed in a rule's body, and one in the body of a package outside go_language that a rule imports, each move
// the key of the reader that hears what every rule reads (#qca0fjc), so each makes it run again: its child compiles
// both. Each edit is shown to be one a key of headers misses, which would replay the pass over what the rule read
// before. An edit to a body in a directory the child compiles nothing of, one the reader judges by its files' headers,
// leaves the key, so a TypeScript rule's change doesn't run it again.
func TestTheRecordedReadsReaderRunsAgainWhenABodyItsChildCompilesMoves(test *testing.T) {
	test.Parallel()
	index := slices.IndexFunc(whole_tree_readers.Readers, func(reader whole_tree_readers.Reader) bool {
		return reader.Directory == recordedReadsDirectory
	})
	if index < 0 {
		test.Fatalf("%s is no reader", recordedReadsDirectory)
	}
	declared := whole_tree_readers.Readers[index]
	if len(declared.JudgesGoHeaders) == 0 {
		test.Fatal("the reader judges no directory by its files' headers, so every Go edit runs it again")
	}
	tree := maps.Clone(recordedReadsTree)
	for _, pattern := range declared.JudgesGoHeaders {
		// A pattern that matches no file of a tree is an error, so each has one, with a body to edit.
		tree[strings.Replace(pattern, "**/*.go", "uncompiled/uncompiled.go", 1)] =
			"package uncompiled\n\nfunc run() int { return 1 }\n"
	}
	// The fixture holds Go files alone, and a judges pattern that matches no path of a tree is an error.
	declared.Judges = []string{"**/*.go"}
	byHeader := declared
	byHeader.JudgesGoHeaders = []string{"**/*.go"}
	keyOver := func(reader whole_tree_readers.Reader, files map[string]string) string {
		test.Helper()
		committed := maps.Clone(files)
		committed[headerSpanSource] = headerTree[headerSpanSource]
		root, listing := committedTree(test, committed)
		key, _, keyError := wholeTreeKey(root, listing, reader, func(string) string { return "" }, "b", "r",
			&wholeTreeGo{root: "/go", toolchain: "t", settingValues: map[string]string{},
				variables: map[string]string{}},
			nil, &wholeTreeCc{name: "clang", path: "/cc", digest: "d"}, nil,
			func(entryPath string) bool { return strings.HasSuffix(entryPath, ".go") }, "26B131")
		if keyError != nil {
			test.Fatal(keyError)
		}
		return key
	}
	before, beforeByHeader := keyOver(declared, tree), keyOver(byHeader, tree)
	for file, source := range tree {
		if recordedReadsTree[file] != "" {
			continue
		}
		edited := maps.Clone(tree)
		edited[file] = strings.Replace(source, "return 1", "return 2", 1)
		if keyOver(declared, edited) != before {
			test.Errorf("an edit to a body in %s, which the child doesn't compile, moved the reader's key", file)
		}
	}
	for _, edit := range []struct{ file, from, to string }{
		{"internal/go_language/rules/shift/analyzer.go", "IsEmpty(\"\") }", "IsEmpty(\" \") }"},
		{"internal/text/text.go", "value == \"\"", "len(value) == 0"},
	} {
		edited := maps.Clone(tree)
		edited[edit.file] = strings.Replace(edited[edit.file], edit.from, edit.to, 1)
		if edited[edit.file] == tree[edit.file] {
			test.Fatalf("%s holds no %q to edit", edit.file, edit.from)
		}
		if keyOver(declared, edited) == before {
			test.Errorf("an edit to a body in %s left the reader's key, so its last pass would be replayed", edit.file)
		}
		if keyOver(byHeader, edited) != beforeByHeader {
			test.Errorf("a key of headers moved with a body in %s, so this edit shows nothing", edit.file)
		}
	}
}

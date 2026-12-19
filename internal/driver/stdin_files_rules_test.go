//go:build cohere_rules

package driver

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

// stdinFilesTree is a tree of the places a save can be asked for, each the way the single run has to judge it apart.
type stdinFilesTree struct {
	root    string
	nowhere string
	records []stdinFilesRecord
}

// newStdinFilesTree writes a TypeScript project, a nested repository in it whose own settings print single quotes, a
// Go module and a Swift package, and returns the records that ask each its save, in the order they are answered.
func newStdinFilesTree(test *testing.T) stdinFilesTree {
	test.Helper()
	root := test.TempDir()
	fixScopeProject(test, root, map[string]string{
		"Notes.md":                           "# Notes\n",
		"Ignored.md":                         "# Ignored\n",
		"data.json":                          "{}\n",
		"Data.txt":                           "plain\n",
		"NexusCohere.jsonc":                  `{"format":{"ignore":["Ignored.md"]}}`,
		"nested/.git":                        "gitdir\n",
		"nested/tsconfig.json":               fixScopeTsconfig,
		"nested/NexusCohere.jsonc":           `{"format":{"singleQuote":true,"ignore":[]}}`,
		"nested/Producer.ts":                 "export const quote = 'x';\n",
		"gomod/go.mod":                       "module example.com/probe\n\ngo 1.22\n",
		"gomod/value.go":                     "package probe\n\nfunc Value() int { return 1 }\n",
		"swiftpkg/Package.swift":             "// swift-tools-version: 6.0\n",
		"swiftpkg/Sources/probe/Probe.swift": "let probe = 1\n",
	})
	writeTree(test, root, map[string]string{"nested/Cohere.ts": readForTest(test, filepath.Join(root, "Cohere.ts"))})
	return stdinFilesTree{
		root:    root,
		nowhere: test.TempDir(),
		records: []stdinFilesRecord{
			{root, "Producer.ts", []byte(stdinFilesUnfixed)},
			{root, "Consumer.ts", []byte("import {value} from './Producer'\nexport const doubled = value() * 2\n")},
			{filepath.Join(root, "nested"), "Producer.ts", []byte(stdinFilesQuoted)},
			{root, "Notes.md", []byte("Title\n=====\n\n*  one\n*  two\n")},
			{root, "Ignored.md", []byte("Title\n=====\n\n*  one\n")},
			{root, "data.json", []byte("{\"a\":   1,\"b\":[1,2]}")},
			{root, "Parse.ts", []byte(stdinFilesBrokenTs)},
			{root, "Data.txt", []byte("plain   text\n")},
			{filepath.Join(root, "gomod"), "value.go", []byte(stdinFilesGoBuffer)},
			{filepath.Join(root, "swiftpkg"), "Sources/probe/Probe.swift", []byte("let   probe = 1\n")},
			{test.TempDir(), "Nowhere.ts", []byte(stdinFilesUnfixed)},
			{root, filepath.Join(root, "Sibling.ts"), []byte(stdinFilesUnfixed)},
		},
	}
}

// TestStdinFilesAnswersEachRecordAsItsOwnSave is the protocol's contract: a batch of saves over a mixed tree answers
// every record with the status, the text and the stderr that `--stdin-filepath` gives that record apart, run from the
// record's own directory, with one record at a time and with eight.
func TestStdinFilesAnswersEachRecordAsItsOwnSave(test *testing.T) {
	test.Parallel()
	withChildren := inProcessRun{children: buildCohere(test)}
	tree := newStdinFilesTree(test)

	singles := make([]stdinFilesAnswer, len(tree.records))
	for index, record := range tree.records {
		text, stderr, code := runCohereWithStdin(test, withChildren, record.WorkingDirectory, string(record.Text),
			"--fix", "--format", "--stdin-filepath", record.Path)
		singles[index] = stdinFilesAnswer{Status: uint32(code), Path: record.Path, Text: []byte(text),
			Errors: []byte(stderr)}
	}

	// The controls: a batch could match its singles by every record coming back as typed, or by one project's
	// settings answering for all.
	if !strings.Contains(string(singles[0].Text), "const first = 1;\n") ||
		strings.Contains(string(singles[0].Text), "debugger") {
		test.Fatalf("the control failed: the fixture's first save is not fixed and formatted:\n%s", singles[0].Text)
	}
	if !strings.Contains(string(singles[2].Text), "'x'") || !strings.Contains(string(singles[0].Text), "first") {
		test.Fatalf(
			"the control failed: the nested repository's save does not print its own quotes:\n%s",
			singles[2].Text,
		)
	}
	for _, index := range []int{6, 7} {
		if string(singles[index].Text) != string(tree.records[index].Text) || singles[index].Status != 0 {
			test.Fatalf("the control failed: %s, an unparseable or an unhandled save, did not come back as typed: "+
				"exit %d\n%s", tree.records[index].Path, singles[index].Status, singles[index].Text)
		}
	}
	if !strings.Contains(string(singles[8].Text), "func Value() int {") ||
		singles[9].Status == 0 ||
		singles[10].Status == 0 {
		test.Fatalf("the control failed: the Go save %q, the Swift status %d, the outside-a-project status %d",
			singles[8].Text, singles[9].Status, singles[10].Status)
	}

	for _, jobs := range []string{"1", "8"} {
		test.Run("jobs "+jobs, func(test *testing.T) {
			test.Parallel()
			answers, stderr, code := runStdinFilesForTest(test, withChildren, tree.root, tree.records, "--jobs="+jobs)
			if code != 0 || stderr != "" {
				test.Fatalf("the batch exited %d:\n%s", code, stderr)
			}
			if len(answers) != len(singles) {
				test.Fatalf("%d answers for %d records", len(answers), len(singles))
			}
			for index, answer := range answers {
				want := singles[index]
				if answer.Path != want.Path || answer.Status != want.Status || !bytes.Equal(answer.Text, want.Text) ||
					!bytes.Equal(answer.Errors, want.Errors) {
					test.Errorf(
						"record %d (%s in %s) is not its single run:\nbatch  exit %d\n%s\n%s\nsingle exit %d\n%s\n%s",
						index,
						want.Path,
						tree.records[index].WorkingDirectory,
						answer.Status,
						answer.Text,
						answer.Errors,
						want.Status,
						want.Text,
						want.Errors,
					)
				}
			}
		})
	}
}

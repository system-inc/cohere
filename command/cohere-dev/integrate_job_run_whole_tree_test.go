//go:build unix

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The integrate job's half of the whole tree readers (#zwaj870): a keyed reader with no pass runs apart, named on the
// script's line with the wrapper written; its pass is kept only once its log is proven and the job passed; and the
// next job over the same tree skips it, leaving the line as it was. A log its key can't vouch for refuses the job and
// keeps nothing, and a reader that isn't on the list stays in the module's go test.
func TestAKeyedReaderRunsApartUntilItsPassIsKept(test *testing.T) {
	test.Parallel()
	reader := "internal/go_language/format/repository_corpus"
	root, _ := committedTree(test, map[string]string{
		"go.mod":                       "module example.com/keyed\n\ngo 1.27\n",
		"top.go":                       "package top\n",
		"documentation/guide.md":       "# guide\n",
		reader + "/corpus_test.go":     "package corpus\n",
		"internal/other/other_test.go": "package other\n",
	})
	corpus, other := "example.com/keyed/"+reader, "example.com/keyed/internal/other"
	// go env reads no file of the machine's, its own go env file included.
	environment := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + test.TempDir(), "GOENV=off", "GOFLAGS=",
		"GOTOOLCHAIN=local"}
	cache := test.TempDir()
	job := func() *integrateJobRun {
		return &integrateJobRun{tree: root, scratch: test.TempDir(), cache: cache, merge: strings.Repeat("1", 40)}
	}
	// The corpus's walk from its directory, four levels down: the root's listing and a Go file it judges.
	walked := map[string][]string{corpus: {testLogHeader, "getenv PWD", "open ../../../..", "open ../../../../top.go"}}
	notFailed := func(string) bool { return false }

	first := job()
	kept, due, line, wholeTreeError := first.wholeTree([]string{corpus, other}, environment)
	if wholeTreeError != nil {
		test.Fatal(wholeTreeError)
	}
	if !slices.Equal(kept, []string{other}) || len(due) != 1 || due[0].importPath != corpus ||
		!strings.Contains(line, "wholeTreeDue='"+corpus+"'") {
		test.Fatalf("the first job kept %q, ran %v apart, and said %q", kept, due, line)
	}
	wrapper, statError := os.Stat(filepath.Join(first.scratch, wholeTreeWrapperName))
	if statError != nil || wrapper.Mode()&0o100 == 0 {
		test.Fatalf("the wrapper is %v, %v, want an executable", wrapper, statError)
	}

	refused := job()
	readingADocument := map[string][]string{corpus: append(slices.Clone(walked[corpus]),
		"open ../../../../documentation/guide.md")}
	if proveError := refused.proveWholeTree(due, readingADocument, notFailed); proveError == nil ||
		len(refused.wholeTreePasses) != 0 {
		test.Fatalf("a log reading a document it doesn't judge was proven (%v), keeping %d passes", proveError,
			len(refused.wholeTreePasses))
	}
	failing := job()
	if proveError := failing.proveWholeTree(due, walked, func(string) bool { return true }); proveError != nil ||
		len(failing.wholeTreePasses) != 0 {
		test.Fatalf("a reader whose test failed was kept: %v, %d passes", proveError, len(failing.wholeTreePasses))
	}
	if proveError := first.proveWholeTree(due, walked, notFailed); proveError != nil {
		test.Fatal(proveError)
	}
	// The job hasn't passed yet, so the next one still finds no pass.
	if _, stillDue, _, stillError := job().wholeTree([]string{corpus, other}, environment); stillError != nil ||
		len(stillDue) != 1 {
		test.Fatalf("a pass was kept before the job passed: %d due (%v)", len(stillDue), stillError)
	}
	first.keepWholeTreePasses()

	second := job()
	kept, due, line, wholeTreeError = second.wholeTree([]string{corpus, other}, environment)
	if wholeTreeError != nil || !slices.Equal(kept, []string{other}) || len(due) != 0 || line != macBoxWholeTreeLine {
		test.Fatalf("the next job kept %q, ran %v apart and said %q (%v), want the reader skipped", kept, due, line,
			wholeTreeError)
	}
}

// A package the list doesn't name, or one listed but kept in Tests, stays in the module's go test, and a gate whose
// every package is a due reader is refused rather than handing the module's go test no package.
func TestAReaderOffTheListStaysInTheModulesTest(test *testing.T) {
	test.Parallel()
	reader := "internal/go_language/format/repository_corpus"
	root, _ := committedTree(test, map[string]string{
		"go.mod":                   "module example.com/keyed\n\ngo 1.27\n",
		reader + "/corpus_test.go": "package corpus\n",
		"internal/go_language/project/own_census/own_census_test.go": "package own_census\n",
	})
	environment := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + test.TempDir(), "GOENV=off", "GOFLAGS=",
		"GOTOOLCHAIN=local"}
	job := &integrateJobRun{tree: root, scratch: test.TempDir(), cache: test.TempDir(), merge: strings.Repeat("1", 40)}
	census := "example.com/keyed/internal/go_language/project/own_census"
	kept, due, _, wholeTreeError := job.wholeTree([]string{census}, environment)
	if wholeTreeError != nil || !slices.Equal(kept, []string{census}) || len(due) != 0 {
		test.Fatalf("a reader kept in Tests left the module's test: kept %q, due %v, %v", kept, due, wholeTreeError)
	}
	if _, _, _, wholeTreeError := job.wholeTree([]string{"example.com/keyed/" + reader}, environment); wholeTreeError ==
		nil {
		test.Fatal("a gate of due readers alone handed the module's go test no package")
	}
}

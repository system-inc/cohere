package every_copy

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/copied/upstream_text"
	"github.com/system-inc/cohere/internal/testing/verdict_store"
)

// skippedDirectories are the directory names the walk leaves out: npm's node_modules, and testdata, whose planted
// copies upstream_text's tests read and whose recorded upstream text declares no copy. It leaves out the compiler
// submodule at typescript_submodule.Path too, which is upstream's own tree rather than a copy in ours.
var skippedDirectories = []string{"node_modules", "testdata"}

// recordedDirectory is upstream_text's recorded tree, from this package's directory, and recordedSpelled the same
// from the module root, as a message names it.
var recordedDirectory = filepath.Join("..", "upstream_text", filepath.FromSlash(upstream_text.RecordedDirectory))

const recordedSpelled = "internal/go_language/copied/upstream_text/" + upstream_text.RecordedDirectory

// TestEveryCopyMatchesUpstreamOutsideItsMarkedChanges walks the module for every Go file outside testdata that
// declares itself a copy and holds each to its recorded upstream file. Every recorded file is one a copy names, or
// its source's LICENSE, so text left behind by a copy bumped or deleted fails rather than lingering.
//
// It judges per file through the verdict store (#hzckpge): each Go file the walk covers is covered by the digest of
// its bytes, and a copy also by the recorded upstream file it names (coveredFile), so only a file whose bytes or
// recorded text moved is handed to the judge, and the rest replay. Which files are copies, and what each names, the
// walk reads from every file's header on every run, so the questions across files below hold over replayed copies as
// over judged ones.
func TestEveryCopyMatchesUpstreamOutsideItsMarkedChanges(test *testing.T) {
	test.Parallel()

	upstream, recordedError := upstream_text.ReadRecorded(os.DirFS(recordedDirectory))
	if recordedError != nil {
		test.Fatal(recordedError)
	}
	// This package sits four directories below the module root.
	root, rootError := filepath.Abs(filepath.Join("..", "..", "..", ".."))
	if rootError != nil {
		test.Fatalf("resolving the module root: %v", rootError)
	}
	walked := walkTree(test, root, os.DirFS(recordedDirectory))
	verdict_store.Judge(test, everyCopyReader, everyCopyContext(test, recordedDirectory), walked.covered,
		func(test *testing.T, fresh []verdict_store.Covered) verdict_store.Verdicts {
			passed, problems := judgeCopies(upstream, walked, fresh)
			for _, problem := range problems {
				test.Error(problem)
			}
			return verdict_store.Verdicts{Passed: passed}
		})
	copies, named := walked.copies, walked.named
	// A walk that found no copy would pass over a tree nobody examined, so the copies cohere-go carries today
	// must be among those found.
	for _, expected := range []string{
		"internal/go_language/check/analysistest/analysistest.go",
		"internal/go_language/check/astutil/free/free.go",
		"internal/go_language/check/checker/checker.go",
		"internal/go_language/check/checker/driverutil/fix.go",
		"internal/go_language/check/checker/driverutil/readfile.go",
		"internal/go_language/check/checker/driverutil/url.go",
		"internal/go_language/check/checker/driverutil/validatefix.go",
		"internal/go_language/check/diff/diff.go",
		"internal/go_language/check/diff/lcs/common.go",
		"internal/go_language/check/diff/lcs/doc.go",
		"internal/go_language/check/diff/lcs/labels.go",
		"internal/go_language/check/diff/lcs/old.go",
		"internal/go_language/check/diff/lcs/sequence.go",
		"internal/go_language/check/diff/merge.go",
		"internal/go_language/check/diff/ndiff.go",
		"internal/go_language/check/diff/unified.go",
		"internal/go_language/check/internal/internal.go",
		"internal/go_language/export_data/aliases/aliases.go",
		"internal/go_language/export_data/bimport.go",
		"internal/go_language/export_data/iexport.go",
		"internal/go_language/export_data/iimport.go",
		"internal/go_language/export_data/predeclared.go",
		"internal/go_language/export_data/typesinternal/recv.go",
		"internal/go_language/export_data/typesinternal/varkind.go",
		"internal/go_language/load/build/build.go",
		"internal/go_language/load/build/read.go",
		"internal/go_language/load/build/syslist/syslist.go",
	} {
		if !slices.Contains(copies, expected) {
			test.Errorf("the walk did not find %s among the copies it found, %q", expected, copies)
		}
	}
	for _, recorded := range upstream.Listed() {
		if !strings.HasSuffix(recorded, "/LICENSE") && !named[recorded] {
			test.Errorf("%s/%s is recorded, but no copy names it: delete it and its line in SHA256SUMS",
				recordedSpelled, recorded)
		}
	}
}

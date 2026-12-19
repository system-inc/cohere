//go:build cohere_rules

package driver

import (
	"errors"
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
)

// The pass's own sorting: a file with proposals is never attempted, a file whose attempt asked for its
// rules is left to the serial path, a file that failed keeps its failure for the serial loop to report in
// order, and every other file is done.
func TestFormatInParallelLeavesTheRulesToTheSerialPath(test *testing.T) {
	test.Parallel()
	fileNames := []string{"/a.ts", "/b.ts", "/c.ts", "/d.md"}
	byFileName := map[string][]edit.Proposal{"/a.ts": {{RuleName: "no-debugger"}}}
	failure := errors.New("does not parse")
	attempted := map[string]bool{}
	var mutex sync.Mutex

	attempts := formatInParallel(fileNames, byFileName, nil, func(fileName string) (edit.FileResult, error) {
		mutex.Lock()
		attempted[fileName] = true
		mutex.Unlock()
		switch fileName {
		case "/b.ts":
			return edit.FileResult{}, fmt.Errorf(
				"collecting fixes for %s after formatting: %w",
				fileName,
				errorRelintRefused,
			)
		case "/c.ts":
			return edit.FileResult{FileName: fileName}, failure
		}
		return edit.FileResult{FileName: fileName, Converged: true}, nil
	})

	if attempted["/a.ts"] {
		test.Error("a file with proposals was attempted off the serial path")
	}
	if attempts[0].done || attempts[1].done {
		test.Errorf(
			"a file with proposals or one that asked for its rules was marked done: %+v %+v",
			attempts[0],
			attempts[1],
		)
	}
	if !attempts[2].done || !errors.Is(attempts[2].formatError, failure) {
		test.Errorf("a failure was not kept for the serial loop to report: %+v", attempts[2])
	}
	if !attempts[3].done || attempts[3].result.FileName != "/d.md" || attempts[3].formatError != nil {
		test.Errorf("a file with nothing to ask was not done: %+v", attempts[3])
	}
}

// A speculative format result stands only where the parallel pass after the walk would have computed the
// same one (#679s763): for a file the walk proposed nothing for, and for the bytes the walk read. A result
// computed from other bytes than the program holds, a file edited between the two reads, is discarded, and so
// is one for a file with a proposal; the file then takes the path it always took.
func TestASpeculativeFormatResultStandsOnlyForTheWalksBytes(test *testing.T) {
	test.Parallel()
	graph, directory := buildNarrowFixtureGraph(test, map[string]string{"A.ts": "export const a = 1;\n"})
	fileName := filepath.Join(directory, "A.ts")
	speculation := func(read string) *formatSpeculation {
		done := make(chan struct{})
		close(done)
		return &formatSpeculation{
			done: done,
			attempts: map[string]formatAttempt{
				fileName: {result: edit.FileResult{FileName: fileName, Text: read}, done: true},
			},
			read: map[string]string{fileName: read},
		}
	}

	if _, kept := speculation("export const a = 1;\n").keepable(nil, graph)[fileName]; !kept {
		test.Fatal("a result computed from the walk's own bytes was discarded, so nothing below is about the bytes")
	}
	if _, kept := speculation("export const a = 2;\n").keepable(nil, graph)[fileName]; kept {
		test.Error("a result computed from other bytes than the walk read was kept")
	}
	proposals := map[string][]edit.Proposal{fileName: {{RuleName: "no-debugger"}}}
	if _, kept := speculation("export const a = 1;\n").keepable(proposals, graph)[fileName]; kept {
		test.Error("a result for a file the walk proposed a fix for was kept")
	}
}

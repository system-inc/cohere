package driver

import (
	"errors"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/edit"
)

// TestEveryFileIsSettledBeforeAnyIsWritten: a rule may read a file other than the one it judges, so a write that landed
// while another file was still being settled would judge that one against whichever was done first. Each file is
// written by the worker that settled it, a file that failed or came out unchanged is not written, and a failure and an
// answer the speculation already had stand at their own places.
func TestEveryFileIsSettledBeforeAnyIsWritten(test *testing.T) {
	test.Parallel()
	fileNames := make([]string, 200)
	for index := range fileNames {
		fileNames[index] = fmt.Sprintf("/file%03d.ts", index)
	}
	const failing = "/file011.ts"
	const unchanged = "/file012.ts"
	const slowest = "/file014.ts"
	const speculatedAt = 13
	failure := errors.New("does not parse")
	speculated := map[string]formatAttempt{
		fileNames[speculatedAt]: {result: edit.FileResult{FileName: "speculated"}},
	}
	var settledCount atomic.Int64
	var writtenCount atomic.Int64
	run := func(write bool) []formatAttempt {
		// wrote is closed by the first write, which the slowest file waits for: with the other workers done long before
		// it, a write that didn't wait for it lands in that time.
		wrote := make(chan struct{})
		var wroteOnce sync.Once
		settledCount.Store(0)
		writtenCount.Store(0)
		return settleInParallel(fileNames, speculated, write, func() fileSettler {
			// The files this worker settled, which only it touches: under -race a second goroutine here is red.
			mine := []string{}
			return fileSettler{
				settle: func(fileName string) (edit.SettledFile, error) {
					if fileName == slowest {
						select {
						case <-wrote:
						case <-time.After(200 * time.Millisecond):
						}
					}
					settledCount.Add(1)
					mine = append(mine, fileName)
					result := edit.FileResult{FileName: fileName, Changed: fileName != unchanged}
					if fileName == failing {
						return edit.SettledFile{Result: result}, failure
					}
					return edit.SettledFile{Result: result}, nil
				},
				write: func(settled edit.SettledFile) (edit.FileResult, error) {
					writtenCount.Add(1)
					wroteOnce.Do(func() { close(wrote) })
					if got := settledCount.Load(); got != int64(len(fileNames)-1) {
						test.Errorf("%s was written with %d of %d files settled", settled.Result.FileName, got,
							len(fileNames)-1)
					}
					name := settled.Result.FileName
					if name == failing || name == unchanged || !slices.Contains(mine, name) {
						test.Errorf("%s was written, by a worker that settled %d others", name, len(mine))
					}
					return edit.FileResult{FileName: settled.Result.FileName, Text: "written"}, nil
				},
			}
		})
	}

	attempts := run(true)
	if got, want := writtenCount.Load(), int64(len(fileNames)-3); got != want {
		test.Errorf("%d files were written, want %d", got, want)
	}
	for index, attempt := range attempts {
		switch name := fileNames[index]; {
		case name == failing:
			if !errors.Is(attempt.formatError, failure) {
				test.Errorf("%s's failure was lost: %+v", name, attempt)
			}
		case index == speculatedAt:
			if attempt.result.FileName != "speculated" {
				test.Errorf("%s was settled again: %+v", name, attempt)
			}
		case attempt.result.FileName != name || attempt.result.Text == "written" != (name != unchanged):
			test.Errorf("%s came back as %+v", name, attempt)
		}
	}
	run(false)
	if got := writtenCount.Load(); got != 0 {
		test.Errorf("a run that writes nothing wrote %d files", got)
	}
}

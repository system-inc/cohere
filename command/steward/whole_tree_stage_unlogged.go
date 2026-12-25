package main

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/testing/test_log"
	"github.com/system-inc/steward-go/source/gotest"
)

// A due whole tree reader's run proves itself by the log its wrapper has its test write (#kew2qrw). A run that left
// none read nothing anyone can hold to its key: J-7zc2639's load -race run was due, go replayed a result it had saved
// in J-fq59ycv, a job refused after its tests, so the wrapper never started, and the job passed with no pass kept. A
// due run that leaves no log is now red, naming its reader, unless go said `(cached)` and the replay store keeps a
// pass of that same binary, whose key held it, which then proves the replay (the Go Square's ruling on #kew2qrw).

// wholeTreeLogEnded says whether log, a reader's as gotest.TestReads hands it, is all there: the log of each process in
// it, each opened by a header line, closes with the line a keyed reader's TestMain writes once its tests have run and
// their log is closed (test_log.End). A process that left with 0 before its tests ended wrote none, and a log cut short
// lost it. gotest.TestReads gives an empty file a header of its own, so the header says nothing of what was there.
func wholeTreeLogEnded(log []string) bool {
	ended := false
	for index, line := range log {
		if line == gotest.LogHeaderLine && index > 0 && !ended {
			return false
		}
		ended = line == test_log.EndLine
	}
	return ended
}

// unloggedRefusal is the refusal of each, a due run that left no test log, naming its reader: empty when go replayed
// it, as replays says, and the replay store keeps a pass of its run whose key held the same binary (passKeptOfBinary),
// which it says proves the replay.
func (stage *wholeTreeStage) unloggedRefusal(each dueWholeTreeReader, replays wholeTreeReplays) string {
	named := each.reader.Directory + raceSaid(each.race)
	if !replays.of(each) {
		return named + " left no test log, so nothing proves what it read"
	}
	store := integrateJobReplay{directory: stage.replay, by: stage.merge}
	key, kept := store.passKeptOfBinary(each)
	if !kept {
		return fmt.Sprintf("%s replayed from go's cache, and no pass of its binary %s is kept to prove it", named,
			each.binary[:min(12, len(each.binary))])
	}
	stage.say("whole tree %s replayed from go's cache, proven at %s", named, key[:min(12, len(key))])
	return ""
}

// wholeTreeUnprovenError is the job's refusal of every due run that left no test log and that no kept pass proves, or
// whose log doesn't reach its end (unproven), nil when there is none.
func (stage *wholeTreeStage) wholeTreeUnprovenError() error {
	if len(stage.unproven) == 0 {
		return nil
	}
	return fmt.Errorf("a due whole tree reader's run proved nothing of what it read, so nothing integrates:\n  %s",
		strings.Join(stage.unproven, "\n  "))
}

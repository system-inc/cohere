package main

import (
	"fmt"
	"strings"
)

// A due whole tree reader's run proves itself by the log its wrapper has its test write (#kew2qrw). A run that left
// none read nothing anyone can hold to its key: J-7zc2639's load -race run was due, go replayed a result it had saved
// in J-fq59ycv, a job refused after its tests, so the wrapper never started, and the job passed with no pass kept. A
// due run that leaves no log is now red, naming its reader, unless go said `(cached)` and the replay store keeps a
// pass of that same binary, whose key held it, which then proves the replay (the Go Square's ruling on #kew2qrw).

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

// wholeTreeUnprovenError is the job's refusal of every due run that left no test log and that no kept pass proves
// (unproven), nil when there is none.
func (stage *wholeTreeStage) wholeTreeUnprovenError() error {
	if len(stage.unproven) == 0 {
		return nil
	}
	return fmt.Errorf("a due whole tree reader's run proved nothing of what it read, so nothing integrates:\n  %s",
		strings.Join(stage.unproven, "\n  "))
}

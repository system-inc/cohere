package front_door

import (
	"fmt"
	"os"
	"runtime/pprof"

	"github.com/system-inc/cohere/internal/command_line/sentence"
)

// startProfile begins writing a Go CPU profile of the rest of the run to path, for `go tool pprof`.
//
// Mutates: invocation the profile file is the run's to close in finishProcess
func startProfile(invocation *cohereInvocation, path string) error {
	file, createError := os.Create(path)
	if createError != nil {
		return fmt.Errorf("creating the profile: %w", createError)
	}
	// Process-wide, and fine for one run: the runtime keeps one CPU profile per process, so a second profiled run
	// beside this one would be refused with the runtime's own error here, and this profile holds every goroutine
	// of the process, whichever run it belongs to.
	if startCpuProfileError := pprof.StartCPUProfile(file); startCpuProfileError != nil {
		_ = file.Close() // Ignored: the profile never started, so nothing was written, and its start error is returned.
		return fmt.Errorf("starting the profile: %w", startCpuProfileError)
	}
	invocation.profileFile = file
	// A profiled run never returns early: the profile is something the caller reads, and it is complete
	// only once this process stops and closes it, after the verdict would have gone. Closing the
	// descriptor unanswered tells the dispatcher to wait for this process instead. See sendVerdict.
	dropVerdict(invocation)
	return nil
}

// runEnd is how a run that did not fail as a tool ends.
type runEnd struct {
	// exitCode is the code the process ends with, before finishProcess makes 1 of a 0 the streams or a dead
	// ignore fail.
	exitCode int
	// skipsRunCache is whether the run ends without finishing the run cache: a replay, which printed a recorded
	// run, and a run of several projects or of a project's folders, whose children each finish their own. Every
	// other end finishes it, which records the run when it may.
	skipsRunCache bool
}

// finishProcess finishes what the process owes before it ends, the profile and the streams a person reads among
// it, and returns the code it ends with: code, or what the streams and discovery's dead ignores make of it. os.Exit
// runs no deferred call, so main's one os.Exit takes its code from here, or a profiled run would leave a truncated
// profile behind, and the streams would never be flushed.
//
// Mutates: invocation the run's profile is stopped and closed here, before the process ends
func finishProcess(invocation *cohereInvocation, code int) int {
	// A run whose path wrote no run end still says a dead ignore it fails on. See writeDiscoveredIgnores.
	if unusedIgnoreCount(invocation.discoveredIgnores) > 0 {
		writeDiscoveredIgnores(invocation, invocation.streams.output)
	}
	finishOpen(invocation)
	if invocation.profileFile != nil {
		pprof.StopCPUProfile()
		if closeError := invocation.profileFile.Close(); closeError != nil {
			fmt.Fprintf(invocation.streams.errors, "cohere: %s\n",
				sentence.FromError(fmt.Errorf("closing the profile: %w", closeError)))
		}
		invocation.profileFile = nil
	}
	// The streams are flushed before the caller is answered, and the answer is 1 in place of a 0 when they
	// could not be, since a report that never arrived is not a clean run (see package streams). A run cache
	// that finished first has flushed them already, and then this changes nothing. So is it 1 for a clean run
	// when discovery found an ignore that matched nothing (see ignoreVerdict).
	exitCode := invocation.streams.finish(ignoreVerdict(invocation, code))
	// Every exit answers the caller, if a run cache has not already: what follows, keeping what the run read
	// in the content pack and the heap's teardown, is nothing the caller waits for. See sendVerdict.
	sendVerdict(invocation, exitCode)
	saveContentPack(invocation)
	return exitCode
}

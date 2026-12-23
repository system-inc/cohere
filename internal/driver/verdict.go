package driver

import (
	"os"
	"os/signal"
	"syscall"
)

// VerdictVariable names the file descriptor the dispatcher listens on for this run's exit code, when it
// returns to the caller before the child has finished. See sendVerdict.
const VerdictVariable = "COHERE_VERDICT_FD"

// takeRunVerdictFile is the verdict descriptor the run's own environment names, taken out of it, for a run handed the
// variable in the environment it was given: a run in process, as a test starts one. In cohere's own process main has
// taken the variable already and unset it before the run's copy was made (see main), so the copy holds none and the
// run keeps the descriptor main handed it.
func takeRunVerdictFile(invocation *cohereInvocation) *os.File {
	value := invocation.environmentValue(VerdictVariable)
	if value == "" {
		return nil
	}
	invocation.unsetEnvironment(VerdictVariable)
	return TakeVerdictFile(value)
}

// sendVerdict tells the dispatcher this run's exit code, once, after everything the caller will read has
// been written, so the dispatcher can return while this process finishes what nobody waits for: recording
// the run, writing the cache table, and handing back a heap of several gigabytes (#zqsdzbq, early return).
//
// It reports whether a listener got the verdict. After it does, nothing more may reach stdout or stderr,
// since the caller has moved on; see cacheNote. A process that is this run's alone lets go of both here
// (Request.ReleaseStandardFiles), since a caller that captures them, `$(cohere)`, a hook or an agent's shell, reads
// until no process holds them, and would wait for this one to end.
//
// Mutates: invocation the verdict descriptor is the run's, answered once and then closed
func sendVerdict(invocation *cohereInvocation, exitCode int) bool {
	if invocation.verdictFile == nil {
		return false
	}
	file := invocation.verdictFile
	invocation.verdictFile = nil
	invocation.listener.settled.Store(true)
	// The caller is about to have its answer and its prompt back. An interrupt or a hangup meant for whatever runs next
	// must not stop this process between writing the table and renaming it into place; the rename keeps the old
	// table whole either way, but there is no reason to throw the new one away. Before the answer rather than after it,
	// so none lands in between.
	//
	// Process-wide, and fine for one run: a signal's disposition belongs to the process, so every run in it ignores
	// these from here on. Only a run the dispatcher started holds a verdict descriptor, and that process holds that
	// one run alone.
	signal.Ignore(os.Interrupt, syscall.SIGHUP)
	_, writeError := file.Write([]byte{byte(exitCode)})
	// Ignored: a pipe's write is not buffered, so the byte arrived or the write's own error, checked below, says
	// it did not, and the close can lose nothing.
	_ = file.Close()
	if writeError != nil {
		return false
	}
	invocation.verdictSent = true
	if invocation.releaseStandardFiles != nil {
		invocation.releaseStandardFiles(invocation.crashPath)
	}
	return true
}

// dropVerdict leaves the verdict descriptor unanswered, so the dispatcher waits for this process to end and exits with
// its status, as it would have under exec.
//
// The descriptor stays open until this process does. The dispatcher reads its end then, which is when it stops waiting
// anyway, and until then its other end still says whether anyone is waiting: a profiled `--fix` whose caller has killed
// the dispatcher stops like any other.
//
// Mutates: invocation the verdict descriptor is the run's, put out of reach of sendVerdict here
func dropVerdict(invocation *cohereInvocation) {
	if invocation.verdictFile != nil {
		invocation.listener.unanswered = invocation.verdictFile
		invocation.verdictFile = nil
	}
}

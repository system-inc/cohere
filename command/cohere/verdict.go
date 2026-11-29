package main

import (
	"os"
	"os/signal"
	"syscall"
)

// VerdictVariable names the file descriptor the dispatcher listens on for this run's exit code, when it
// returns to the caller before the child has finished. See sendVerdict.
const VerdictVariable = "COHERE_VERDICT_FD"

// sendVerdict tells the dispatcher this run's exit code, once, after everything the caller will read has
// been written, so the dispatcher can return while this process finishes what nobody waits for: recording
// the run, writing the cache table, and handing back a heap of several gigabytes (#zqsdzbq, early return).
//
// It reports whether a listener got the verdict. After it does, nothing more may reach stdout or stderr,
// since the caller has moved on; see backgroundNote.
//
// Mutates: invocation the verdict descriptor is the run's, answered once and then closed
func sendVerdict(invocation *cohereInvocation, exitCode int) bool {
	if invocation.verdictFile == nil {
		return false
	}
	file := invocation.verdictFile
	invocation.verdictFile = nil
	_, writeError := file.Write([]byte{byte(exitCode)})
	// Ignored: a pipe's write is not buffered, so the byte arrived or the write's own error, checked below, says
	// it did not, and the close can lose nothing.
	_ = file.Close()
	if writeError != nil {
		return false
	}
	invocation.verdictSent = true
	// The caller has its answer and its prompt back. An interrupt or a hangup meant for whatever runs next must
	// not stop this process between writing the table and renaming it into place; the rename keeps the old
	// table whole either way, but there is no reason to throw the new one away.
	signal.Ignore(os.Interrupt, syscall.SIGHUP)
	return true
}

// dropVerdict closes the verdict descriptor unanswered, so the dispatcher waits for this process to end
// and exits with its status, as it would have under exec.
//
// Mutates: invocation the verdict descriptor is the run's, closed unanswered here
func dropVerdict(invocation *cohereInvocation) {
	if invocation.verdictFile != nil {
		// Ignored: nothing was written, and the dispatcher reads the descriptor's end as the answer however the
		// close goes, since this process's exit closes it too.
		_ = invocation.verdictFile.Close()
		invocation.verdictFile = nil
	}
}

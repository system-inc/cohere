package front_door

import (
	"os"
	"os/signal"
	"syscall"
)

// forwardedSignals are the signals a run takes while it has children, to stop them: interrupt, terminate and hangup.
var forwardedSignals = []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP}

// notifyForwardedSignals delivers the forwarded signals to channel, except each the process already ignores, so a host
// that ignores one (a shell's nohup, or its own signal.Ignore) keeps its ignore: Notify would clear it, and Stop
// would restore Go's handler, not the ignore. A run that is handed none of them takes none, which is not the
// same as signal.Notify with no signals, which takes every one. The caller stops channel with signal.Stop as before.
func notifyForwardedSignals(channel chan<- os.Signal) {
	var taken []os.Signal
	for _, forwarded := range forwardedSignals {
		if !signal.Ignored(forwarded) {
			taken = append(taken, forwarded)
		}
	}
	if len(taken) == 0 {
		return
	}
	signal.Notify(channel, taken...)
}

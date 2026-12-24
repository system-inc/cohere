package driver

import (
	"errors"

	"golang.org/x/sys/unix"
)

// verdictListenerGone waits until nothing holds the other end of descriptor, a pipe's write end or a socket, and says
// so. It returns false when that can't be watched, and never returns once this process closes the descriptor itself.
//
// kqueue rather than poll, which on macOS says nothing of a closed end unless it is asked to read or to write, and a
// pipe is always ready to be written. The write filter fires once for that, is cleared, and fires again at the end.
func verdictListenerGone(descriptor int) bool {
	queue, queueError := unix.Kqueue()
	if queueError != nil {
		return false
	}
	unix.CloseOnExec(queue)
	defer unix.Close(queue) // Ignored: nothing is written through a queue, so its close can lose nothing.
	watched := make([]unix.Kevent_t, 1)
	unix.SetKevent(&watched[0], descriptor, unix.EVFILT_WRITE, unix.EV_ADD|unix.EV_CLEAR)
	events := make([]unix.Kevent_t, 1)
	for {
		count, waitError := unix.Kevent(queue, watched, events, nil)
		if errors.Is(waitError, unix.EINTR) {
			continue
		}
		if waitError != nil {
			return false
		}
		watched = nil
		if count == 1 && events[0].Flags&unix.EV_ERROR != 0 {
			return false
		}
		if count == 1 && events[0].Flags&unix.EV_EOF != 0 {
			return true
		}
	}
}

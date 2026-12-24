//go:build !windows && !darwin

package driver

import (
	"errors"

	"golang.org/x/sys/unix"
)

// verdictListenerGone waits until nothing holds the other end of descriptor, a pipe's write end or a socket, and says
// so. It returns false when that can't be watched. Asked for no event, poll still reports a closed end: an error on a
// pipe and a hangup on a socket.
func verdictListenerGone(descriptor int) bool {
	watched := []unix.PollFd{{Fd: int32(descriptor)}}
	for {
		_, waitError := unix.Poll(watched, -1)
		if errors.Is(waitError, unix.EINTR) {
			continue
		}
		return waitError == nil && watched[0].Revents&(unix.POLLHUP|unix.POLLERR) != 0
	}
}

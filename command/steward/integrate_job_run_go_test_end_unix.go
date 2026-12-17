//go:build unix

package main

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

// takeRunnerEnd is an end of the runner's at number, the descriptor steward was handed it at, as a file named name,
// marked close-on-exec, so no child steward starts holds it, the checks', git's and cohere's among them: the runner
// hands it with close-on-exec clear, and Go marks only the descriptors it opens itself. The one script that needs it
// alone is handed it (handedEnd): the go-test verb's end the tests' script (goTestHanded), and test-exec's the run of
// the whole tree readers alone (wholeTreeStage.testExecHanded). The file is kept for the run's whole life, so its
// finalizer never closes the end while the script may be handed it.
func takeRunnerEnd(number int, name string) *os.File {
	markRunnerEnd(number)
	return os.NewFile(uintptr(number), name)
}

// datagramEndRefusal is what end, an end of the runner's taken whole (takeRunnerEnd), is instead of a Unix datagram
// socket, nil when it is one: no socket, a socket of another family, or a Unix socket of another type. Test-exec's
// end is go's of the pair root makes of type `SOCK_DGRAM` (loom-node's job_wrapper/test_exec.go), over which each
// run hands root a stream socket, so an end of any other kind carries no run. The end is read through its handle
// (SyscallConn), which holds the descriptor for the read, and never through Fd, which sets blocking a descriptor Go
// made non-blocking.
func datagramEndRefusal(end *os.File) error {
	connection, connectionError := end.SyscallConn()
	if connectionError != nil {
		return fmt.Errorf("couldn't be read: %w", connectionError)
	}
	var socketType int
	var typeError error
	var name syscall.Sockaddr
	var nameError error
	if controlError := connection.Control(func(descriptor uintptr) {
		socketType, typeError = syscall.GetsockoptInt(int(descriptor), syscall.SOL_SOCKET, syscall.SO_TYPE)
		if typeError == nil {
			name, nameError = syscall.Getsockname(int(descriptor))
		}
	}); controlError != nil {
		return fmt.Errorf("couldn't be read: %w", controlError)
	}
	if errors.Is(typeError, syscall.ENOTSOCK) {
		return errors.New("is no socket")
	}
	if typeError != nil {
		return fmt.Errorf("couldn't be read as a socket: %w", typeError)
	}
	if nameError != nil {
		return fmt.Errorf("is a socket whose address couldn't be read: %w", nameError)
	}
	// A Unix socket's address is a *syscall.SockaddrUnix, an unnamed one's too, as each end of a pair is.
	if _, unix := name.(*syscall.SockaddrUnix); !unix {
		return errors.New("is a socket, but no Unix socket")
	}
	switch socketType {
	case syscall.SOCK_DGRAM:
		return nil
	case syscall.SOCK_STREAM:
		return errors.New("is a Unix stream socket")
	}
	return fmt.Errorf("is a Unix socket of type %d", socketType)
}

// markRunnerEnd marks the descriptor number close-on-exec, so no child steward starts holds the runner's end there,
// and takes nothing: an end steward hands no script is only kept from its children (markUnhandedTestExecEnd).
func markRunnerEnd(number int) {
	syscall.CloseOnExec(number)
}

package main

import (
	"fmt"
	"os"
	"syscall"

	"golang.org/x/sys/unix"
)

// openTerminal opens a terminal of the test's own: the end a person types at, and the end a program is given.
func openTerminal() (terminal *os.File, line *os.File, openError error) {
	terminal, openError = os.OpenFile("/dev/ptmx", os.O_RDWR|syscall.O_NOCTTY, 0)
	if openError != nil {
		return nil, nil, openError
	}
	unlockError := unix.IoctlSetPointerInt(int(terminal.Fd()), unix.TIOCSPTLCK, 0)
	number, numberError := unix.IoctlGetInt(int(terminal.Fd()), unix.TIOCGPTN)
	for _, requestError := range []error{unlockError, numberError} {
		if requestError != nil {
			_ = terminal.Close() // Ignored: a terminal nobody was given.
			return nil, nil, requestError
		}
	}
	line, openError = os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|syscall.O_NOCTTY, 0)
	if openError != nil {
		_ = terminal.Close() // Ignored: as above.
		return nil, nil, openError
	}
	return terminal, line, nil
}

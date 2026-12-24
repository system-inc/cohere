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
	for _, request := range []uint{unix.TIOCPTYGRANT, unix.TIOCPTYUNLK} {
		if requestError := unix.IoctlSetInt(int(terminal.Fd()), request, 0); requestError != nil {
			_ = terminal.Close() // Ignored: a terminal nobody was given.
			return nil, nil, requestError
		}
	}
	var status unix.Stat_t
	if statError := unix.Fstat(int(terminal.Fd()), &status); statError != nil {
		_ = terminal.Close() // Ignored: as above.
		return nil, nil, statError
	}
	// The two ends share a minor number, which names the program's.
	name := fmt.Sprintf("/dev/ttys%03d", unix.Minor(uint64(status.Rdev)))
	line, openError = os.OpenFile(name, os.O_RDWR|syscall.O_NOCTTY, 0)
	if openError != nil {
		_ = terminal.Close() // Ignored: as above.
		return nil, nil, openError
	}
	return terminal, line, nil
}

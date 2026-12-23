//go:build !windows

package process_boundary

import (
	"os"

	"golang.org/x/sys/unix"
)

// releaseStandardFiles lets go of this process's stdout and stderr, so a caller that captures them reads their end
// now rather than when the process exits: stdout becomes the null device, and stderr the file at notesPath, which the
// next run says, so a crash after the verdict is kept rather than lost.
//
// The descriptors are replaced rather than closed, since a closed 1 or 2 is the number the next file opened would
// take, and a stray print would then write into it. Every failure leaves that stream where it is: the caller waits
// for this process to end, and nothing is lost. So stderr stays put for a run with no notes file.
func releaseStandardFiles(notesPath string) {
	replaceDescriptor(unix.Stdout, os.DevNull, os.O_WRONLY)
	if notesPath != "" {
		replaceDescriptor(unix.Stderr, notesPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY)
	}
}

// replaceDescriptor points descriptor at the file at path, opened with flags, or leaves it as it is when the file
// can't be opened.
func replaceDescriptor(descriptor int, path string, flags int) {
	file, openError := os.OpenFile(path, flags, 0o644)
	if openError != nil {
		return
	}
	// Ignored: a descriptor that couldn't be replaced still names the caller's file, as releaseStandardFiles says.
	_ = unix.Dup2(int(file.Fd()), descriptor)
	_ = file.Close() // Ignored: nothing was written through it, and the descriptor holds the file from here on.
}

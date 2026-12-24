//go:build !windows

package driver

import (
	"os"
	"strconv"
	"syscall"
)

// TakeVerdictFile is the dispatcher's verdict descriptor that value, VerdictVariable's, names, marked close-on-exec so
// no child holds it, or nil when value names none or one that is not the dispatcher's. The caller takes the variable
// out of the environment it read it from: main from the process's, a run from its own (takeRunVerdictFile).
func TakeVerdictFile(value string) *os.File {
	if value == "" {
		return nil
	}
	descriptor, parseError := strconv.Atoi(value)
	if parseError != nil || descriptor < 3 {
		return nil
	}
	// Only a pipe or a socket is the dispatcher's: cohere-dispatch opens a pipe, and the npm launcher's Node hands a
	// child a socket where it is asked for a pipe. The variable can reach a child from outside, a user's
	// environment or a script, where the same number may be a file the script opened (`3>log`), and a byte written
	// there would land in someone else's output. Such a descriptor is left exactly as it was found.
	var status syscall.Stat_t
	if fstatError := syscall.Fstat(descriptor, &status); fstatError != nil {
		return nil
	}
	if kind := status.Mode & syscall.S_IFMT; kind != syscall.S_IFIFO && kind != syscall.S_IFSOCK {
		return nil
	}
	syscall.CloseOnExec(descriptor)
	return os.NewFile(uintptr(descriptor), "verdict")
}

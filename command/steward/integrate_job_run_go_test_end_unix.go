//go:build unix

package main

import (
	"os"
	"syscall"
)

// takeGoTestEnd is the verb's end at number, the descriptor steward was handed it at, marked close-on-exec, so no
// child steward starts holds it, the checks', git's and cohere's among them: the runner hands it with close-on-exec
// clear, and Go marks only the descriptors it opens itself. The tests' script alone is handed it (goTestHanded). The
// file is kept for the job's whole life, so its finalizer never closes the end while the tests may be handed it.
func takeGoTestEnd(number int) *os.File {
	syscall.CloseOnExec(number)
	return os.NewFile(uintptr(number), "the runner's go-test verb's end")
}

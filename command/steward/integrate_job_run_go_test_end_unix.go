//go:build unix

package main

import (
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

// markRunnerEnd marks the descriptor number close-on-exec, so no child steward starts holds the runner's end there,
// and takes nothing: an end steward hands no script is only kept from its children (markUnhandedTestExecEnd).
func markRunnerEnd(number int) {
	syscall.CloseOnExec(number)
}

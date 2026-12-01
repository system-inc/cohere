//go:build !windows

package front_door

import (
	"os"
	"strconv"
	"strings"
	"syscall"
	"testing"
)

// The verdict descriptor the dispatcher hands the child is the child's alone. A process it starts,
// cohere-swift or any other, neither holds the descriptor nor finds the variable naming it, since a
// grandchild writing a byte to "descriptor 3" would write it into whatever 3 is there (#zqsdzbq).
//
// The descriptor arrives the way the dispatcher passes it, without close-on-exec, so a child would hold
// it: the first spawn proves that, which is what makes the second one's answer mean something.
// Not parallel: it holds a descriptor open without close-on-exec while it probes, which a child another test
// started in the meantime would inherit.
func TestTheVerdictDescriptorIsNotInheritedByAChild(test *testing.T) {
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: a pipe made only so there is a descriptor to name, and nothing is written through it.
	defer reader.Close()
	defer writer.Close() // Ignored: as the reader's, above.
	descriptor, duplicateError := syscall.Dup(int(writer.Fd()))
	if duplicateError != nil {
		test.Fatal(duplicateError)
	}
	// A run handed the variable in its environment, as the dispatcher hands one.
	invocation := newCohereInvocation(
		testInvocation.streams,
		nil,
		[]string{VerdictVariable + "=" + strconv.Itoa(descriptor)},
		ProcessStart,
	)
	// The child is this test binary, which says whether it holds the descriptor, given the run's environment as
	// every child the run starts is. The variable is read from the environment its command was started with, since
	// the child's TestMain takes the variable before it plays its role, as cohere's main takes it before anything else.
	probe := func() string {
		command := ownChild(test, ownChildDescriptor, strconv.Itoa(descriptor))
		command.Env = append(invocation.childEnvironment(), ownChildVariable+"="+string(ownChildDescriptor))
		output, outputError := command.Output()
		if outputError != nil {
			test.Fatal(outputError)
		}
		variable := "unset"
		for _, entry := range command.Environ() {
			if value, isVerdict := strings.CutPrefix(entry, VerdictVariable+"="); isVerdict {
				variable = value
			}
		}
		return strings.TrimSpace(string(output)) + " " + variable
	}

	if before := probe(); !strings.HasPrefix(before, "open") {
		test.Fatalf("a child did not see the descriptor even before it was taken (%s), so this proves nothing", before)
	}
	file := takeRunVerdictFile(invocation)
	if file == nil {
		test.Fatal("the verdict descriptor was not taken")
	}
	// Ignored: never written.
	defer file.Close()
	if after := probe(); after != "closed unset" {
		test.Errorf(
			"a child started after the verdict descriptor was taken sees %q, want the descriptor closed and the variable unset",
			after,
		)
	}
}

// A verdict variable naming a descriptor that is not a pipe is not the dispatcher's, and nothing is written
// to it. A script that opened a log on 3 (`3>log`) and inherited the variable from somewhere would
// otherwise find a stray byte in its log. A pipe in the same place is taken, which is what makes the
// refusal mean something.
// Not parallel: it holds a descriptor open without close-on-exec, which a child another test started in the meantime
// would inherit.
func TestAVerdictDescriptorThatIsNotAPipeIsLeftAlone(test *testing.T) {
	logPath := test.TempDir() + "/log"
	log, createError := os.Create(logPath)
	if createError != nil {
		test.Fatal(createError)
	}
	// Ignored: written unbuffered, and read back by name before this close.
	defer log.Close()
	invocation := newCohereInvocation(
		testInvocation.streams,
		nil,
		[]string{VerdictVariable + "=" + strconv.Itoa(int(log.Fd()))},
		ProcessStart,
	)
	invocation.verdictFile = takeRunVerdictFile(invocation)
	if invocation.verdictFile != nil {
		test.Fatal("a regular file was taken as the verdict descriptor")
	}
	if sendVerdict(invocation, 1) {
		test.Fatal("a verdict was sent with no pipe to send it to")
	}
	if _, writeError := log.Write([]byte("still open\n")); writeError != nil {
		test.Fatalf("the regular file was closed: %v", writeError)
	}
	contents, readError := os.ReadFile(logPath)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) != "still open\n" {
		test.Errorf("the regular file holds %q, want only what its owner wrote", contents)
	}

	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: a pipe made only so there is a descriptor to name, and nothing is written through it.
	defer reader.Close()
	defer writer.Close() // Ignored: as the reader's, above.
	// A descriptor of its own for TakeVerdictFile to own and close. Handed the writer's, it would make a
	// second *os.File around one descriptor, whose finalizer closes that number again after the writer
	// has, by then most likely another test's pipe: a command's output read end closed out from under the
	// poller hangs its Wait forever (#zqsdzbq, reproduced at round 145 of a stress loop).
	descriptor, duplicateError := syscall.Dup(int(writer.Fd()))
	if duplicateError != nil {
		test.Fatal(duplicateError)
	}
	file := takeRunVerdictFile(newCohereInvocation(
		testInvocation.streams,
		nil,
		[]string{VerdictVariable + "=" + strconv.Itoa(descriptor)},
		ProcessStart,
	))
	if file == nil {
		// Ignored: the test fails on the next line whatever the close does.
		_ = syscall.Close(descriptor)
		test.Fatal("a pipe was not taken as the verdict descriptor")
	}
	// Ignored: never written.
	_ = file.Close()
}

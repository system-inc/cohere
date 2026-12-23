//go:build !windows

package driver

import (
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"

	"github.com/system-inc/cohere/internal/release/packaging"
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
		processStart,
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
		processStart,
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
		processStart,
	))
	if file == nil {
		// Ignored: the test fails on the next line whatever the close does.
		_ = syscall.Close(descriptor)
		test.Fatal("a pipe was not taken as the verdict descriptor")
	}
	// Ignored: never written.
	_ = file.Close()
}

// The npm launcher asks Node for a pipe and Node hands cohere one end of a socket pair, so a socket is taken as a
// pipe is, and the verdict arrives through it. Refused, an installed cohere would run on and never answer early,
// saying nothing of it (#r246brh).
// Not parallel: it holds descriptors open without close-on-exec, which a child another test started in the meantime
// would inherit.
func TestAVerdictSocketIsTakenAndAnswered(test *testing.T) {
	pair, socketpairError := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if socketpairError != nil {
		test.Fatal(socketpairError)
	}
	launcher := os.NewFile(uintptr(pair[0]), "launcher")
	// Ignored: only read from, and read before this close.
	defer launcher.Close()
	invocation := newCohereInvocation(
		testInvocation.streams,
		nil,
		[]string{VerdictVariable + "=" + strconv.Itoa(pair[1])},
		processStart,
	)
	invocation.verdictFile = takeRunVerdictFile(invocation)
	if invocation.verdictFile == nil {
		// Ignored: the test fails on the next line whatever the close does.
		_ = syscall.Close(pair[1])
		test.Fatal("a socket was not taken as the verdict descriptor, so an installed cohere never answers early")
	}
	if !sendVerdict(invocation, 7) {
		test.Fatal("the verdict was not sent through the socket")
	}
	verdict := make([]byte, 1)
	if _, readError := launcher.Read(verdict); readError != nil || verdict[0] != 7 {
		test.Errorf("the launcher read %d (%v), want the exit code 7", verdict[0], readError)
	}
}

// The process lets go of its stdout and stderr once the verdict is sent, once, told where the next run reads notes
// from, and a run nobody listens to keeps both, since its caller is still reading them.
// Not parallel: sendVerdict sets the process's disposition for an interrupt, as the runs beside it would see.
func TestTheStandardFilesAreReleasedOnlyOnceTheVerdictIsSent(test *testing.T) {
	var released []string
	invocation := newCohereInvocation(testInvocation.streams, nil, nil, processStart)
	invocation.notesPath = "notes"
	invocation.releaseStandardFiles = func(notesPath string) { released = append(released, notesPath) }
	if sendVerdict(invocation, 0) || len(released) != 0 {
		test.Fatalf("a run nobody listens to released its standard files, handing on %q", released)
	}
	reader, writer, pipeError := os.Pipe()
	if pipeError != nil {
		test.Fatal(pipeError)
	}
	// Ignored: nothing is read from it, and sendVerdict closes the end that is written.
	defer reader.Close()
	invocation.verdictFile = writer
	sendVerdict(invocation, 0)
	sendVerdict(invocation, 0)
	if !slices.Equal(released, []string{"notes"}) {
		test.Errorf("the standard files were released with %q, want once, with the notes' path", released)
	}
}

// What a run that has answered its caller writes to its stderr late, a crash say, is said by a later run even when a
// run in between has read the notes already: the file is emptied and never replaced, and an empty one says nothing.
func TestANoteWrittenLateIsStillSaid(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	// The last run's stderr, as releaseStandardFiles leaves it, still open while other runs start.
	late, openError := os.OpenFile(previousNotesPath(directory), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if openError != nil {
		test.Fatal(openError)
	}
	// Ignored: written unbuffered, and read back by name.
	defer late.Close()
	said := func() string {
		errorsPath := test.TempDir() + "/errors"
		errorsFile, createError := os.Create(errorsPath)
		if createError != nil {
			test.Fatal(createError)
		}
		defer errorsFile.Close() // Ignored: shown before it is read back by name.
		invocation := newCohereInvocation(newRunStreams(nil, errorsFile, errorsFile), nil, nil, processStart)
		invocation.output = outputSettings{Mode: outputVerbose}
		printPreviousNotes(invocation, directory)
		contents, readError := os.ReadFile(errorsPath)
		if readError != nil {
			test.Fatal(readError)
		}
		return string(contents)
	}
	if first := said(); first != "" {
		test.Fatalf("an empty notes file said %q", first)
	}
	for _, crash := range []string{"panic: the first", "panic: the second"} {
		if _, writeError := late.WriteString(crash + "\n"); writeError != nil {
			test.Fatal(writeError)
		}
		if next := said(); next != "note: after the last run returned, "+crash+"\n" {
			test.Errorf("the next run said %q, want %q once", next, crash)
		}
		if again := said(); again != "" {
			test.Errorf("the run after it said %q again", again)
		}
	}
}

// The npm launcher names the verdict's descriptor with the variable cohere reads. The launcher spells the name itself,
// since linking this package would put the whole compiler into every tool that stages a release, so the two are
// held together here: a name that drifted would leave every installed cohere waited for, and nothing would say so.
func TestTheNpmLauncherNamesTheVerdictVariable(test *testing.T) {
	test.Parallel()
	if handed := "env: { ...process.env, " + VerdictVariable + ": '3' }"; !strings.Contains(
		release.DispatcherLauncher(),
		handed,
	) {
		test.Errorf("the npm launcher does not hand cohere %q", handed)
	}
}

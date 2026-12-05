package process_reading

import (
	"fmt"
	"os/exec"
	"testing"
	"time"
)

// zombieAnswered is how soon Command must answer for a zombie. It is no claim of speed: a Command that read a zombie
// again as a process still finishing its exec would wait out commandLaidOut first, five times this, and this is the
// bound such a Command hits.
const zombieAnswered = 2 * time.Second

// A child that has exited and was never waited for is a zombie, whose command line reads empty as a child still
// finishing its exec does, and Command says at once that it has exited rather than reading again for a command line it
// will never lay out.
func TestAZombieReadsAsExitedWithoutWaiting(test *testing.T) {
	test.Parallel()
	exited := exec.Command("true")
	if startError := exited.Start(); startError != nil {
		test.Fatal(startError)
	}
	test.Cleanup(func() {
		// Ignored: the wait only reaps the zombie this test made, which exited as true does.
		_ = exited.Wait()
	})
	// A readiness wait under Command's own bound: true exits in microseconds, and the bound is only for one that never
	// does.
	for deadline := time.Now().Add(commandLaidOut); ; time.Sleep(commandPause) {
		_, fields, statError := statusFields(exited.Process.Pid)
		if statError != nil {
			test.Fatal(statError)
		}
		if len(fields) > 0 && fields[0] == "Z" {
			break
		}
		if time.Now().After(deadline) {
			test.Fatalf("the started true reads as %q after %s, never a zombie", fields, commandLaidOut)
		}
	}
	asked := time.Now()
	command, commandError := Command(exited.Process.Pid)
	answered := time.Since(asked)
	want := fmt.Sprintf("process %d has no command line, as an exited one has", exited.Process.Pid)
	if commandError == nil || commandError.Error() != want {
		test.Errorf("the zombie read the command line %q with %v, want %q", command, commandError, want)
	}
	// Timing assertion: the answer is two reads of /proc, and the margin is seconds over that, so a busy machine stays
	// inside it; what crosses it is a Command reading the zombie again until commandLaidOut, the branch under test.
	if answered > zombieAnswered {
		test.Errorf("the zombie was answered after %s, want within %s", answered, zombieAnswered)
	}
}

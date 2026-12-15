package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// heldShareReportVariable makes this test binary the child TestAChildUnderExecReadsTheStandardsHeldShare starts under
// `steward exec`: it writes what it reads of the standard's two held-share variables to the file named, and returns.
const heldShareReportVariable = "COHERE_DEV_HELD_SHARE_REPORT"

// A command `steward exec` starts under a token reads the held share in the steward standard's own variables, the
// token held as its one word and the cores the share is worth, so a steward of the standard's started beneath it, a
// library's verify among them, runs inside the share rather than answering `NotNow` (#hznzrag). The child is this test
// binary, so the test starts no program but its own.
func TestAChildUnderExecReadsTheStandardsHeldShare(test *testing.T) {
	test.Parallel()
	if report := os.Getenv(heldShareReportVariable); report != "" {
		said := os.Getenv(stewardPoolTokenHeldVariable) + " " + os.Getenv(stewardPoolCoresVariable) + "\n"
		if writeError := os.WriteFile(report, []byte(said), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
		return
	}
	if runtime.GOOS == "windows" {
		test.Skip("tokens are a Unix lock")
	}
	wrapper := cohereDevBinary(test)
	executable, executableError := os.Executable()
	if executableError != nil {
		test.Fatal(executableError)
	}
	report := filepath.Join(test.TempDir(), "held")
	command := exec.Command(wrapper, "exec", "--", executable,
		"-test.run=^TestAChildUnderExecReadsTheStandardsHeldShare$")
	// One token of 3 packages on 5 threads, so the cores are 15 whatever this machine holds, and nothing to borrow.
	command.Env = append(outsideThePool(os.Environ()), homeVariable+"="+privatePool(test), tokensVariable+"=1",
		packagesVariable+"=3", threadsVariable+"=5", heldShareReportVariable+"="+report)
	if output, runError := command.CombinedOutput(); runError != nil {
		test.Fatalf("steward exec ended %v:\n%s", runError, output)
	}
	said, readError := os.ReadFile(report)
	if readError != nil {
		test.Fatal(readError)
	}
	if want := stewardPoolTokenHeldValue + " " + strconv.Itoa(3*5) + "\n"; string(said) != want {
		test.Errorf("the child read the held share as %q, want %q", strings.TrimSpace(string(said)),
			strings.TrimSpace(want))
	}
}

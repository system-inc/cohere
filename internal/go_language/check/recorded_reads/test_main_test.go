package recorded_reads

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/cohere/internal/testing/test_log"
)

// childVariable, set, has childTest run as the child that hears (runChild) in place of itself: its value is the path of
// the request the parent wrote.
const childVariable = "COHERE_RECORDED_READS_CHILD"

// TestMain seals every go command this package's tests start away from the machine's Go configuration, its cache
// program, flags and go env file (own_go_cache.Seal), since a test never reads the machine's configuration.
func TestMain(suite *testing.M) {
	sealError := own_go_cache.Seal()
	if sealError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(2)
	}
	code := test_log.End(suite.Run(), os.Stderr)
	if fixtureCopiesError := fixture_copy.Remove(); fixtureCopiesError != nil {
		// Ignored: as above, the line is the whole report.
		_, _ = fmt.Fprintln(os.Stderr, fixtureCopiesError)
		os.Exit(2)
	}
	if removeError := removeHeard(); removeError != nil {
		// Ignored: as above, the line is the whole report.
		_, _ = fmt.Fprintln(os.Stderr, removeError)
		os.Exit(2)
	}
	os.Exit(code)
}

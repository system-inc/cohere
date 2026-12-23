package recorded_reads

import (
	"fmt"
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/fixture_copy"
	"github.com/system-inc/cohere/internal/testing/own_go_cache"
)

// childVariable, set, has this package's test binary run as the child that hears (runChild): its value is the path of
// the request the parent wrote.
const childVariable = "COHERE_RECORDED_READS_CHILD"

// TestMain seals every go command this package's tests start away from the machine's Go configuration, its cache
// program, flags and go env file (own_go_cache.Seal), since a test never reads the machine's configuration, and runs
// the child in place of the tests when a test of this package started it.
func TestMain(suite *testing.M) {
	sealError := own_go_cache.Seal()
	if sealError != nil {
		// Ignored: the process exits with this line as its whole report, and a write to stderr that fails has nowhere
		// else to go.
		_, _ = fmt.Fprintln(os.Stderr, sealError)
		os.Exit(2)
	}
	if request := os.Getenv(childVariable); request != "" {
		if childError := runChild(request); childError != nil {
			// Ignored: as above, the line is the child's whole report.
			_, _ = fmt.Fprintln(os.Stderr, childError)
			os.Exit(2)
		}
		os.Exit(0)
	}
	code := suite.Run()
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

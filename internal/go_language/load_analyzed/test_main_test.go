package load_analyzed

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/sealed_git"
	"github.com/system-inc/cohere/internal/testing/test_log"
)

// TestMain seals git's configuration (sealed_git), as load's own tests do: every load starts go, and every git this
// process or a child of it starts reads no configuration of the machine's.
func TestMain(tests *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	// Its log keeps only the lines go reads back, so a replay of its results takes seconds (#pp8rm6e): each load
	// type-checks the standard library from source, and go's test log records every file of it the load opens.
	os.Exit(test_log.Trim(tests.Run(), os.Stderr))
}

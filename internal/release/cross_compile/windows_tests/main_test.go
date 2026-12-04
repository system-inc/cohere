package windows_tests_test

import (
	"os"
	"testing"

	"github.com/system-inc/cohere/internal/testing/sealed_git"
)

// TestMain seals git for every test of this binary before any runs: TestEveryPackagesTestsTypeCheckForWindows reads
// the workspace (project.ReadWorkspace), whose git child would otherwise read the machine's git configuration.
func TestMain(suite *testing.M) {
	if sealError := sealed_git.Seal(); sealError != nil {
		panic(sealError)
	}
	os.Exit(suite.Run())
}

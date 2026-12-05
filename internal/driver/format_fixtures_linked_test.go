//go:build unix

package driver

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A root below a symbolic link joins the program's files under testdata as its real path does: the
// compiler's names and the walk's paths are in one form.
func TestAProgramFileUnderTestdataJoinsAtALinkedRoot(test *testing.T) {
	test.Parallel()
	real := fixturesProject(test, nil)
	// The link is above the root, as /var is above a temporary directory on macOS: the walk's root is a directory.
	linkedParent := filepath.Join(test.TempDir(), "linked")
	if linkError := os.Symlink(filepath.Dir(real), linkedParent); linkError != nil {
		test.Fatalf("linking the root's parent: %v", linkError)
	}
	linked := filepath.Join(linkedParent, filepath.Base(real))

	output, code := runCohereInProcess(test, linked, "--no-fix", "--json", "--no-cache")
	joined := strings.Contains(output, `"formatJoinedFromTestdata":1`)
	if code == 0 || !strings.Contains(output, "member.ts") || !joined {
		test.Errorf("the linked root did not join the program's file under testdata (exit %d):\n%s", code, output)
	}
}

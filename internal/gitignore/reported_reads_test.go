package gitignore

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/disk_reads_testing"
)

// The matcher asks the disk through the reads its caller handed it, so a run that may be replayed names every ignore
// file, `.git` and index it was decided by (#954wsqn).
func TestTheMatcherAsksTheDiskThroughItsReads(test *testing.T) {
	test.Parallel()
	files, globError := filepath.Glob("*.go")
	if globError != nil {
		test.Fatal(globError)
	}
	files = slices.DeleteFunc(files, func(file string) bool { return strings.HasSuffix(file, "_test.go") })
	if !slices.Contains(files, "matcher.go") {
		test.Fatalf("matcher.go is not among the package's files: %q", files)
	}
	disk_reads_testing.RequireReported(test, files...)
}

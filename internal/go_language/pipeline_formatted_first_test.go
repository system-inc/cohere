package go_language

import (
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// A file another run formats after this one read it is held as it is now (#3gfvyz0): gofmt reads the disk and finds
// nothing to do there, and the wrap after it is made from the bytes the run holds, so a run that went on holding the
// older ones would make a wrap of a file that is gone and have it refused. Here the other run's write lands between the
// project's description, which reads every file, and the fix phase. A person's save there is never held: the run judges
// the tree it read (TestALineDirectiveInAnUnsharedFileSeedsItsPackageInTheCheck).
func TestAFileAnotherRunFormattedIsHeldAsItIsNow(test *testing.T) {
	test.Parallel()

	const found = "package a\n\n// Sum adds.\nfunc Sum(left, right int) int { return left+right }\n"
	formatted := strings.Replace(found, "left+right", "left + right", 1)
	root, directory := layPackage(test, map[string]string{"a.go": found})
	request := invocation{root: root, switches: map[string]bool{}}
	described, describeError := describeProject(request)
	if describeError != nil {
		test.Fatal(describeError)
	}
	// What the description started beside its reads ends before the test and its directory do.
	test.Cleanup(described.awaitStarted)
	pipeline := &pipeline{
		request:       request,
		described:     described,
		registered:    rules.All(),
		writer:        contract.NewWriter(io.Discard),
		standardError: io.Discard,
	}
	file := filepath.Join(directory, "a.go")
	held := func() string {
		for name, contents := range pipeline.described.contents {
			if filepath.Base(name) == "a.go" {
				return string(contents)
			}
		}
		return "no bytes"
	}
	if before := held(); before != found {
		test.Fatalf("the run holds %q before the fix, want what it read", before)
	}
	writeTo(test, file, formatted)
	pipeline.runFix(true)
	if after := held(); after != formatted {
		test.Errorf("the run holds %q after the fix, want what gofmt found on disk, %q", after, formatted)
	}
	requireHolds(test, file, formatted)
	if pipeline.fix.record.FilesRewritten != 0 {
		test.Errorf("the run says it rewrote %d files, and another run did", pipeline.fix.record.FilesRewritten)
	}
}

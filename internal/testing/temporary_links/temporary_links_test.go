package temporary_links

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
)

// recordingTest stands in for a test given to Make, recording each Fatalf instead of ending the test, so a refused
// link is read as a result and the test that asked for it goes on to check nothing was made. Everything else, the
// temporary root included, is the real test's.
type recordingTest struct {
	testing.TB
	failures []string
}

// Fatalf records the failure and returns, where testing's own would end the test.
func (recording *recordingTest) Fatalf(format string, arguments ...any) {
	recording.failures = append(recording.failures, format)
}

// refusedWithin runs Make for a link that must be refused in a subtest of test named name, so the subtest's temporary
// root is the one Make reads and every directory of test's own is outside it. It hands outside, a directory of test's,
// to arrange, which returns the target and the link, and fails unless Make refused and made nothing at the link.
func refusedWithin(test *testing.T, name string, arrange func(subtest *testing.T, outside string) (string, string)) {
	test.Helper()
	outside, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the outer test's temporary directory: %v", resolveError)
	}
	test.Run(name, func(subtest *testing.T) {
		subtest.Parallel()
		target, link := arrange(subtest, outside)
		recording := &recordingTest{TB: subtest}
		Make(recording, target, link)
		if len(recording.failures) != 1 {
			subtest.Errorf("linking %s to %s failed the test %d times, want once", link, target,
				len(recording.failures))
		}
		if _, statError := os.Lstat(link); !errors.Is(statError, fs.ErrNotExist) {
			subtest.Errorf("Make refused, yet %s is there or unreadable: %v", link, statError)
		}
	})
}

// writeFile writes contents at path, failing test if it cannot.
func writeFile(test *testing.T, path string, contents string) {
	test.Helper()
	if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// A target outside the test's temporary root fails the test, and no link is made. Red with the target's check gone.
func TestATargetOutsideTheRootFails(test *testing.T) {
	test.Parallel()
	refusedWithin(test, "a target outside", func(subtest *testing.T, outside string) (string, string) {
		target := filepath.Join(outside, "target")
		writeFile(subtest, target, "outside\n")
		return target, filepath.Join(subtest.TempDir(), "link")
	})
}

// A link to a link inside the root whose own target is outside fails the test: the path given is inside, and only
// resolving it through the first link finds where it lands. Red with the target read as given instead of resolved.
func TestALinkToALinkWhoseTargetIsOutsideFails(test *testing.T) {
	test.Parallel()
	refusedWithin(test, "a link to a link outside", func(subtest *testing.T, outside string) (string, string) {
		target := filepath.Join(outside, "target")
		writeFile(subtest, target, "outside\n")
		inside := subtest.TempDir()
		hop := filepath.Join(inside, "hop")
		// The first link is the case's arrangement, made here without Make since Make would rightly refuse it.
		if linkError := os.Symlink(target, hop); linkError != nil {
			subtest.Fatal(linkError)
		}
		return hop, filepath.Join(inside, "link")
	})
}

// A link in a directory outside the root fails the test, whether the directory is outside as named or as a directory
// inside that is a link to one outside. Red with the link's directory's check gone, and the second case red with the
// directory read as given instead of resolved.
func TestALinkInADirectoryOutsideTheRootFails(test *testing.T) {
	test.Parallel()
	refusedWithin(test, "a directory outside as named", func(subtest *testing.T, outside string) (string, string) {
		target := filepath.Join(subtest.TempDir(), "target")
		writeFile(subtest, target, "inside\n")
		return target, filepath.Join(outside, "link")
	})
	refusedWithin(test, "a directory linked outside", func(subtest *testing.T, outside string) (string, string) {
		inside := subtest.TempDir()
		target := filepath.Join(inside, "target")
		writeFile(subtest, target, "inside\n")
		doorway := filepath.Join(inside, "doorway")
		// The directory link is the case's arrangement, made here without Make since Make would rightly refuse it.
		if linkError := os.Symlink(outside, doorway); linkError != nil {
			subtest.Fatal(linkError)
		}
		return target, filepath.Join(doorway, "link")
	})
}

// A link inside the root to a target inside it is made and reads through, with the link in one of the test's TempDir
// directories and the target in another, since both are below the one root testing makes for the test.
func TestALinkInsideToATargetInsideIsMadeAndReadsThrough(test *testing.T) {
	test.Parallel()
	target := filepath.Join(test.TempDir(), "target")
	writeFile(test, target, "inside\n")
	link := filepath.Join(test.TempDir(), "link")
	Make(test, target, link)
	read, readError := os.ReadFile(link)
	if readError != nil {
		test.Fatalf("reading through %s: %v", link, readError)
	}
	if string(read) != "inside\n" {
		test.Errorf("read %q through %s, want the target's %q", read, link, "inside\n")
	}
}

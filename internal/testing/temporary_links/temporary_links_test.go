package temporary_links

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/go_root"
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
	recording.failures = append(recording.failures, fmt.Sprintf(format, arguments...))
}

// refusedWithin runs makeLink, Make or MakeIntoGoRoot, for a link that must be refused in a subtest of test named
// name, so the subtest's temporary root is the one makeLink reads and every directory of test's own is outside it. It
// hands outside, a directory of test's, to arrange, which returns the target and the link.
func refusedWithin(
	test *testing.T,
	name string,
	makeLink func(testing.TB, string, string),
	arrange func(subtest *testing.T, outside string) (string, string),
) {
	test.Helper()
	outside, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the outer test's temporary directory: %v", resolveError)
	}
	test.Run(name, func(subtest *testing.T) {
		subtest.Parallel()
		target, link := arrange(subtest, outside)
		requireRefused(subtest, makeLink, target, link)
	})
}

// requireRefused runs makeLink for target and link with a recording stand-in for test, and fails test unless makeLink
// refused once and made nothing at the link.
func requireRefused(test *testing.T, makeLink func(testing.TB, string, string), target string, link string) {
	test.Helper()
	recording := &recordingTest{TB: test}
	makeLink(recording, target, link)
	if len(recording.failures) != 1 {
		test.Errorf("linking %s to %s failed the test %d times, want once: %q", link, target, len(recording.failures),
			recording.failures)
	}
	if _, statError := os.Lstat(link); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the link was refused, yet %s is there or unreadable: %v", link, statError)
	}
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
	refusedWithin(test, "a target outside", Make, func(subtest *testing.T, outside string) (string, string) {
		target := filepath.Join(outside, "target")
		writeFile(subtest, target, "outside\n")
		return target, filepath.Join(subtest.TempDir(), "link")
	})
}

// A link to a link inside the root whose own target is outside fails the test: the path given is inside, and only
// resolving it through the first link finds where it lands. Red with the target read as given instead of resolved.
func TestALinkToALinkWhoseTargetIsOutsideFails(test *testing.T) {
	test.Parallel()
	refusedWithin(test, "a link to a link outside", Make, func(subtest *testing.T, outside string) (string, string) {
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
	refusedWithin(test, "a directory outside", Make, func(subtest *testing.T, outside string) (string, string) {
		target := filepath.Join(subtest.TempDir(), "target")
		writeFile(subtest, target, "inside\n")
		return target, filepath.Join(outside, "link")
	})
	refusedWithin(test, "a directory linked outside", Make, func(subtest *testing.T, outside string) (string, string) {
		inside := subtest.TempDir()
		target := filepath.Join(inside, "target")
		writeFile(subtest, target, "inside\n")
		outward := filepath.Join(inside, "outward")
		// The directory link is the case's arrangement, made here without Make since Make would rightly refuse it.
		if linkError := os.Symlink(outside, outward); linkError != nil {
			subtest.Fatal(linkError)
		}
		return target, filepath.Join(outward, "link")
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

// A relative target is read from the link's directory, as the system reads the link, not from the working directory.
// The target here, read from a working directory deep inside the root, lands on a file inside it, and read from the
// link's directory climbs out to a file outside, so the link is refused. Red with the target read from the working
// directory, which would make a link the system then reads outside the root.
// Not parallel: its subtest changes the process's working directory, which testing allows only under no parallel test.
func TestARelativeTargetIsReadFromTheLinksDirectory(test *testing.T) {
	outside, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatalf("resolving the outer test's temporary directory: %v", resolveError)
	}
	outsideTarget := filepath.Join(outside, "target")
	writeFile(test, outsideTarget, "outside\n")
	// Not parallel: it changes the process's working directory.
	test.Run("from a deeper working directory", func(subtest *testing.T) {
		inside, insideError := filepath.EvalSymlinks(subtest.TempDir())
		if insideError != nil {
			subtest.Fatalf("resolving the subtest's temporary directory: %v", insideError)
		}
		relative, relativeError := filepath.Rel(inside, outsideTarget)
		if relativeError != nil {
			subtest.Fatal(relativeError)
		}
		// relative climbs out of inside and names the outer test's file from there. A working directory as many
		// levels below inside reads the same text as the remainder below inside, which gets a file of its own.
		separator := string(filepath.Separator)
		remainder, climbs := relative, 0
		for strings.HasPrefix(remainder, ".."+separator) {
			remainder, climbs = strings.TrimPrefix(remainder, ".."+separator), climbs+1
		}
		working := inside
		for depth := range climbs {
			working = filepath.Join(working, fmt.Sprintf("depth-%d", depth))
		}
		decoy := filepath.Join(inside, remainder)
		for _, directory := range []string{working, filepath.Dir(decoy)} {
			if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
				subtest.Fatal(makeError)
			}
		}
		writeFile(subtest, decoy, "inside\n")
		subtest.Chdir(working)
		requireRefused(subtest, Make, relative, filepath.Join(inside, "link"))
	})
}

// sourceOfErrors is the errors package's source in the Go toolchain's root, a directory every toolchain holds.
func sourceOfErrors(test *testing.T) string {
	test.Helper()
	return filepath.Join(go_root.GoRoot(test), "src", "errors")
}

// A link in the test's root to a directory of the Go toolchain's root is made and reads through. Red with the
// toolchain's root swapped for the test's temporary root, or with the link not made.
func TestALinkIntoTheGoRootIsMadeAndReadsThrough(test *testing.T) {
	test.Parallel()
	link := filepath.Join(test.TempDir(), "errors")
	MakeIntoGoRoot(test, sourceOfErrors(test), link)
	if _, statError := os.Stat(filepath.Join(link, "errors.go")); statError != nil {
		test.Errorf("reading errors.go through %s: %v", link, statError)
	}
}

// A link into the Go toolchain's root to a target outside it fails the test, even a target inside the test's own
// temporary root, which Make would allow. Red with the target's check gone or read against the temporary root.
func TestALinkIntoTheGoRootToATargetOutsideItFails(test *testing.T) {
	test.Parallel()
	target := filepath.Join(test.TempDir(), "target")
	writeFile(test, target, "inside\n")
	requireRefused(test, MakeIntoGoRoot, target, filepath.Join(test.TempDir(), "link"))
}

// A link into the Go toolchain's root in a directory outside the test's temporary root fails the test, as Make's does.
// Red with the link's directory's check gone.
func TestALinkIntoTheGoRootInADirectoryOutsideTheRootFails(test *testing.T) {
	test.Parallel()
	refusedWithin(test, "outside the root", MakeIntoGoRoot, func(subtest *testing.T, outside string) (string, string) {
		return sourceOfErrors(subtest), filepath.Join(outside, "link")
	})
}

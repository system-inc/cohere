package typescript_fixtures

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A copy is a folder of the test's own, outside the package and so outside the repository, holding the fixture's
// files byte for byte. A Copy that handed back the fixture in place, as the helpers it replaced did, would key every
// package that builds from it on the repository's root again (#zexes7a), and this goes red on it.
func TestACopyIsOutsideThePackageAndHoldsTheFixture(test *testing.T) {
	test.Parallel()
	copied := Copy(test, filepath.Join("testdata", "copied"))
	if !filepath.IsAbs(copied) {
		test.Fatalf("the copy %s is not an absolute path, so a program cannot be built from it", copied)
	}
	// Getwd reads the package's folder, never its parents.
	workingDirectory, workingDirectoryError := os.Getwd()
	if workingDirectoryError != nil {
		test.Fatal(workingDirectoryError)
	}
	if relative, relativeError := filepath.Rel(workingDirectory, copied); relativeError == nil &&
		!strings.HasPrefix(relative, "..") {
		test.Fatalf("the copy %s is inside the package's folder, so a program built from it reads the repository",
			copied)
	}

	want := map[string]string{}
	walkError := fs.WalkDir(os.DirFS(filepath.Join("testdata", "copied")), ".",
		func(path string, entry fs.DirEntry, entryError error) error {
			if entryError != nil || entry.IsDir() {
				return entryError
			}
			text, readError := os.ReadFile(filepath.Join("testdata", "copied", path))
			want[path] = string(text)
			return readError
		})
	if walkError != nil {
		test.Fatal(walkError)
	}
	if len(want) != 2 {
		test.Fatalf("the fixture holds %d files, want its 2, so the comparison below proves less than it says",
			len(want))
	}
	for path, text := range want {
		got, readError := os.ReadFile(filepath.Join(copied, filepath.FromSlash(path)))
		if readError != nil || string(got) != text {
			test.Errorf("the copy's %s reads %q (error %v), want the fixture's %q", path, got, readError, text)
		}
	}
}

// Copy takes a fixture by its name relative to the package, since resolving an absolute one looks at every directory
// above it.
func TestCopyRefusesAnAbsoluteFixture(test *testing.T) {
	test.Parallel()
	recorder := &fatalRecorder{TB: test}
	func() {
		defer func() { _ = recover() }()
		Copy(recorder, filepath.Join(test.TempDir(), "fixture"))
	}()
	if !recorder.failed {
		test.Error("Copy took an absolute fixture without failing the test")
	}
}

// fatalRecorder notes a Fatalf rather than ending the test, so a test can see that Copy refused.
type fatalRecorder struct {
	testing.TB
	failed bool
}

func (recorder *fatalRecorder) Fatalf(string, ...any) {
	recorder.failed = true
	panic("fatal")
}

// Helper marks nothing: the recorder reports no line of its own, so there is no frame to skip.
func (recorder *fatalRecorder) Helper() {
	// Nothing to mark, as above.
}

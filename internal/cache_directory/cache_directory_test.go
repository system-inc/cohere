package cache_directory

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/gitignore"
)

// untracked is every file under root that git would show as untracked, read through the gitignore matcher rather
// than git: root holds no `.git`, so nothing is tracked, and a file shows unless the ignore files from root down
// exclude it. The matcher reads only root's tree, never git's global or system ignore files, so nothing outside the
// test decides what is ignored.
func untracked(test *testing.T, root string) []string {
	test.Helper()
	matcher, newMatcherError := gitignore.New(root)
	if newMatcherError != nil {
		test.Fatal(newMatcherError)
	}
	var paths []string
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil || entry.IsDir() {
			return walkError
		}
		relativePath, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		ignored, _, ignoredPathError := matcher.IgnoredPath(filepath.ToSlash(relativePath), false)
		if ignoredPathError != nil {
			return ignoredPathError
		}
		if !ignored {
			paths = append(paths, filepath.ToSlash(relativePath))
		}
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return paths
}

// TestACacheDirectoryItMadeIgnoresItself: in a tree whose rules say nothing of `.cache/`, a cache directory Make
// created, and files a run then writes in it, show nothing untracked. The control is the same tree without the ignore
// file, where the cache shows, so the empty answer is the file's doing.
func TestACacheDirectoryItMadeIgnoresItself(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	directory := Of(root)
	if makeError := Make(directory); makeError != nil {
		test.Fatal(makeError)
	}
	for _, name := range []string{"findings.gob", "go/ab/abcdef", "swift/build.db"} {
		path := filepath.Join(directory, filepath.FromSlash(name))
		if createDirectoryError := os.MkdirAll(filepath.Dir(path), 0o755); createDirectoryError != nil {
			test.Fatal(createDirectoryError)
		}
		if writeError := os.WriteFile(path, []byte("cached"), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	if paths := untracked(test, root); len(paths) != 0 {
		test.Errorf("a cache directory Make created shows as untracked: %v", paths)
	}

	contents, readError := os.ReadFile(filepath.Join(directory, ignoreFileName))
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) != IgnoreFileContents {
		test.Errorf("the ignore file holds %q, want %q", contents, IgnoreFileContents)
	}

	if removeError := os.Remove(filepath.Join(directory, ignoreFileName)); removeError != nil {
		test.Fatal(removeError)
	}
	if paths := untracked(test, root); !slices.Contains(paths, ".cache/cohere/findings.gob") {
		test.Errorf("without the ignore file the cache does not show as untracked, so this proves nothing: %v", paths)
	}
}

// TestADirectoryThatWasThereGetsNoIgnoreFile: Make writes the file only when it created the directory. One that was
// there already, as an older cohere made it, is left as it is, even with no file of its own.
func TestADirectoryThatWasThereGetsNoIgnoreFile(test *testing.T) {
	test.Parallel()
	directory := Of(test.TempDir())
	if createDirectoryError := os.MkdirAll(directory, 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if makeError := Make(directory); makeError != nil {
		test.Fatal(makeError)
	}
	if _, statError := os.Lstat(filepath.Join(directory, ignoreFileName)); !os.IsNotExist(statError) {
		test.Errorf("Make wrote an ignore file in a directory it did not create (%v)", statError)
	}
}

// TestTheIgnoreFileIsNeverWrittenOverOneThatIsThere: the file is created exclusively, so one there already keeps its
// bytes.
func TestTheIgnoreFileIsNeverWrittenOverOneThatIsThere(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	path := filepath.Join(directory, ignoreFileName)
	if writeError := os.WriteFile(path, []byte("!keep\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if writeIgnoreFileError := writeIgnoreFile(directory); writeIgnoreFileError != nil {
		test.Fatal(writeIgnoreFileError)
	}
	if contents, readError := os.ReadFile(path); readError != nil || string(contents) != "!keep\n" {
		test.Errorf("the ignore file there was written over: %q (%v)", contents, readError)
	}
}

// TestAFileWhereTheDirectoryGoesIsAnError: a file at the cache directory's path is said, not taken for the directory.
func TestAFileWhereTheDirectoryGoesIsAnError(test *testing.T) {
	test.Parallel()
	directory := Of(test.TempDir())
	if createDirectoryError := os.MkdirAll(filepath.Dir(directory), 0o755); createDirectoryError != nil {
		test.Fatal(createDirectoryError)
	}
	if writeError := os.WriteFile(directory, nil, 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if makeError := Make(directory); makeError == nil {
		test.Error("Make took a file for the cache directory")
	}
}

// TestCohereSwiftWritesTheSameBytes: cohere-swift makes the directory with its own CacheDirectory, which must
// write exactly IgnoreFileContents, so whichever language creates the directory leaves the same file.
func TestCohereSwiftWritesTheSameBytes(test *testing.T) {
	test.Parallel()
	source, readError := os.ReadFile(filepath.Join(
		"..", "..", "swift_language", "Sources", "CohereSwift", "Pipeline", "CacheDirectory.swift",
	))
	if readError != nil {
		test.Fatal(readError)
	}
	// Go's quoting of these bytes is Swift's too: printable ASCII, an apostrophe, and `\n`.
	want := "static let ignoreFileContents = " + strconv.Quote(IgnoreFileContents) + "\n"
	if !strings.Contains(string(source), want) {
		test.Errorf("CacheDirectory.swift does not hold %q", want)
	}
}

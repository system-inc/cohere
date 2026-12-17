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
	directory := For(root, ".")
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
	directory := For(test.TempDir(), ".")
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
	directory := For(test.TempDir(), ".")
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

// TestEveryProjectsCacheIsInTheRunRootsFolder: the root keeps `.cache/cohere`, and every other project its path from
// the root under `projects/`, so the run's caches are one folder (#f2dnhaz).
func TestEveryProjectsCacheIsInTheRunRootsFolder(test *testing.T) {
	test.Parallel()
	runRoot := filepath.Join(string(filepath.Separator), "work", "repository")
	for _, row := range []struct {
		project string
		want    string
	}{
		{".", filepath.Join(runRoot, ".cache", "cohere")},
		{"swift_language", filepath.Join(runRoot, ".cache", "cohere", "projects", "swift_language")},
		{
			"tools/scroll-probe/App",
			filepath.Join(runRoot, ".cache", "cohere", "projects", "tools", "scroll-probe", "App"),
		},
		{"tools/./probe/", filepath.Join(runRoot, ".cache", "cohere", "projects", "tools", "probe")},
	} {
		if got := For(runRoot, row.project); got != row.want {
			test.Errorf("For(%s, %q) is %s, want %s", runRoot, row.project, got, row.want)
		}
	}
}

// TestEachRuntimeHasADirectoryOfItsOwn: a runtime of the project's own settings keeps `runtimes/<name>`, and a nested
// repository's the repository's path in its directory's name, so no runtime's directory is another's, or inside one:
// a repository at `Node` is not the runtime Node's, and two paths that differ in a slash alone are two (#zbed9xx).
func TestEachRuntimeHasADirectoryOfItsOwn(test *testing.T) {
	test.Parallel()
	project := filepath.Join(string(filepath.Separator), "work", "repository", ".cache", "cohere")
	runtimes := filepath.Join(project, "runtimes")
	seen := map[string]string{}
	for _, row := range []struct {
		repository string
		name       string
		want       string
	}{
		{"", "Node", filepath.Join(runtimes, "Node")},
		{"", "WebBrowser", filepath.Join(runtimes, "WebBrowser")},
		{"libraries/base", "Node", filepath.Join(runtimes, "Node@libraries%2Fbase")},
		{"Node", "Web", filepath.Join(runtimes, "Web@Node")},
		{"libraries%2Fbase", "Node", filepath.Join(runtimes, "Node@libraries%252Fbase")},
		{"a@b", "Node", filepath.Join(runtimes, "Node@a%40b")},
		{"a b", "Node", filepath.Join(runtimes, "Node@a+b")},
		{"a+b", "Node", filepath.Join(runtimes, "Node@a%2Bb")},
	} {
		got := Runtime(project, row.repository, row.name)
		if got != row.want {
			test.Errorf("Runtime(%s, %q, %q) is %s, want %s", project, row.repository, row.name, got, row.want)
		}
		if filepath.Dir(got) != runtimes {
			test.Errorf("Runtime(%s, %q, %q) is %s, not one directory in %s", project, row.repository, row.name, got,
				runtimes)
		}
		if other, taken := seen[got]; taken {
			test.Errorf("%q and %s share %s", row.repository+": "+row.name, other, got)
		}
		seen[got] = row.repository + ": " + row.name
	}
}

// TestAProjectOutsideTheRunRootIsRefused: a project that would name a folder outside the run root's is no path
// discovery gives, and For refuses it rather than name one.
func TestAProjectOutsideTheRunRootIsRefused(test *testing.T) {
	test.Parallel()
	for _, project := range []string{"..", "../elsewhere", "tools/../../elsewhere", "/work/elsewhere", ""} {
		test.Run(project, func(test *testing.T) {
			test.Parallel()
			defer func() {
				if recover() == nil {
					test.Errorf("For took the project %q", project)
				}
			}()
			For(test.TempDir(), project)
		})
	}
}

// TestAHandedDirectoryIsUsedAndARunWithoutOneIsItsOwnRoot: a directory a parent handed is the run's, a run handed none
// keeps its own root's, and a relative one is refused, never read against a working directory.
func TestAHandedDirectoryIsUsedAndARunWithoutOneIsItsOwnRoot(test *testing.T) {
	test.Parallel()
	root := filepath.Join(string(filepath.Separator), "work", "repository", "swift_language")
	handed := filepath.Join(string(filepath.Separator), "work", "repository", ".cache", "cohere", "projects",
		"swift_language")
	if got, handedError := Handed(root, handed); handedError != nil || got != handed {
		test.Errorf("Handed(%s, %s) is %s (%v), want the handed directory", root, handed, got, handedError)
	}
	if got, handedError := Handed(root, ""); handedError != nil || got != For(root, ".") {
		test.Errorf("Handed(%s, \"\") is %s (%v), want the root's own %s", root, got, handedError, For(root, "."))
	}
	if got, handedError := Handed(root, filepath.Join(".cache", "cohere")); handedError == nil {
		test.Errorf("Handed took a relative directory, as %s", got)
	}
}

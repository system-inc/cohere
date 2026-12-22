package disk_reads

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	"github.com/system-inc/cohere/internal/testing/temporary_links"
)

// writtenTree is a temporary directory, its links resolved, holding a file, a directory with a file in it, one named
// testdata, and a link to each kind of thing a link can lead to.
func writtenTree(test *testing.T) string {
	test.Helper()
	root, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	for _, directory := range []string{"directory/inner", "directory/testdata"} {
		if makeError := os.MkdirAll(filepath.Join(root, directory), 0o755); makeError != nil {
			test.Fatal(makeError)
		}
	}
	for _, file := range []string{"file", "nothing", "directory/inside", "directory/testdata/skipped"} {
		if writeError := os.WriteFile(filepath.Join(root, file), []byte(file), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	for link, target := range map[string]string{
		"to-directory": "directory", "to-file": "file", "to-nothing": "nothing",
	} {
		temporary_links.Make(test, filepath.Join(root, target), filepath.Join(root, link))
	}
	// Gone once its link is made, which links only to what is there.
	if removeError := os.Remove(filepath.Join(root, "nothing")); removeError != nil {
		test.Fatal(removeError)
	}
	return root
}

// second is the error of a question that answers with something beside it.
func second[Answer any](_ Answer, askError error) error {
	return askError
}

// Each question is kept under what came back, never under what was hoped for: a file read, a file only found, a
// directory listed, one only asked about, and a path that is not there, below a directory or below a file, where the
// file is what says so. A link is what it leads to, and one that leads nowhere a file, which no run cache can sign.
func TestEachQuestionIsNamedByItsAnswer(test *testing.T) {
	test.Parallel()
	if runtime.GOOS == "windows" {
		test.Skip("a link needs a privilege on Windows")
	}
	root := writtenTree(test)
	at := func(paths ...string) []string {
		var absolute []string
		for _, path := range paths {
			absolute = append(absolute, filepath.Join(root, path))
		}
		return absolute
	}
	for _, question := range []struct {
		name string
		ask  func(reads *Reads) error
		want Named
		// fails is whether the answer is an error.
		fails bool
	}{
		{"a file read", func(reads *Reads) error { return second(reads.ReadFile(root + "/directory/../file")) },
			Named{Files: at("file")}, false},
		{"a missing file read", func(reads *Reads) error { return second(reads.ReadFile(root + "/missing")) },
			Named{Absent: at("missing")}, true},
		{"a directory read as a file", func(reads *Reads) error { return second(reads.ReadFile(root + "/directory")) },
			Named{Probed: at("directory")}, true},
		{"a file looked for", func(reads *Reads) error { return second(reads.Lstat(root + "/file")) },
			Named{Files: at("file")}, false},
		{"a directory looked for", func(reads *Reads) error { return second(reads.Stat(root + "/directory")) },
			Named{Probed: at("directory")}, false},
		{"a path below a file", func(reads *Reads) error { return second(reads.Lstat(root + "/file/below/it")) },
			Named{Files: at("file")}, true},
		{"a directory listed", func(reads *Reads) error { return second(reads.ReadDirectory(root + "/directory")) },
			Named{Directories: at("directory")}, false},
		{"a missing directory listed", func(reads *Reads) error {
			return second(reads.ReadDirectory(root + "/missing"))
		}, Named{Absent: at("missing")}, true},
		{"a directory asked about, then listed", func(reads *Reads) error {
			return errors.Join(second(reads.Lstat(root+"/directory")), second(reads.ReadDirectory(root+"/directory")))
		}, Named{Directories: at("directory")}, false},
		{"a link to a directory", func(reads *Reads) error { return second(reads.Lstat(root + "/to-directory")) },
			Named{Probed: at("to-directory")}, false},
		{"a link to a file resolved", func(reads *Reads) error { return second(reads.EvalSymlinks(root + "/to-file")) },
			Named{Files: at("to-file")}, false},
		{"a link to nothing resolved", func(reads *Reads) error {
			return second(reads.EvalSymlinks(root + "/to-nothing"))
		}, Named{Files: at("to-nothing")}, true},
		{"a walk that skips a directory", func(reads *Reads) error {
			return reads.WalkDirectory(root+"/directory", func(path string, entry fs.DirEntry, _ error) error {
				if entry.Name() == "testdata" {
					return fs.SkipDir
				}
				return nil
			})
		}, Named{Directories: at("directory", "directory/inner")}, false},
	} {
		reads := New()
		// A question about what is there answers, and one about what is not fails, as the disk itself has it.
		if askError := question.ask(reads); (askError != nil) != question.fails {
			test.Errorf("%s answers %v, want an error %t", question.name, askError, question.fails)
		}
		want := question.want
		want.IndexWalks = []IndexWalk{}
		if got := reads.Named(); !sameNamed(got, want) {
			test.Errorf("%s is named %+v, want %+v", question.name, got, want)
		}
	}
}

// sameNamed reports whether two lists of names are the same, an empty list and a nil one alike.
func sameNamed(left Named, right Named) bool {
	for _, lists := range [][2][]string{
		{left.Files, right.Files}, {left.Directories, right.Directories}, {left.Probed, right.Probed},
		{left.Absent, right.Absent},
	} {
		if len(lists[0]) != len(lists[1]) || (len(lists[0]) > 0 && !reflect.DeepEqual(lists[0], lists[1])) {
			return false
		}
	}
	return len(left.IndexWalks) == len(right.IndexWalks) &&
		(len(left.IndexWalks) == 0 || reflect.DeepEqual(left.IndexWalks, right.IndexWalks))
}

// An index read for two walks of one repository is held to the nearest directory holding both, whichever came first,
// since one walk's directory alone would leave what the index decides for the other unwatched. An index that is not
// there is absent and has nothing to be held to.
func TestAnIndexIsHeldToEveryWalkItWasReadFor(test *testing.T) {
	test.Parallel()
	root := writtenTree(test)
	index := filepath.Join(root, "file")
	for _, walk := range []struct {
		first, second, want string
	}{
		{"a/b", "a/c", "a"},
		{"a", "a/c", "a"},
		{"a/c", "a", "a"},
		{"a/b", "a/bc", "a"},
		{"a", "b", "."},
		{".", "a", "."},
	} {
		reads := New()
		reads.NameIndex(index, root, filepath.Join(root, walk.first))
		reads.NameIndex(index, root, filepath.Join(root, walk.second))
		want := []IndexWalk{{Index: index, Repository: root, Directory: filepath.Join(root, walk.want)}}
		if got := reads.Named().IndexWalks; !reflect.DeepEqual(got, want) {
			test.Errorf("read for %s and %s, the index is held to %+v, want %+v", walk.first, walk.second, got, want)
		}
	}
	// Two repositories read one index, and a third walk of the first does not bring its scope back.
	shared := New()
	for _, repository := range []string{"first", "second", "first"} {
		shared.NameIndex(index, filepath.Join(root, repository), filepath.Join(root, repository))
	}
	if named := shared.Named(); len(named.IndexWalks) != 0 || !reflect.DeepEqual(named.Files, []string{index}) {
		test.Errorf("an index two repositories read is named %+v, want it held to its bytes alone", named)
	}
	missing := New()
	missing.NameIndex(filepath.Join(root, "missing"), root, root)
	if named := missing.Named(); len(named.IndexWalks) != 0 || len(named.Absent) != 1 {
		test.Errorf("a missing index is named %+v, want it absent alone", named)
	}
}

// A nil Reads answers as one that names does, and names nothing.
func TestANilReadsAsksTheSame(test *testing.T) {
	test.Parallel()
	root := writtenTree(test)
	var unnamed *Reads
	contents, readError := unnamed.ReadFile(filepath.Join(root, "file"))
	if readError != nil || string(contents) != "file" {
		test.Errorf("the file reads %q, %v", contents, readError)
	}
	if _, statError := unnamed.Lstat(filepath.Join(root, "missing")); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("a missing path's look is %v, want one that says it is not there", statError)
	}
	if entries, listError := unnamed.ReadDirectory(filepath.Join(root, "directory")); listError != nil ||
		len(entries) != 3 {
		test.Errorf("the directory lists %d entries, %v, want 3", len(entries), listError)
	}
	unnamed.Name(root)
	unnamed.NameIndex(filepath.Join(root, "file"), root, root)
	if named := unnamed.Named(); !reflect.DeepEqual(named, Named{}) {
		test.Errorf("a nil Reads names %+v", named)
	}
}

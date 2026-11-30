package guard

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
)

// A guard that reads the tree reads only what it judges (#a7n5308): an integration keys guard on what its test log
// shows it read, so a stat of a Markdown file beside the rule packages, or of every script under internal/lint, is a
// rerun on an edit nothing here judges. These finders read directories and the Go files they name, and never open or
// stat any other entry.

// goFilesBelow is every .go file depth directories below base, as base/a/b.go for a depth of 1 and base/a/b/c.go for 2,
// sorted as filepath.Glob sorts them, test files included. It reads only base's directories: filepath.Glob of
// base/*/*.go stats every entry it matches at the first level, a CLAUDE.md beside the rule packages among them.
func goFilesBelow(test *testing.T, base string, depth int) []string {
	test.Helper()
	found, findError := goFilesAtDepth(os.DirFS(base), depth)
	if findError != nil {
		test.Fatalf("listing the .go files %d directories below %s: %v", depth, base, findError)
	}
	paths := make([]string, len(found))
	for index, name := range found {
		paths[index] = filepath.Join(base, filepath.FromSlash(name))
	}
	return paths
}

// goFilesAtDepth is goFilesBelow in fsys, each name relative to its root: a directory's entries are read, and only an
// entry that is a directory is read below, by the type its listing gives, so no other entry is opened or statted.
func goFilesAtDepth(fsys fs.FS, depth int) ([]string, error) {
	directories := []string{"."}
	for range depth {
		var next []string
		for _, directory := range directories {
			entries, readError := fs.ReadDir(fsys, directory)
			if readError != nil {
				return nil, readError
			}
			for _, entry := range entries {
				if entry.IsDir() {
					next = append(next, path.Join(directory, entry.Name()))
				}
			}
		}
		directories = next
	}
	var found []string
	for _, directory := range directories {
		entries, readError := fs.ReadDir(fsys, directory)
		if readError != nil {
			return nil, readError
		}
		for _, entry := range entries {
			if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
				found = append(found, path.Join(directory, entry.Name()))
			}
		}
	}
	return found, nil
}

// goSourceFilesUnder is every non-test .go file at any depth under root, read by a walk of root's directories that
// opens and stats nothing else: filepath.Walk stats every entry, so it keyed this guard on each script, stylesheet and
// Markdown file under internal/lint.
func goSourceFilesUnder(test *testing.T, root string) []string {
	test.Helper()
	found, findError := goSourceFilesIn(os.DirFS(root))
	if findError != nil {
		test.Fatalf("walking %s: %v", root, findError)
	}
	paths := make([]string, len(found))
	for index, name := range found {
		paths[index] = filepath.Join(root, filepath.FromSlash(name))
	}
	return paths
}

// goSourceFilesIn is goSourceFilesUnder in fsys, each name relative to its root.
func goSourceFilesIn(fsys fs.FS) ([]string, error) {
	var found []string
	walkError := fs.WalkDir(fsys, ".", func(name string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			return pathError
		}
		if !entry.IsDir() && strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, "_test.go") {
			found = append(found, name)
		}
		return nil
	})
	return found, walkError
}

// recordedReads is a file system that keeps each name it is asked to open, stat or list, so a test can show a finder
// touched no name it doesn't judge.
type recordedReads struct {
	fsys  fstest.MapFS
	mutex sync.Mutex
	asked []string
}

func (reads *recordedReads) ask(name string) {
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	reads.asked = append(reads.asked, name)
}

func (reads *recordedReads) Open(name string) (fs.File, error) {
	reads.ask(name)
	return reads.fsys.Open(name)
}

func (reads *recordedReads) Stat(name string) (fs.FileInfo, error) {
	reads.ask(name)
	return reads.fsys.Stat(name)
}

func (reads *recordedReads) ReadDir(name string) ([]fs.DirEntry, error) {
	reads.ask(name)
	return reads.fsys.ReadDir(name)
}

// untouchable is a tree a finder may read only the directories and Go files of: rule packages a and b, a Markdown
// file and a script beside them and inside one, and a Go file a level too deep for a depth of 1.
func untouchable() fstest.MapFS {
	return fstest.MapFS{
		"CLAUDE.md":      {Data: []byte("# rules\n")},
		"tools.sh":       {Data: []byte("echo\n")},
		"a/rule.go":      {Data: []byte("package a\n")},
		"a/rule_test.go": {Data: []byte("package a\n")},
		"a/notes.md":     {Data: []byte("notes\n")},
		"a/deeper/x.go":  {Data: []byte("package deeper\n")},
		"b/rule.go":      {Data: []byte("package b\n")},
	}
}

// Each finder names exactly the Go files it is for, in Glob's order, and opens, stats or lists nothing but directories
// and those files' directories: never the Markdown file or the script, wherever they sit (#a7n5308).
func TestTheFindersReadOnlyDirectoriesAndGoFiles(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		find  func(fsys fs.FS) ([]string, error)
		want  []string
		asked []string
	}{
		{
			name:  "rule files a level down",
			find:  func(fsys fs.FS) ([]string, error) { return goFilesAtDepth(fsys, 1) },
			want:  []string{"a/rule.go", "a/rule_test.go", "b/rule.go"},
			asked: []string{".", "a", "b"},
		},
		{
			name:  "rule files two levels down",
			find:  func(fsys fs.FS) ([]string, error) { return goFilesAtDepth(fsys, 2) },
			want:  []string{"a/deeper/x.go"},
			asked: []string{".", "a", "b", "a/deeper"},
		},
		{
			name:  "source files at any depth",
			find:  goSourceFilesIn,
			want:  []string{"a/deeper/x.go", "a/rule.go", "b/rule.go"},
			asked: []string{".", "a", "a/deeper", "b"},
		},
	} {
		reads := &recordedReads{fsys: untouchable()}
		found, findError := row.find(reads)
		if findError != nil {
			test.Fatalf("%s: %v", row.name, findError)
		}
		if !slices.Equal(found, row.want) {
			test.Errorf("%s found %v, want %v", row.name, found, row.want)
		}
		// fs.WalkDir stats its root before it lists it; a stat of a directory judges only its own entry set.
		asked := slices.DeleteFunc(slices.Clone(reads.asked), func(name string) bool { return name == "." })
		if want := slices.DeleteFunc(slices.Clone(row.asked), func(name string) bool { return name == "." }); !slices.
			Equal(asked, want) {
			test.Errorf("%s asked for %v, want only the directories %v", row.name, reads.asked, row.asked)
		}
	}
}

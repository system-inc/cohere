package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// opensInFinder writes folderNotes into each of folders, beneath the worktree at path, as Finder does as it shows one.
func opensInFinder(test *testing.T, path string, folders ...string) {
	test.Helper()
	for _, folder := range folders {
		writeFixtureFile(test, filepath.Join(path, folder, folderNotes), "how a window looked\n")
	}
}

// A worktree nobody has touched for a week is archived though Finder has shown its folders since, today (#trdzxfh), and
// comes back with its draft.
func TestAWorktreeOnlyFinderTouchedIsArchived(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	path := fixture.makeDraft("shown")
	fixture.ageWhole(path, 8*24*time.Hour)
	opensInFinder(test, path, ".", "notes")
	fixture.asksToArchive("shown", 0)
	if _, said, code := fixture.namedWorktree(fixture.repository, "shown"); code != 0 {
		test.Fatalf("bringing it back exited %d:\n%s", code, said)
	}
	draft, readError := os.ReadFile(filepath.Join(path, "notes", "draft.txt"))
	if readError != nil || string(draft) != "work in progress in shown\n" {
		test.Errorf("its draft came back as %q (%v)", draft, readError)
	}
}

// What a person does in a folder Finder has shown still counts: a file changed, one added, and one taken out, which
// leaves only the folder's time.
func TestWorkInAFolderFinderHasShownStillCounts(test *testing.T) {
	test.Parallel()
	fixture := newArchiveFixture(test)
	for name, work := range map[string]func(notes string) error{
		"changed": func(notes string) error {
			return os.WriteFile(filepath.Join(notes, "draft.txt"), []byte("changed\n"), 0o644)
		},
		"added": func(notes string) error {
			return os.WriteFile(filepath.Join(notes, "more.txt"), []byte("more\n"), 0o644)
		},
		"deleted": func(notes string) error {
			if removeError := os.Remove(filepath.Join(notes, "draft.txt")); removeError != nil {
				return removeError
			}
			// As if a second later, which a test needn't wait for.
			later := time.Now().Add(time.Second)
			return os.Chtimes(notes, later, later)
		},
	} {
		path := fixture.makeDraft(name)
		fixture.ageWhole(path, 8*24*time.Hour)
		opensInFinder(test, path, ".", "notes")
		if workError := work(filepath.Join(path, "notes")); workError != nil {
			test.Fatal(workError)
		}
		if said := fixture.asksToArchive(name, 2); !strings.Contains(said, " was touched within a week") ||
			strings.Contains(said, folderNotes+" was touched") {
			test.Errorf("a draft with a file %s beside Finder's is refused for another reason:\n%s", name, said)
		}
	}
}

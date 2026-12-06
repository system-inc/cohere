package fixture_copy

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// testCopies is copies of the test's own, made under a temporary folder of the test's, and removed when the test
// ends, before testing removes that folder, which it could not do while the copies are write-protected.
func testCopies(test *testing.T) *copies {
	test.Helper()
	held := &copies{temporary: test.TempDir()}
	test.Cleanup(func() {
		if removeError := held.remove(); removeError != nil {
			test.Errorf("removing the test's fixture copies: %v", removeError)
		}
	})
	return held
}

// writeTree writes each file of files, by slash-separated path, under root, making the folders it needs, and gives
// it the mode its entry names.
func writeTree(test *testing.T, root string, files map[string]fs.FileMode, contents string) {
	test.Helper()
	for _, name := range slices.Sorted(maps.Keys(files)) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if folderError := os.MkdirAll(filepath.Dir(path), 0o755); folderError != nil {
			test.Fatal(folderError)
		}
		if writeError := os.WriteFile(path, []byte(contents+name+"\n"), 0o600); writeError != nil {
			test.Fatal(writeError)
		}
		// Set after the write, so the umask never changes the mode a test asked for.
		if chmodError := os.Chmod(path, files[name]); chmodError != nil {
			test.Fatal(chmodError)
		}
	}
}

// copyOf is held's copy of source, failing test if it could not be made.
func copyOf(test *testing.T, held *copies, source string) string {
	test.Helper()
	copied, copyError := held.of(source)
	if copyError != nil {
		test.Fatalf("copying %s: %v", source, copyError)
	}
	return copied
}

// listing describes every entry under root by its slash-separated path from root: its kind, its mode less the write
// bits, and a file's contents or a link's target, so a source and its copy list alike exactly when the copy kept
// everything but the write bits.
func listing(test *testing.T, root string) map[string]string {
	test.Helper()
	listed := map[string]string{}
	walkError := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		relative, relativeError := filepath.Rel(root, path)
		if relativeError != nil {
			return relativeError
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return informationError
		}
		description := fmt.Sprintf("%s %v", kindName(information.Mode()), protected(information.Mode()))
		switch {
		case information.Mode()&fs.ModeSymlink != 0:
			target, readError := os.Readlink(path)
			if readError != nil {
				return readError
			}
			description += " to " + target
		case information.Mode().IsRegular():
			contents, readError := os.ReadFile(path)
			if readError != nil {
				return readError
			}
			description += " holding " + string(contents)
		}
		listed[filepath.ToSlash(relative)] = description
		return nil
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	return listed
}

// requireListedAlike fails test unless the copy lists as the source does, naming every entry that differs.
func requireListedAlike(test *testing.T, source string, copied string) {
	test.Helper()
	sourceListing, copyListing := listing(test, source), listing(test, copied)
	for _, name := range slices.Sorted(maps.Keys(sourceListing)) {
		if copyListing[name] != sourceListing[name] {
			test.Errorf("%s is %q in the source and %q in the copy", name, sourceListing[name], copyListing[name])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(copyListing)) {
		if _, inSource := sourceListing[name]; !inSource {
			test.Errorf("%s is in the copy, %q, and not in the source", name, copyListing[name])
		}
	}
}

// A copy holds every file of the source at the same path below the folder, under the folder's own name, so a module
// replacing a sibling or a parent's sibling, a go.work's relative `use` and a golden beside its file read the same
// there. Files go never reads, a dot file and one named with a leading underscore, and a file a `.gitignore` names,
// are copied too. Red with the copy skipping names that begin with a dot.
func TestACopyKeepsTheLayoutAndEveryFile(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{
		"go.work":                     0o644,
		"module/go.mod":               0o644,
		"module/module.go":            0o644,
		"module/module.go.golden":     0o644,
		"module/sibling/go.mod":       0o644,
		"module/sibling/sibling.go":   0o644,
		"outer/go.mod":                0o644,
		"src/tree/tree.go":            0o644,
		".gitignore":                  0o644,
		"ignored.log":                 0o644,
		".hidden":                     0o644,
		"module/_underscore.go":       0o644,
		"module/.dot_folder/inner.go": 0o644,
	}, "replace example.com/sibling => ./sibling\nreplace example.com/outer => ../outer\n")
	copied := copyOf(test, testCopies(test), source)
	if filepath.Base(copied) != "testdata" {
		test.Errorf("the copy is named %s, want the source's own name, testdata", filepath.Base(copied))
	}
	requireListedAlike(test, source, copied)
}

// A symbolic link whose target is relative and lands inside the source folder is a link in the copy, with the same
// target, whether it names a file, a folder, the folder above it inside the source, or nothing at all, and it reads the
// copied entry beside it, never the source's. Red with the copy following a link and copying what it names.
func TestACopyKeepsALinkALink(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{"folder/file.go": 0o644}, "package folder\n")
	for link, target := range map[string]string{
		"file_link":        "folder/file.go",
		"folder_link":      "folder",
		"dangling_link":    "nowhere",
		"folder/up_link":   "../file_link",
		"folder/root_link": "..",
	} {
		if linkError := os.Symlink(target, filepath.Join(source, filepath.FromSlash(link))); linkError != nil {
			test.Fatal(linkError)
		}
	}
	copied := copyOf(test, testCopies(test), source)
	requireListedAlike(test, source, copied)
	for _, link := range []string{"folder_link", "folder/up_link"} {
		information, statError := os.Lstat(filepath.Join(copied, filepath.FromSlash(link)))
		if statError != nil || information.Mode()&fs.ModeSymlink == 0 {
			test.Errorf("the copy's %s is %v (%v), want a symbolic link", link, information, statError)
		}
	}
	read, resolveError := filepath.EvalSymlinks(filepath.Join(copied, "folder", "up_link"))
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if want := filepath.Join(copied, "folder", "file.go"); read != want {
		test.Errorf("the copy's folder/up_link reads %s, want the copied file %s", read, want)
	}
}

// A link a copy can't keep is refused, named: an absolute target, which would still reach where it did, back into the
// repository, and a relative one that leaves the source folder, from its top or from a folder inside it. Red with the
// copy keeping every link.
func TestACopyRefusesALinkLeavingTheFolder(test *testing.T) {
	test.Parallel()
	outside := filepath.Join(test.TempDir(), "outside.txt")
	if writeError := os.WriteFile(outside, []byte("outside\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	for _, each := range []struct {
		link   string
		target string
		saying string
	}{
		{link: "absolute_link", target: outside, saying: "is absolute"},
		{link: "up_link", target: "../outside.txt", saying: "leaves the folder"},
		{link: "folder/up_link", target: "../../outside.txt", saying: "leaves the folder"},
		{link: "folder/winding_link", target: "../folder/../../testdata", saying: "leaves the folder"},
	} {
		source := filepath.Join(test.TempDir(), "testdata")
		writeTree(test, source, map[string]fs.FileMode{"folder/file.go": 0o644}, "package folder\n")
		link := filepath.Join(source, filepath.FromSlash(each.link))
		if linkError := os.Symlink(each.target, link); linkError != nil {
			test.Fatal(linkError)
		}
		copied, copyError := testCopies(test).of(source)
		if copyError == nil {
			test.Errorf("%s to %s: copied to %s, want it refused", each.link, each.target, copied)
			continue
		}
		if !strings.Contains(copyError.Error(), link) || !strings.Contains(copyError.Error(), each.saying) {
			test.Errorf("%s to %s: refused with %q, want it to name %s and say it %s", each.link, each.target,
				copyError, link, each.saying)
		}
	}
}

// A process that only removes, as every test package's TestMain does whether its tests copied or not, makes no folder
// and touches nothing on the disk: the copies' folder is made by the first copy. The copies are given a temporary
// folder that doesn't exist, so making anything in it fails, for the superuser too, and no make can hide by removing
// what it made. Red with the folder made eagerly, by Remove itself.
func TestRemoveWithNoCopyMakesNothing(test *testing.T) {
	test.Parallel()
	missing := filepath.Join(test.TempDir(), "missing")
	held := &copies{temporary: missing}
	for range 2 {
		if removeError := held.remove(); removeError != nil {
			test.Fatalf("removing with no copy made: %v", removeError)
		}
	}
	if _, statError := os.Lstat(missing); !errors.Is(statError, fs.ErrNotExist) || held.root != "" {
		test.Errorf("removing with no copy made left %s as %v and the root %q, want nothing made", missing,
			statError, held.root)
	}
}

// A copy keeps every file's and folder's mode but for the write bits: an executable stays executable, a file only its
// owner reads stays so. Red with the copy giving every file one fixed mode.
func TestACopyKeepsModes(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{
		"run.sh":           0o755,
		"private.txt":      0o600,
		"group.txt":        0o640,
		"read_only.txt":    0o444,
		"closed/inner.txt": 0o644,
	}, "")
	if chmodError := os.Chmod(filepath.Join(source, "closed"), 0o750); chmodError != nil {
		test.Fatal(chmodError)
	}
	copied := copyOf(test, testCopies(test), source)
	for name, want := range map[string]fs.FileMode{
		"run.sh":        0o555,
		"private.txt":   0o400,
		"group.txt":     0o440,
		"read_only.txt": 0o444,
		"closed":        fs.ModeDir | 0o550,
	} {
		information, statError := os.Lstat(filepath.Join(copied, name))
		if statError != nil {
			test.Fatal(statError)
		}
		if information.Mode() != want {
			test.Errorf("the copy's %s has mode %v, want %v", name, information.Mode(), want)
		}
	}
}

// A copy keeps an empty folder, as a fixture that lists a folder with nothing in it reads it. Red with the copy
// skipping a folder that holds nothing.
func TestACopyKeepsEmptyFolders(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	for _, folder := range []string{"empty", "nested/empty"} {
		if folderError := os.MkdirAll(filepath.Join(source, filepath.FromSlash(folder)), 0o755); folderError != nil {
			test.Fatal(folderError)
		}
	}
	copied := copyOf(test, testCopies(test), source)
	for _, folder := range []string{"empty", "nested/empty"} {
		information, statError := os.Lstat(filepath.Join(copied, filepath.FromSlash(folder)))
		if statError != nil || !information.IsDir() {
			test.Errorf("the copy's %s is %v (%v), want an empty folder", folder, information, statError)
		}
	}
	requireListedAlike(test, source, copied)
}

// Every folder and file of a copy is write-protected once it is made, so a test that writes into a copy every test
// shares fails there instead of changing what the next one reads. Red with the copy keeping the write bits.
func TestACopyIsWriteProtected(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{"a/a.go": 0o644, "a/a.go.golden": 0o666}, "package a\n")
	copied := copyOf(test, testCopies(test), source)
	for name, description := range listing(test, copied) {
		information, statError := os.Lstat(filepath.Join(copied, filepath.FromSlash(name)))
		if statError != nil {
			test.Fatal(statError)
		}
		if information.Mode()&writeBits != 0 {
			test.Errorf("the copy's %s, %s, has mode %v, which a write can go through", name, description,
				information.Mode())
		}
	}
	// The superuser writes through any mode, so only a test run as anyone else sees the write itself refused; the
	// modes above hold for everyone.
	if os.Geteuid() == 0 {
		return
	}
	writeError := os.WriteFile(filepath.Join(copied, "a", "a.go.golden"), []byte("changed\n"), 0o644)
	if !errors.Is(writeError, fs.ErrPermission) {
		test.Errorf("writing a golden of the copy returned %v, want it refused for permission", writeError)
	}
	createError := os.WriteFile(filepath.Join(copied, "a", "new.go"), []byte("package a\n"), 0o644)
	if !errors.Is(createError, fs.ErrPermission) {
		test.Errorf("writing a new file into the copy returned %v, want it refused for permission", createError)
	}
}

// A source is copied once, however often it is asked for, and the copy is what the first call made: a change to the
// source afterwards reaches no test of the process. Two sources of one name, as every package's testdata is, are two
// copies. Red with the copy made again on every call.
func TestASourceIsCopiedOnce(test *testing.T) {
	test.Parallel()
	held := testCopies(test)
	first := filepath.Join(test.TempDir(), "testdata")
	second := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, first, map[string]fs.FileMode{"a.go": 0o644}, "first ")
	writeTree(test, second, map[string]fs.FileMode{"a.go": 0o644}, "second ")
	firstCopy := copyOf(test, held, first)
	writeTree(test, first, map[string]fs.FileMode{"a.go": 0o644}, "changed ")
	if again := copyOf(test, held, first); again != firstCopy {
		test.Errorf("the second call for %s copied it to %s, want the first copy %s", first, again, firstCopy)
	}
	contents, readError := os.ReadFile(filepath.Join(firstCopy, "a.go"))
	if readError != nil {
		test.Fatal(readError)
	}
	if string(contents) != "first a.go\n" {
		test.Errorf("the copy holds %q after the source changed, want what the first call copied", contents)
	}
	if secondCopy := copyOf(test, held, second); secondCopy == firstCopy {
		test.Errorf("two sources named testdata share the copy %s", secondCopy)
	}
}

// A copy is named with its links resolved, as the loader names the files it reads, so a path a test computes from the
// copy and one the loader reports agree: macOS's temporary folder sits under /var, a link to /private/var. Red with
// the copies' folder named as made.
func TestACopyIsNamedResolved(test *testing.T) {
	test.Parallel()
	temporary := test.TempDir()
	linked := filepath.Join(test.TempDir(), "linked")
	if linkError := os.Symlink(temporary, linked); linkError != nil {
		test.Fatal(linkError)
	}
	held := &copies{temporary: linked}
	test.Cleanup(func() {
		if removeError := held.remove(); removeError != nil {
			test.Errorf("removing the test's fixture copies: %v", removeError)
		}
	})
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{"a.go": 0o644}, "")
	copied := copyOf(test, held, source)
	resolved, resolveError := filepath.EvalSymlinks(copied)
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	if copied != resolved {
		test.Errorf("the copy is named %s, which resolves to %s", copied, resolved)
	}
}

// Removing takes every copy away, write-protected as it is, and a later call copies the source afresh. Red with the
// write bits left off, which leaves the copies' folders unremovable.
func TestRemoveRemovesEveryCopy(test *testing.T) {
	test.Parallel()
	held := testCopies(test)
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{"a/a.go": 0o644, "b/b.go": 0o444}, "")
	copied := copyOf(test, held, source)
	root := held.root
	if removeError := held.remove(); removeError != nil {
		test.Fatalf("removing the copies: %v", removeError)
	}
	if _, statError := os.Lstat(root); !errors.Is(statError, fs.ErrNotExist) {
		test.Errorf("the copies' folder %s is still there after Remove: %v", root, statError)
	}
	again := copyOf(test, held, source)
	if _, statError := os.Stat(filepath.Join(again, "a", "a.go")); statError != nil {
		test.Errorf("the copy made after Remove, %s, holds no a/a.go: %v", again, statError)
	}
	if strings.HasPrefix(again, root+string(filepath.Separator)) {
		test.Errorf("the copy made after Remove, %s, sits under the removed folder %s, as %s did", again, root,
			copied)
	}
}

// SourceOf reads a path inside a copy back as the source path it stands for, the copy's own folder among them, so a
// test that writes a golden under `-update` writes the source, and reads a path inside no copy as none. Red with the
// copy's folder itself read as none.
func TestSourceOfReadsACopyBackAsItsSource(test *testing.T) {
	test.Parallel()
	held := testCopies(test)
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{"a/a.go.golden": 0o644}, "")
	copied := copyOf(test, held, source)
	for path, want := range map[string]string{
		copied: source,
		filepath.Join(copied, "a", "a.go.golden"):      filepath.Join(source, "a", "a.go.golden"),
		filepath.Join(copied, "a", "not_there_yet.go"): filepath.Join(source, "a", "not_there_yet.go"),
	} {
		got, found := held.sourceOf(path)
		if !found || got != want {
			test.Errorf("SourceOf(%s) is %q, %t, want %s", path, got, found, want)
		}
	}
	for _, outside := range []string{source, filepath.Dir(copied), copied + "_beside", filepath.Dir(held.root)} {
		if got, found := held.sourceOf(outside); found {
			test.Errorf("SourceOf(%s) is %s, want none, since it is inside no copy", outside, got)
		}
	}
}

// The process's own copies, which Of, SourceOf and Remove reach, behave as a test's: Of is absolute and the same on
// every call, and SourceOf reads it back. TestMain removes them once the tests have run.
func TestTheProcessCopiesAreTheOnesOfReaches(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	writeTree(test, source, map[string]fs.FileMode{"a.go": 0o644}, "")
	copied, copyError := Of(source)
	if copyError != nil {
		test.Fatal(copyError)
	}
	again, againError := Of(source)
	if againError != nil || again != copied || !filepath.IsAbs(copied) {
		test.Errorf("Of(%s) is %s and then %s (%v), want one absolute copy", source, copied, again, againError)
	}
	if back, found := SourceOf(filepath.Join(copied, "a.go")); !found || back != filepath.Join(source, "a.go") {
		test.Errorf("SourceOf the copy's a.go is %q, %t, want %s", back, found, filepath.Join(source, "a.go"))
	}
}

// A source that is a file, not a folder, is refused, naming it.
func TestACopyOfAFileIsRefused(test *testing.T) {
	test.Parallel()
	source := filepath.Join(test.TempDir(), "testdata")
	if writeError := os.WriteFile(source, []byte("a file\n"), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	_, copyError := testCopies(test).of(source)
	if copyError == nil || !strings.Contains(copyError.Error(), source) ||
		!strings.Contains(copyError.Error(), "a file, not a folder") {
		test.Errorf("copying the file %s returned %v, want it refused, named", source, copyError)
	}
}

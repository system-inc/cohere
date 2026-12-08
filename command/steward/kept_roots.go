package main

import (
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// A kept proof reads and stamps every file through an os.Root of its checkout's place, so nothing swapped above the
// place can take it outside. But an os.Root resolves a name of several elements by opening each directory on the way
// and closing it again, and its lstat walks once more: on a Mac that was two walks of five to eight opens for each of
// some 80,000 files, and Shackler's copy went from about 4.2 s to 16.7 s (J-dhamytb, J-2e2nw0k), TypeScript's index
// from 1.7 s to 15.5 s (#qwm3wc2). So the proof opens each directory once, as a root of its own made from its parent's
// by its one name (keptRoots), and reads each file through its own directory's root by its base name, one element: the
// lstat, open and fstat of TypeScript's 69,721 files across every core took 1.0 to 1.1 s this way, 7.9 to 8.1 s through
// the place's root by whole names, and 1.1 to 1.3 s by plain path, as the proof read them before it held a root.

// keptRoots is a root of each directory beneath place, a checkout's place, each opened once, when a file in it is
// first read, and shared by every worker of the pass that made it (directoryRoot). Directories are made through a
// sync.Map of once-made roots rather than by handing each worker a directory's files: the entries are many to a
// directory and unevenly so, a few directories holding thousands, and acrossCores keeps every core busy by taking
// files one at a time whichever directory they are in. Its pass closes every root it made once it ends (close); place
// is its caller's to close.
type keptRoots struct {
	place       *os.Root
	directories sync.Map
}

// keptDirectoryRoot is one directory's root in keptRoots, opened once, or why it couldn't be, and whether a symbolic
// link stood at its own name (linked), not at an ancestor's.
type keptDirectoryRoot struct {
	once      sync.Once
	root      *os.Root
	openError error
	linked    bool
}

// errorKeptLinkStands is the error opening a directory's root wraps when a symbolic link stands at its name.
var errorKeptLinkStands = errors.New("a symbolic link stands there")

// directoryRoot is the root of directory, a path beneath roots.place, the place's own root for `.`. Each directory is
// opened from its parent's root by its own name, one element (openKeptDirectory), so no step of the way is a link,
// and a directory that can't be opened is refused for every file in it, which then reads as missed.
func (roots *keptRoots) directoryRoot(directory string) (*os.Root, error) {
	if directory == "." {
		return roots.place, nil
	}
	stored, _ := roots.directories.LoadOrStore(directory, &keptDirectoryRoot{})
	// The map holds only keptDirectoryRoot values, each stored above, so another is a bug here, and the directory's
	// files read as missed rather than as proven.
	made, isRoot := stored.(*keptDirectoryRoot)
	if !isRoot {
		return nil, fmt.Errorf("the roots of %s hold a %T for %s, not a directory's root", roots.place.Name(), stored,
			directory)
	}
	made.once.Do(func() {
		parent, parentError := roots.directoryRoot(filepath.Dir(directory))
		if parentError != nil {
			made.openError = parentError
			return
		}
		made.root, made.openError = openKeptDirectory(parent, filepath.Base(directory))
		made.linked = errors.Is(made.openError, errorKeptLinkStands)
	})
	return made.root, made.openError
}

// linkedDirectories is every directory roots found a symbolic link standing at, slash-separated from roots.place,
// sorted. A directory beneath one is never opened, so only the link nearest the place is named.
func (roots *keptRoots) linkedDirectories() []string {
	linked := []string{}
	roots.directories.Range(func(directory any, stored any) bool {
		// The map holds only keptDirectoryRoot values under string keys, each stored by directoryRoot, and anything
		// else names no link.
		made, isRoot := stored.(*keptDirectoryRoot)
		name, isName := directory.(string)
		if isRoot && isName && made.linked {
			linked = append(linked, filepath.ToSlash(name))
		}
		return true
	})
	slices.Sort(linked)
	return linked
}

// fileRoot is the root of the directory holding name, a path beneath roots.place, and name's base, which the file is
// read and stamped through by.
func (roots *keptRoots) fileRoot(name string) (*os.Root, string, error) {
	root, rootError := roots.directoryRoot(filepath.Dir(name))
	return root, filepath.Base(name), rootError
}

// removePlantedGits removes the entry named `.git` from every directory roots opened, a file or a directory, and
// returns each it removed, slash-separated from roots.place, sorted (#4ve2x0b). Git's own walk passes over every entry
// named `.git` at any depth, so the clean after the proof never removes one inside a tracked directory, the listing
// after it never names one, and any git started beneath that directory would read it as its repository: a config the
// last job's code wrote there, a `core.fsmonitor` or a hook, would run in the next job's. The proof opens every
// directory the commit tracks (proveKeptEntries), so one lstat through each directory's root finds every such `.git`
// before the checkout and the clean, and the removal goes through the same root, never following a link
// (removeKeptGit).
//
// The place's own `.git` is the checkout's, and roots.place is never looked in. A gitlink's `.git` is its submodule's,
// and stays: the commit holds nothing beneath a gitlink, so the proof opens no root of one, but on a volume that folds
// case a directory the commit spells `Library` is the gitlink `library` on disk, so a directory that is one of
// gitlinks, the paths the commit names as gitlinks, but for case is passed over too. A `.git` that can't be read or
// removed is an error naming it, which the copy doubts the kept files for and copies the tree afresh.
func (roots *keptRoots) removePlantedGits(gitlinks []string) ([]string, error) {
	opened := map[string]*os.Root{}
	roots.directories.Range(func(directory any, stored any) bool {
		// The map holds only keptDirectoryRoot values under string keys, each stored by directoryRoot, and anything
		// else holds no root to look in.
		made, isRoot := stored.(*keptDirectoryRoot)
		name, isName := directory.(string)
		if isRoot && isName && made.root != nil {
			opened[name] = made.root
		}
		return true
	})
	removed := []string{}
	var removeError error
	for _, directory := range slices.Sorted(maps.Keys(opened)) {
		path := filepath.ToSlash(directory)
		if slices.ContainsFunc(gitlinks, func(gitlink string) bool { return strings.EqualFold(gitlink, path) }) {
			continue
		}
		_, statError := opened[directory].Lstat(".git")
		if errors.Is(statError, fs.ErrNotExist) {
			continue
		}
		if statError == nil {
			statError = removeKeptGit(opened[directory])
		}
		if statError != nil {
			removeError = errors.Join(removeError, fmt.Errorf("the .git planted at %s/.git couldn't be removed: %w",
				path, statError))
			continue
		}
		removed = append(removed, path+"/.git")
	}
	return removed, removeError
}

// removeKeptGit removes the entry named `.git` in directory, a directory's root, and everything beneath it, through
// the root, which removes a link as itself and never follows one. A directory beneath it its owner can't write, read
// or search, as the last job's code could leave one, refuses the first removal, so then every directory beneath a
// `.git` that is a real directory is given its owner's read, write and search through the root, by a walk that never
// follows a link, and the removal runs once more. The directory itself was given its owner's write when its root was
// opened (openKeptDirectory).
func removeKeptGit(directory *os.Root) error {
	removeError := directory.RemoveAll(".git")
	if removeError == nil {
		return nil
	}
	information, statError := directory.Lstat(".git")
	if statError != nil || !information.IsDir() {
		return errors.Join(removeError, statError)
	}
	// Each directory is given back before the walk reads it, and an entry the walk reads as a link it never enters.
	walkError := fs.WalkDir(directory.FS(), ".git", func(name string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || !entry.IsDir() {
			return pathError
		}
		return directory.Chmod(name, 0o700)
	})
	if walkError != nil {
		return fmt.Errorf("%w, and giving it back: %w", removeError, walkError)
	}
	return directory.RemoveAll(".git")
}

// close closes every directory's root roots opened, never roots.place, its caller's.
func (roots *keptRoots) close() error {
	var closeError error
	roots.directories.Range(func(_ any, stored any) bool {
		// The map holds only keptDirectoryRoot values, each stored by directoryRoot, and anything else holds no root
		// to close.
		if made, isRoot := stored.(*keptDirectoryRoot); isRoot && made.root != nil {
			closeError = errors.Join(closeError, made.root.Close())
		}
		return true
	})
	return closeError
}

// openKeptDirectory opens a root of the directory named name in parent's, refused unless an lstat of name through
// parent reads a real directory, and the root opened holds that same directory (os.SameFile). An os.Root's open follows
// a link at its last element while it stays inside parent, so a link standing at name, or swapped in after the lstat,
// is refused by these two reads, never followed, as openKeptFile refuses one at a file; a link the lstat saw is refused
// wrapping errorKeptLinkStands, so the proof can say where the merge's directory is a link (proveKeptEntries).
//
// A directory its owner can't write is given that write back through the root opened, as giveTreeBack gives it: a job
// killed while its tests held its tree left every directory read-only (holdTreeStill), and the checkout and the clean
// after the proof write beneath them. This lstat is the one read of every tracked directory the move takes, so the
// write comes back with no walk of its own.
func openKeptDirectory(parent *os.Root, name string) (*os.Root, error) {
	seen, statError := parent.Lstat(name)
	if statError != nil {
		return nil, statError
	}
	if seen.Mode()&fs.ModeSymlink != 0 {
		return nil, fmt.Errorf("%s: %w", filepath.Join(parent.Name(), name), errorKeptLinkStands)
	}
	if !seen.IsDir() {
		return nil, fmt.Errorf("%s is no directory", filepath.Join(parent.Name(), name))
	}
	root, openError := parent.OpenRoot(name)
	if openError != nil {
		return nil, openError
	}
	opened, openedError := root.Stat(".")
	if openedError == nil && !os.SameFile(opened, seen) {
		openedError = fmt.Errorf("%s is no longer the directory its lstat read", filepath.Join(parent.Name(), name))
	}
	if mode := seen.Mode().Perm(); openedError == nil && mode&0o200 == 0 {
		openedError = root.Chmod(".", mode|0o200)
	}
	if openedError != nil {
		return nil, errors.Join(openedError, root.Close())
	}
	return root, nil
}

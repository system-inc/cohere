package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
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

// keptDirectoryRoot is one directory's root in keptRoots, opened once, or why it couldn't be.
type keptDirectoryRoot struct {
	once      sync.Once
	root      *os.Root
	openError error
}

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
	})
	return made.root, made.openError
}

// fileRoot is the root of the directory holding name, a path beneath roots.place, and name's base, which the file is
// read and stamped through by.
func (roots *keptRoots) fileRoot(name string) (*os.Root, string, error) {
	root, rootError := roots.directoryRoot(filepath.Dir(name))
	return root, filepath.Base(name), rootError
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
// is refused by these two reads, never followed, as openKeptFile refuses one at a file.
func openKeptDirectory(parent *os.Root, name string) (*os.Root, error) {
	seen, statError := parent.Lstat(name)
	if statError != nil {
		return nil, statError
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
	if openedError != nil {
		return nil, errors.Join(openedError, root.Close())
	}
	return root, nil
}

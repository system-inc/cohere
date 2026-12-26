// Package disk_reads is how a run's readers ask the disk and say what they asked, in one act (#954wsqn). A run's
// verdict may be replayed only while everything it read is unmoved, so everything it read has to be named, and a list
// kept beside the readers falls behind them without a word: a reader that learns to look at one more file leaves a
// replay that prints a stale clean. A reader that asks through Reads cannot forget, since the asking is what names the
// path.
//
// What is named is what the driver's run cache can check again without a process: a file by its bytes, a directory
// whose listing was read, a path that was not there, and a directory only asked about, whose listing decided nothing.
package disk_reads

import (
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
)

// Reads asks the disk for one run's readers and keeps each path they asked about under what came back. A nil Reads
// asks the same and keeps nothing, for a reader whose run is never replayed from what it read. It is safe for readers
// at once, as the checks of a run's builds are. Every path is absolute.
type Reads struct {
	mutex sync.Mutex

	// files, listings, probed and absent are the paths Named returns, each by what the run learned from it.
	files    map[string]bool
	listings map[string]bool
	probed   map[string]bool
	absent   map[string]bool

	// walks are the git indexes named for a walk, each by its path (NameIndex), one naming no repository once two
	// repositories read it.
	walks map[string]IndexWalk
}

// IndexWalk is a git index read only for what it decides of a walk: the index, the root of its repository and the
// directory walked, all absolute.
type IndexWalk struct {
	Index      string
	Repository string
	Directory  string
}

// New is a Reads nothing has asked through.
func New() *Reads {
	return &Reads{
		files:    map[string]bool{},
		listings: map[string]bool{},
		probed:   map[string]bool{},
		absent:   map[string]bool{},
		walks:    map[string]IndexWalk{},
	}
}

// Named is every path a run's readers asked about, each list cleaned, sorted and without duplicates.
type Named struct {
	// Files are the files the run read or found there. One only found there is named by its bytes too, which costs a
	// miss when it is edited and never a stale replay.
	Files []string

	// Directories are the directories whose listing the run read.
	Directories []string

	// Probed are the directories the run only asked about, such as a repository's `.git`, whose listing moves with
	// every git command and decided nothing. One the run listed too is in Directories alone.
	Probed []string

	// Absent are the paths the run looked for and did not find.
	Absent []string

	// IndexWalks are the git indexes among Files that were read only for what they decide of a walk, sorted by index.
	IndexWalks []IndexWalk
}

// Named is what has been asked so far.
func (reads *Reads) Named() Named {
	if reads == nil {
		return Named{}
	}
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	probed := slices.DeleteFunc(slices.Sorted(maps.Keys(reads.probed)), func(directory string) bool {
		return reads.listings[directory]
	})
	// An index that is not there has nothing to be held to, and one two repositories read is held to its bytes.
	walks := make([]IndexWalk, 0, len(reads.walks))
	for _, index := range slices.Sorted(maps.Keys(reads.walks)) {
		if reads.files[index] && reads.walks[index].Repository != "" {
			walks = append(walks, reads.walks[index])
		}
	}
	return Named{
		IndexWalks:  walks,
		Files:       slices.Sorted(maps.Keys(reads.files)),
		Directories: slices.Sorted(maps.Keys(reads.listings)),
		Probed:      probed,
		Absent:      slices.Sorted(maps.Keys(reads.absent)),
	}
}

// Answer is what the last look at path found, a file or something that can't be read, or nothing there, and whether
// anything asked about it at all.
func (reads *Reads) Answer(path string) (wasThere bool, wasAsked bool) {
	if reads == nil {
		return false, false
	}
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	cleaned := filepath.Clean(path)
	return reads.files[cleaned], reads.files[cleaned] || reads.absent[cleaned]
}

// NameAbsent names path as not there, for a reader that a listing of its directory already told so.
func (reads *Reads) NameAbsent(path string) {
	reads.keep(func() { reads.absent[filepath.Clean(path)] = true })
}

// ReadFile is os.ReadFile, naming path.
func (reads *Reads) ReadFile(path string) ([]byte, error) {
	contents, readError := os.ReadFile(path)
	if readError == nil {
		reads.keep(func() { reads.files[filepath.Clean(path)] = true })
		return contents, nil
	}
	reads.Name(path)
	return nil, readError
}

// Lstat is os.Lstat, naming path.
func (reads *Reads) Lstat(path string) (fs.FileInfo, error) {
	information, statError := os.Lstat(path)
	reads.found(path, information, statError)
	return information, statError
}

// Stat is os.Stat, naming path.
func (reads *Reads) Stat(path string) (fs.FileInfo, error) {
	information, statError := os.Stat(path)
	reads.found(path, information, statError)
	return information, statError
}

// ReadDirectory is os.ReadDir, naming path as a listing read.
func (reads *Reads) ReadDirectory(path string) ([]fs.DirEntry, error) {
	entries, readError := os.ReadDir(path)
	if readError == nil {
		reads.keep(func() { reads.listings[filepath.Clean(path)] = true })
		return entries, nil
	}
	reads.Name(path)
	return entries, readError
}

// EvalSymlinks is filepath.EvalSymlinks, naming path as it was given. What is there is checked again through its links,
// so a link that comes to lead elsewhere is another directory or another file there.
func (reads *Reads) EvalSymlinks(path string) (string, error) {
	resolved, resolveError := filepath.EvalSymlinks(path)
	reads.Name(path)
	return resolved, resolveError
}

// WalkDirectory is filepath.WalkDir, naming each directory whose listing the walk reads: every one visit does not skip.
func (reads *Reads) WalkDirectory(root string, visit fs.WalkDirFunc) error {
	return filepath.WalkDir(root, func(path string, entry fs.DirEntry, pathError error) error {
		visitError := visit(path, entry, pathError)
		if visitError == nil && pathError == nil && entry.IsDir() {
			reads.keep(func() { reads.listings[filepath.Clean(path)] = true })
		}
		return visitError
	})
}

// Name names path for a reader that read it some other way, as git reads an index in a process of its own.
func (reads *Reads) Name(path string) {
	if reads == nil {
		return
	}
	information, statError := os.Lstat(path)
	reads.found(path, information, statError)
}

// NameIndex names index, a git index of the repository at repository, as read for a walk of directory at or below it.
// One index read for several walks is held to the nearest directory holding them all: wider than each only costs a run,
// and one walk's alone would leave the others unwatched. One read as the index of two repositories, as two copies of a
// worktree whose `.git` files point at one git directory read it, decides for trees no one directory of either holds,
// so it is held to no walk, and Files alone names it, by its bytes.
func (reads *Reads) NameIndex(index string, repository string, directory string) {
	if reads == nil {
		return
	}
	reads.Name(index)
	walk := IndexWalk{Index: filepath.Clean(index), Repository: filepath.Clean(repository),
		Directory: filepath.Clean(directory)}
	reads.keep(func() {
		known, isKnown := reads.walks[walk.Index]
		switch {
		case !isKnown:
			reads.walks[walk.Index] = walk
		case known.Repository != walk.Repository:
			reads.walks[walk.Index] = IndexWalk{Index: walk.Index}
		default:
			known.Directory = nearestHolding(known.Directory, walk.Directory)
			reads.walks[walk.Index] = known
		}
	})
}

// nearestHolding is the deepest directory at or above both first and second, two clean absolute paths.
func nearestHolding(first string, second string) string {
	for directory := first; ; directory = filepath.Dir(directory) {
		relative, relativeError := filepath.Rel(directory, second)
		if relativeError == nil && filepath.IsLocal(relative) {
			return directory
		}
		if filepath.Dir(directory) == directory {
			return directory
		}
	}
}

// found keeps path under what a look at it found. A link is what it leads to, as the run cache checks it, and one that
// leads nowhere is a file, which the run cache cannot sign, so a run that met one is not recorded.
func (reads *Reads) found(path string, information fs.FileInfo, lookError error) {
	if reads == nil {
		return
	}
	cleaned := filepath.Clean(path)
	switch {
	case errors.Is(lookError, fs.ErrNotExist):
		reads.keep(func() { reads.absent[cleaned] = true })
		return
	case errors.Is(lookError, syscall.ENOTDIR) && filepath.Dir(cleaned) != cleaned:
		// Below a file nothing can be there, and the file being there is what says so.
		reads.Name(filepath.Dir(cleaned))
		return
	case lookError != nil:
		// It cannot be read about, and the run cache, which cannot either, counts it as moved.
		reads.keep(func() { reads.files[cleaned] = true })
		return
	}
	isDirectory := information.IsDir()
	if information.Mode()&fs.ModeSymlink != 0 {
		target, targetError := os.Stat(cleaned)
		isDirectory = targetError == nil && target.IsDir()
	}
	reads.keep(func() {
		if isDirectory {
			reads.probed[cleaned] = true
			return
		}
		reads.files[cleaned] = true
	})
}

// keep runs change on what reads keeps, alone, and nothing when reads is nil.
func (reads *Reads) keep(change func()) {
	if reads == nil {
		return
	}
	reads.mutex.Lock()
	defer reads.mutex.Unlock()
	change()
}

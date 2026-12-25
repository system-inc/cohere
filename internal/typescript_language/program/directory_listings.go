package program

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// DirectoryListings are directory listings a run has already read, for a build to serve its own listings
// from (Options.Listings): discovery reads every directory the repository keeps, and the tsconfig's include
// enumeration then read 2,399 of the same directories again, one at a time, 68ms of a cold run of a large project
// (#bjv0tg4, from cache's trace on #g3046x5).
//
// A listing is the entries as os.ReadDir returned them, and a build reads it the way the real disk answers
// GetAccessibleEntries: regular files and directories as they are, a symbolic link by what it points to
// (asked of the disk then, as the real disk does), and anything else left out. A directory nobody listed is
// read from the disk. The listings are as fresh as the walk that read them, a moment before the build, which
// is the same promise the build's own memoizing layer makes for the listings it reads itself.
//
// Safe for concurrent use: discovery adds from its parallel walk, and a build reads afterwards.
type DirectoryListings struct {
	mutex   sync.RWMutex
	entries map[string][]os.DirEntry
	// sizes is the size of each directory Read read, taken before its entries (SizeListed).
	sizes map[string]int64
}

// NewDirectoryListings holds no listing yet.
func NewDirectoryListings() *DirectoryListings {
	return &DirectoryListings{entries: map[string][]os.DirEntry{}, sizes: map[string]int64{}}
}

// Read is os.ReadDir, keeping the listing and the size the directory had before it.
func (listings *DirectoryListings) Read(directory string) ([]os.DirEntry, error) {
	opened, openError := os.Open(directory)
	if openError != nil {
		return nil, openError
	}
	// Ignored: read from, never written.
	defer opened.Close()
	// Before the entries, so a folder cloned in between the two leaves a size that says so.
	information, statError := opened.Stat()
	if statError != nil {
		return nil, statError
	}
	entries, readError := opened.ReadDir(-1)
	if readError != nil {
		return nil, readError
	}
	slices.SortFunc(entries, func(left os.DirEntry, right os.DirEntry) int {
		return strings.Compare(left.Name(), right.Name())
	})
	listings.Add(directory, entries)
	listings.mutex.Lock()
	defer listings.mutex.Unlock()
	// The first reading's is kept: another reader may have used that listing.
	key := filepath.ToSlash(filepath.Clean(directory))
	if _, isRead := listings.sizes[key]; !isRead {
		listings.sizes[key] = information.Size()
	}
	return entries, nil
}

// SizeListed is the size directory had just before Read first listed it, and whether Read did.
func (listings *DirectoryListings) SizeListed(directory string) (int64, bool) {
	if listings == nil {
		return 0, false
	}
	listings.mutex.RLock()
	defer listings.mutex.RUnlock()
	size, isRead := listings.sizes[path.Clean(filepath.ToSlash(directory))]
	return size, isRead
}

// Add keeps one directory's listing, by its absolute path.
func (listings *DirectoryListings) Add(directory string, entries []os.DirEntry) {
	listings.mutex.Lock()
	defer listings.mutex.Unlock()
	listings.entries[filepath.ToSlash(filepath.Clean(directory))] = entries
}

// Length is how many directories are held.
func (listings *DirectoryListings) Length() int {
	listings.mutex.RLock()
	defer listings.mutex.RUnlock()
	return len(listings.entries)
}

// Listing is a directory's entries as os.ReadDir returned them, sorted by name, and whether it was listed.
// The directory is an absolute path, slash or platform separated. An entry's Type() needs no stat, except a
// symbolic link's target; entry.Info() stats again. A directory that was not listed is not empty: read it
// from disk. The format walk reads discovery's listings through this (#g3046x5), as the build does through
// listingFS.
func (listings *DirectoryListings) Listing(directory string) ([]os.DirEntry, bool) {
	listings.mutex.RLock()
	defer listings.mutex.RUnlock()
	entries, listed := listings.entries[path.Clean(filepath.ToSlash(directory))]
	return entries, listed
}

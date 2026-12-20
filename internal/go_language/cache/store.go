package cache

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/system-inc/cohere/internal/cache_directory"
)

// Store is a directory of entries, one file per key under a directory named for the key's first two hex characters,
// so no one directory holds them all. Each file is the sha256 of the entry, then the entry: a file cut short, or
// written over by something else, no longer matches its sum, and reads as a miss.
//
// The project's store, at `go` in the project's cache directory (Open), keeps each executable identity's entries apart
// from every other's, in `go/identities/<identity>`, its packs and ran markers there too: every key of an entry holds
// the identity, so a new executable, each rebuild, writes a whole new set, and the old one is read by no run of it. A
// sweep removes each identity's directory once no run has used it lately (RemoveOtherIdentities). What no key's
// identity names is shared by every identity, in a directory of its own: export data, named by its own digest, in
// `go/content` (PutContent), and go list's kept listings in `go/listings` (PutListing). The system cache's store
// (OpenAt) keeps everything in its one directory, export data among it, and keeps no listing.
type Store struct {
	directory string

	// made holds each shard directory this store has made or found, by path, so a Put stats its directory once per
	// store rather than once per entry: a cold run at cohere's root writes about 31,000 files into 256 directories,
	// and a MkdirAll before each cost 2.5 s of stat and lstat calls summed (#m8hcs4n).
	made sync.Map

	// projectCacheDirectory is the project's `.cache/cohere` a store from Open lives in, empty for one from OpenAt,
	// whose directory is no project's.
	projectCacheDirectory string
	// cacheRoot is the making of the project's cache directory, once, before the first shard, through
	// cache_directory.Make, so a store that creates the project's `.cache/cohere` leaves it ignoring itself
	// (#6vhp0vd). The stores one Open makes share it, so the identity's, the content's and the listings' make it once.
	cacheRoot *cacheRootMaking

	// stamps are the shard stamps of the run that opened the store, which every change it makes to a shard's files
	// marks moved (ShardStamps), nil for a store no pack is read through. Every store of a run holds the same, so a
	// write by any session, the host's or a build's, moves the shard for every build reading it.
	stamps *ShardStamps

	// content is the store export data is kept in by its own digest (PutContent): `go/content` for the project's
	// store, which every identity shares, the store itself for the system cache's, and nil for the store of listings
	// alone (OpenListings).
	content *Store
	// listings is the store go list's listings are kept in (PutListing): `go/listings` for the project's store, which
	// every identity shares, the store itself for the store of listings alone (OpenListings), and nil for the system
	// cache's, which keeps none.
	listings *Store
	// projectStoreDirectory is the project's `go`, which holds every identity's directory and the shared ones, for the
	// project's store of an identity (Open), which sweeps it (RemoveOtherIdentities), and empty for every other.
	projectStoreDirectory string
}

// cacheRootMaking is the making of a project's cache directory, once for the stores that share it, and the error it
// ended with, which every Put that needs it returns.
type cacheRootMaking struct {
	once      sync.Once
	makeError error
}

// The directories of the project's `go`: each executable identity's, and the two every identity shares.
const (
	identitiesDirectoryName = "identities"
	contentDirectoryName    = "content"
	listingsDirectoryName   = "listings"
)

// Open is the project's store for the executable identity, cohere-go's, in projectCacheDirectory, the project's cache
// directory, at `go` there, beside the driver's table: the folder the driver handed the run, or the root's own
// `.cache/cohere` (cache_directory.Handed), which the caller decides. Its entries, packs and ran markers are in
// `go/identities/<PackIdentity(identity)>`, its export data in `go/content` and its listings in `go/listings`. It marks
// the shards it changes moved in stamps, the run's, or nil for a store no pack is read through: each opener names
// them, so no store a run writes through can leave a build's pack serving what it replaced (#b2t9xmf). Nothing is made
// until the first Put.
func Open(projectCacheDirectory string, identity string, stamps *ShardStamps) *Store {
	projectStoreDirectory := filepath.Join(projectCacheDirectory, "go")
	identityDirectory := filepath.Join(projectStoreDirectory, identitiesDirectoryName, PackIdentity(identity).String())
	cacheRoot := &cacheRootMaking{}
	return &Store{
		directory:             identityDirectory,
		projectCacheDirectory: projectCacheDirectory,
		cacheRoot:             cacheRoot,
		stamps:                stamps,
		content: &Store{
			directory:             filepath.Join(projectStoreDirectory, contentDirectoryName),
			projectCacheDirectory: projectCacheDirectory,
			cacheRoot:             cacheRoot,
			stamps:                stamps,
		},
		listings:              openListings(projectCacheDirectory, cacheRoot, stamps),
		projectStoreDirectory: projectStoreDirectory,
	}
}

// OpenListings is the project's store of go list's kept listings alone, in projectCacheDirectory's `go/listings`,
// which every executable identity shares, for a reader that has no identity: the run's early batch, which reads a
// listing before any build's session is open (GetListing). It marks the shards it changes moved in stamps, as Open's
// store does, and makes nothing until the first Put.
func OpenListings(projectCacheDirectory string, stamps *ShardStamps) *Store {
	return openListings(projectCacheDirectory, &cacheRootMaking{}, stamps)
}

// openListings is the store of listings in projectCacheDirectory's `go/listings`, making the cache directory through
// cacheRoot, shared with the stores opened beside it.
func openListings(projectCacheDirectory string, cacheRoot *cacheRootMaking, stamps *ShardStamps) *Store {
	listings := &Store{
		directory:             filepath.Join(projectCacheDirectory, "go", listingsDirectoryName),
		projectCacheDirectory: projectCacheDirectory,
		cacheRoot:             cacheRoot,
		stamps:                stamps,
	}
	listings.listings = listings
	return listings
}

// OpenAt is the store whose directory is exactly directory, the system cache's, outside any project, marking the shards
// it changes moved in stamps as Open's store does. Its export data is in directory too, beside its entries, and it
// keeps no listing. Nothing is made until the first Put, and then only directory and the parents it needs.
//
// It writes no ignore file, as Open's store does into the project's `.cache/cohere`. That file keeps a cache out of
// a repository's `git status`, and the system cache is in the user's cache directory, where no repository is. And
// cache_directory.Make writes it into the store's parent, which a store given its directory exactly does not own:
// `$COHERE_SYSTEM_CACHE` names any directory the person chose.
func OpenAt(directory string, stamps *ShardStamps) *Store {
	store := &Store{directory: directory, cacheRoot: &cacheRootMaking{}, stamps: stamps}
	store.content = store
	return store
}

// ShardStamps are the stamps of the run that opened the store, nil for a store no pack is read through.
func (store *Store) ShardStamps() *ShardStamps {
	return store.stamps
}

// readObserver, when a test sets it (ObserveReads), is told the key of every Get of every store, nil in every run.
var readObserver atomic.Pointer[func(Key)]

// ObserveReads has observe told the key of every Get any store makes until stop is called, for a test that counts the
// store's reads by what they are of: a plain run reads no block 1 dependence record (#6a3kjvz). It changes no read.
func ObserveReads(observe func(Key)) (stop func()) {
	observing := observe
	readObserver.Store(&observing)
	return func() { readObserver.Store(nil) }
}

// Get is the entry under key. Any failure to read it whole is a miss, never an error: the package is analyzed
// again and the entry written over. A file that is there but not whole, cut short or written over, is removed, so a
// PutContent of the same key, which leaves a file that is there alone, writes it again rather than keep the damage.
func (store *Store) Get(key Key) ([]byte, bool) {
	if observe := readObserver.Load(); observe != nil {
		(*observe)(key)
	}
	path := store.path(key)
	contents, readError := os.ReadFile(path)
	if readError != nil {
		return nil, false
	}
	if len(contents) < sha256.Size {
		store.forget(key)
		return nil, false
	}
	entry := contents[sha256.Size:]
	sum := sha256.Sum256(entry)
	if !bytes.Equal(contents[:sha256.Size], sum[:]) {
		store.forget(key)
		return nil, false
	}
	return entry, true
}

// forget removes the damaged file under key, and marks its shard moved. A Put that renamed a whole file into place
// since it was read may be removed with it, which leaves a miss, never a wrong read.
func (store *Store) forget(key Key) {
	// Ignored: a file that cannot be removed reads as a miss again, as it just did.
	_ = os.Remove(store.path(key))
	store.stamps.moved(store.directory, ShardOf(key))
}

// Holds reports whether a file is under key, whole or not: a reader that finds it damaged removes it (Get), so a
// writer that names it rather than write it names it at worst as a miss.
func (store *Store) Holds(key Key) bool {
	information, statError := os.Stat(store.path(key))
	return statError == nil && information.Mode().IsRegular()
}

// PutContent keeps entry, export data, under key, named by its own digest, in the store's content (Store.content),
// unless a file of exactly its size is there already: the file holds the same bytes whoever wrote it, under whatever
// executable identity (#5s1x2hg). A file of that size that is not whole reads as a miss, and GetContent removes it, so
// the next PutContent writes it again. Two writers of one key at once both write, and the rename leaves one whole file.
// A store with no content, the store of listings alone, refuses.
func (store *Store) PutContent(key Key, entry []byte) error {
	if store.content == nil {
		return errors.New("keeping export data: the store of listings keeps none")
	}
	return store.content.putAbsent(key, entry)
}

// GetContent is the export data under key in the store's content, read as Get reads an entry: a file not whole is a
// miss, and is removed, and its shard of the content's directory marked moved. A store with no content holds none.
func (store *Store) GetContent(key Key) ([]byte, bool) {
	if store.content == nil {
		return nil, false
	}
	return store.content.Get(key)
}

// MarkContentUsed marks the export data under key used, as MarkUsed marks an entry, in the store's content: a read of
// the system cache calls it after a hit, so its trim keeps the export data with the record naming it.
func (store *Store) MarkContentUsed(key Key) {
	if store.content == nil {
		return
	}
	store.content.MarkUsed(key)
}

// PutListing keeps listing, go list's answer, under key in the store's listings (Store.listings), which every
// executable identity of the project shares: a listing's key holds no identity, so a run of another executable over
// the same tree reads it. The system cache's store keeps no listing, and refuses.
func (store *Store) PutListing(key Key, listing []byte) error {
	if store.listings == nil {
		return errors.New("keeping a listing: the system cache keeps none")
	}
	return store.listings.Put(key, listing)
}

// GetListing is the listing under key in the store's listings, read as Get reads an entry. The system cache's store
// holds none.
func (store *Store) GetListing(key Key) ([]byte, bool) {
	if store.listings == nil {
		return nil, false
	}
	return store.listings.Get(key)
}

// putAbsent keeps entry under key unless a file of exactly its size is there already, for a key named by its entry's
// own digest (PutContent).
func (store *Store) putAbsent(key Key, entry []byte) error {
	if information, statError := os.Stat(store.path(key)); statError == nil &&
		information.Size() == int64(sha256.Size+len(entry)) {
		return nil
	}
	return store.Put(key, entry)
}

// Put keeps entry under key. It writes a temporary file beside the entry's and renames it into place, so a reader,
// or another Put of the same key, sees a whole file or none. The shard is marked moved once the write is over, held
// or not: a write that failed may still have added and removed its temporary file there.
func (store *Store) Put(key Key, entry []byte) error {
	defer store.stamps.moved(store.directory, ShardOf(key))
	return store.writeWhole(store.path(key), entry)
}

// writeWhole writes the sha256 of contents, then contents, to path, through a temporary file beside it renamed into
// place, so a reader, or another writer of the same path, sees a whole file or none: an entry's (Put) or a pack's
// (WritePack).
func (store *Store) writeWhole(path string, entry []byte) error {
	directory := filepath.Dir(path)
	if _, known := store.made.Load(directory); !known {
		if makeError := store.makeDirectory(directory); makeError != nil {
			return makeError
		}
	}
	temporary, createError := os.CreateTemp(directory, filepath.Base(path)+".*.temporary")
	// A directory removed while the store runs, by someone clearing the cache, is made again once, the cache root
	// through Make again so a root this store makes a second time ignores itself too.
	if errors.Is(createError, fs.ErrNotExist) {
		if makeError := store.makeProjectCacheDirectory(); makeError != nil {
			return makeError
		}
		if makeError := store.makeDirectory(directory); makeError != nil {
			return makeError
		}
		temporary, createError = os.CreateTemp(directory, filepath.Base(path)+".*.temporary")
	}
	if createError != nil {
		return fmt.Errorf("creating a temporary entry in %s: %w", directory, createError)
	}
	sum := sha256.Sum256(entry)
	_, writeSumError := temporary.Write(sum[:])
	_, writeEntryError := temporary.Write(entry)
	closeError := temporary.Close()
	if writeError := errors.Join(writeSumError, writeEntryError, closeError); writeError != nil {
		// Ignored: the write already failed, and a temporary file left behind is never read as an entry.
		_ = os.Remove(temporary.Name())
		return fmt.Errorf("writing the entry %s: %w", temporary.Name(), writeError)
	}
	if renameError := os.Rename(temporary.Name(), path); renameError != nil {
		// Ignored: the rename already failed, and a temporary file left behind is never read as an entry.
		_ = os.Remove(temporary.Name())
		return fmt.Errorf("renaming the entry into place at %s: %w", path, renameError)
	}
	return nil
}

// makeDirectory makes directory and every parent it needs, and remembers it made. The project's cache directory, which
// holds the store's, is made first by cache_directory.Make, so the run that creates it writes its ignore file.
func (store *Store) makeDirectory(directory string) error {
	store.cacheRoot.once.Do(func() { store.cacheRoot.makeError = store.makeProjectCacheDirectory() })
	if store.cacheRoot.makeError != nil {
		return store.cacheRoot.makeError
	}
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		return fmt.Errorf("making the cache directory %s: %w", directory, makeError)
	}
	store.made.Store(directory, true)
	return nil
}

// makeProjectCacheDirectory makes the project's cache directory through cache_directory.Make, so one made again after
// a clearing ignores itself too. A store from OpenAt has none, and makes nothing here.
func (store *Store) makeProjectCacheDirectory() error {
	if store.projectCacheDirectory == "" {
		return nil
	}
	if makeError := cache_directory.Make(store.projectCacheDirectory); makeError != nil {
		return fmt.Errorf("making the cache directory %s: %w", store.projectCacheDirectory, makeError)
	}
	return nil
}

// MarkUsed tells a trim that key's entry is in use, by setting its modification time to now when it is more than an
// hour old (markUsed). A read of the system cache calls it after a Get that hit.
func (store *Store) MarkUsed(key Key) {
	markUsed(store.path(key), time.Now())
}

// path is where key's entry lives: `ab/abcdef...`.
func (store *Store) path(key Key) string {
	name := key.String()
	return filepath.Join(store.directory, name[:2], name)
}

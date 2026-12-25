package load

import (
	"crypto/sha256"
	"fmt"
	"sync/atomic"
	"testing"
)

// countedStore is a store that counts the listings read of it.
type countedStore struct {
	ListingStore
	reads atomic.Int64
}

// KeptListing is the store's, counted.
func (store *countedStore) KeptListing(key [sha256.Size]byte) ([]byte, bool) {
	store.reads.Add(1)
	return store.ListingStore.KeptListing(key)
}

// The folders of a kept listing are read early once and for all (#q6fbag4): the load after them finds each there and
// takes the listing as it was decoded, so between the two the store is read once, 5 MB of it at cohere's root, and no
// folder twice nor any a load alone doesn't read. With nothing kept none is read early.
func TestTheFoldersReadEarlyAreTheOnesTheLoadReads(test *testing.T) {
	test.Parallel()

	for name, each := range map[string]struct {
		earlierRun bool
		save       func(test *testing.T, root string)
		kept       bool
	}{
		"with nothing kept":     {},
		"with a listing kept":   {earlierRun: true, kept: true},
		"with a listing moved":  {earlierRun: true, save: written("alone/added.go", "package alone\n")},
		"with a package made":   {earlierRun: true, save: written("fresh/fresh.go", "package fresh\n")},
		"with the go.mod saved": {earlierRun: true, save: appended("go.mod", "\n// Saved.\n")},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()

			// Each side has a workspace and a store of its own, since the first to list keeps what the other would
			// read.
			read := func(isEarly bool) (int, int64, int64) {
				root := test.TempDir()
				writeListingFiles(test, root, movedFiles)
				runs := &aheadRuns{root: root, environment: []string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="},
					patterns: movedPatterns, store: newMemoryStore()}
				if each.earlierRun {
					runs.next(test)
				}
				if each.save != nil {
					each.save(test, root)
				}
				goEnvironment, fingerprints := goEnvironmentOf(test, root, runs.environment), NewFingerprints()
				store := &countedStore{ListingStore: runs.store}
				if isEarly {
					goEnvironment.ReadFoldersEarly(runs.patterns, store, nil, fingerprints)
				}
				_, early := fingerprints.DirectoriesFingerprinted()
				_, kept, listError := cachedList(goEnvironment, runs.patterns, store, nil, nil, fingerprints, nil,
					nil)
				if listError != nil {
					test.Fatal(listError)
				}
				if kept != each.kept {
					test.Fatalf("the listing was read kept %t, want %t", kept, each.kept)
				}
				if reads := store.reads.Load(); reads != 1 {
					test.Errorf("read early %t, the store's listing was read %d times, want once", isEarly, reads)
				}
				directories, computed := fingerprints.DirectoriesFingerprinted()
				return directories, computed, early
			}
			alone, _, _ := read(false)
			directories, computed, early := read(true)
			if alone == 0 || directories != alone || computed != int64(alone) {
				test.Errorf("a load alone reads %d folders, and one after an early reading %d, %d times", alone,
					directories, computed)
			}
			if (early > 0) != each.earlierRun || each.kept && early != computed {
				test.Errorf("%d of %d folders were read early, with a listing kept %t", early, computed,
					each.earlierRun)
			}
		})
	}
}

// Whatever is saved once a kept listing's folders are read early, before the load that reads them, the next run lists
// what a run that keeps nothing lists (#q6fbag4), and the one after reads that kept: left as it is, and put back once
// the run is over. The run it was saved under may answer of the workspace as it was, where the kept listing still
// stands. Where an earlier save has moved that listing, the run lists, and keeps what it lists under no folder read
// before the save.
func TestWhateverIsSavedOnceTheFoldersAreReadIsListedByTheNextRun(test *testing.T) {
	test.Parallel()

	for name, save := range movedSaves {
		for lister, goMod := range map[string]string{"in process": "", "go list": goDebugLine} {
			for _, each := range []struct{ isStale, isPutBack bool }{{false, false}, {false, true}, {true, false},
				{true, true}} {
				test.Run(fmt.Sprintf("%s, %s, stale %t, put back %t", name, lister, each.isStale, each.isPutBack), func(
					test *testing.T,
				) {
					test.Parallel()

					root := test.TempDir()
					writeListingFiles(test, root, movedFiles)
					appended("beside/go.mod", goMod)(test, root)
					runs := &aheadRuns{root: root, environment: []string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="},
						patterns: movedPatterns, store: newMemoryStore()}
					if first, _ := runs.next(test); first.inProcess != (goMod == "") {
						test.Fatalf("listed in process %t: %s", first.inProcess, first.goListReason)
					}
					if each.isStale {
						writeListingFiles(test, root, map[string]string{"stale/stale.go": "package stale\n"})
					}
					before := filesOf(test, root)
					goEnvironment, fingerprints := goEnvironmentOf(test, root, runs.environment), NewFingerprints()
					goEnvironment.ReadFoldersEarly(runs.patterns, runs.store, nil, fingerprints)
					if directories, _ := fingerprints.DirectoriesFingerprinted(); directories == 0 {
						test.Fatal("no folder was read early, so this proves nothing of it")
					}
					save(test, root)
					_, kept, listError := cachedList(goEnvironment, runs.patterns, runs.store, nil, nil, fingerprints,
						nil, nil)
					if listError != nil {
						test.Fatal(listError)
					}
					if each.isStale && kept {
						test.Error("a listing an earlier save moved was read kept")
					}
					if each.isPutBack {
						putBack(test, root, before)
					}
					runs.holdToFresh(test)
					if _, kept := runs.next(test); !kept {
						test.Error("a run after nothing more was saved lists again")
					}
				})
			}
		}
	}
}

// A run under a go flags overlay keeps no listing and reads none kept, so it reads no folder early for one, though the
// store holds one under its key (keepsListings).
func TestARunThatKeepsNoListingReadsNoFolderEarly(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, movedFiles)
	writeListingFiles(test, root, map[string]string{"overlay.json": "{}\n"})
	store := newMemoryStore()
	plain := &aheadRuns{root: root, environment: []string{"GOFLAGS="}, patterns: movedPatterns, store: store}
	plain.next(test)
	kept, isKept := store.KeptListing(listingKey(goEnvironmentOf(test, root, plain.environment), movedPatterns))
	goEnvironment := goEnvironmentOf(test, root, []string{"GOFLAGS=-overlay=" + root + "/overlay.json"})
	if keepError := store.KeepListing(listingKey(goEnvironment, movedPatterns), kept); keepError != nil || !isKept {
		test.Fatalf("the store kept a listing %t, and one under the overlay's key: %v", isKept, keepError)
	}
	fingerprints := NewFingerprints()
	goEnvironment.ReadFoldersEarly(movedPatterns, store, nil, fingerprints)
	if directories, _ := fingerprints.DirectoriesFingerprinted(); directories != 0 {
		test.Errorf("%d folders were read early for a listing nobody keeps", directories)
	}
}

// A listing decoded early answers one load (takeDecoded), so a load that asks again under the same key, once a newer
// listing is kept there, reads that one of the store.
func TestAListingDecodedEarlyIsHandedOutOnce(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	writeListingFiles(test, root, movedFiles)
	environment := []string{"GOOS=linux", "CGO_ENABLED=0", "GOFLAGS="}
	runs := &aheadRuns{root: root, environment: environment, patterns: movedPatterns, store: newMemoryStore()}
	runs.next(test)
	store := &countedStore{ListingStore: runs.store}
	fingerprints, key := NewFingerprints(), listingKey(goEnvironmentOf(test, root, environment), movedPatterns)
	early := fingerprints.decodesEarly(key).of(key, store)
	first := fingerprints.takeDecoded(key).of(key, store)
	reads := store.reads.Load()
	if len(early.Packages) == 0 || len(first.Packages) != len(early.Packages) || reads != 1 {
		test.Fatalf("%d packages decoded early and %d taken, over %d reads of the store, want the same over one",
			len(early.Packages), len(first.Packages), reads)
	}
	fingerprints.takeDecoded(key).of(key, store)
	if reads = store.reads.Load(); reads != 2 {
		test.Errorf("the second load to ask left the store read %d times, want it read again", reads)
	}
}

package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// A build's ran marker (#s8e6z0n) is an empty file of the store, its sum alone, at the place of a pack a run of the
// build wrote, or would have written had nothing changed, under the store's `ran` directory rather than `packs`: a
// pack can be gone where its build has run, so a pack alone cannot tell a build that has run from one that never has,
// and the marker tells it. It is in no shard's directory, so writing it moves no shard's stamp (ShardStamps), and it is
// written only when missing, so a settled run only stats it.
//
// The markers are swept with the packs, at the same moment, by the same decision (removeRanMarkersBut, #mqv5fbd): an
// identity's markers are kept exactly while its packs are, its own and those of the few other identities whose newest
// pack is the newest, so a marker's recency is its identity's newest pack's, never its own time. A marker is never
// marked used as it is read, so a run that only stats its markers writes nothing, and a kept identity's packs and
// markers live and die together, which is what the host's cold read asks of them (buildPacksMissing): two executables
// taking turns are both kept, and each finds its own markers, while each executable gone, a release's or a rebuild's,
// takes its directory of markers with it rather than leave one more forever.

// ranDirectoryName is the directory of a store that holds its ran markers, which no shard's two hex characters can
// name, so no Get reads one.
const ranDirectoryName = "ran"

// HasRun reports whether a run has marked place (MarkRan), by a stat alone: true for anything there but nothing, as
// HasPack is, so a marker that cannot be read is not taken for none.
func (store *Store) HasRun(place PackPlace) bool {
	_, statError := os.Stat(store.ranPath(place))
	return !errors.Is(statError, fs.ErrNotExist)
}

// MarkRan keeps the ran marker of place, unless one is there already, so a run that writes it once writes nothing
// again. Two runs marking at once both write, and the rename leaves one whole file (writeWhole).
func (store *Store) MarkRan(place PackPlace) error {
	if store.HasRun(place) {
		return nil
	}
	return store.writeWhole(store.ranPath(place), nil)
}

// ranPath is the file of place's ran marker.
func (store *Store) ranPath(place PackPlace) string {
	return filepath.Join(store.directory, ranDirectoryName, place.Identity.String(), place.Name.String())
}

// removeRanMarkersBut removes the ran markers of every executable identity of the store but those kept, by their
// directories' names, file by file and then each identity's directory, at the sweep of the packs, which decides kept
// (RemoveOtherIdentitiesPacks). An identity with markers and no packs directory is kept by no sweep, so it goes. A
// directory that is not an identity's, or a file in one that is neither a marker nor a marker's temporary file, is
// left alone, and nothing is removed recursively, so a link or a directory where a marker goes keeps its identity's
// directory with it.
func (store *Store) removeRanMarkersBut(kept map[string]bool) {
	directory := filepath.Join(store.directory, ranDirectoryName)
	// Ignored: a store with no ran directory has nothing to remove, and one that cannot be listed is swept by a later
	// run's, its markers no more than a few empty files meanwhile.
	identities, _ := os.ReadDir(directory)
	for _, identity := range identities {
		if !identity.IsDir() || !isKeyName(identity.Name()) || kept[identity.Name()] {
			continue
		}
		identityDirectory := filepath.Join(directory, identity.Name())
		// Ignored: as above, a directory that cannot be listed is left for a later run.
		markers, _ := os.ReadDir(identityDirectory)
		for _, marker := range markers {
			// A marker's name is its pack's, a key's hex, and a temporary file's begins with it (writeWhole).
			if !marker.Type().IsRegular() || !isKeyName(strings.Split(marker.Name(), ".")[0]) {
				continue
			}
			// Ignored: a marker that cannot be removed says only that a build ran, and a later run's sweep tries it
			// again.
			_ = os.Remove(filepath.Join(identityDirectory, marker.Name()))
		}
		// Ignored: a directory left holding what was not removed stays, and a later run's sweep tries it again.
		_ = os.Remove(identityDirectory)
	}
}

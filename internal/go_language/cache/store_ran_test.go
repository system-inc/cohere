package cache

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A ran marker is kept once (#s8e6z0n): it is missing until marked, there after, and written only the first time, so
// a second mark leaves the file as it was.
func TestARanMarkerIsKeptOnce(test *testing.T) {
	test.Parallel()

	store := Open(test.TempDir(), NewShardStamps(nil))
	if store.HasRun(samplePackPlace) {
		test.Fatal("an empty store holds a ran marker")
	}
	if markError := store.MarkRan(samplePackPlace); markError != nil {
		test.Fatal(markError)
	}
	marked, statError := os.Stat(store.ranPath(samplePackPlace))
	if statError != nil || !store.HasRun(samplePackPlace) {
		test.Fatalf("the store holds no ran marker once marked: %v", statError)
	}
	if markError := store.MarkRan(samplePackPlace); markError != nil {
		test.Fatal(markError)
	}
	if again, againError := os.Stat(store.ranPath(samplePackPlace)); againError != nil ||
		!again.ModTime().Equal(marked.ModTime()) || !os.SameFile(again, marked) {
		test.Errorf("a second mark wrote the marker again: %v", againError)
	}
}

// The sweep of the packs sweeps the ran markers with them, by the same decision (#mqv5fbd): a fourth executable's run
// keeps its own markers, however old its packs, and those of the keptOtherIdentities others whose newest pack is the
// newest, and removes the oldest's, its markers and then its directory, as it does an identity's whose markers have
// no packs beside them, which no sweep keeps.
func TestASweepRemovesTheRanMarkersOfTheIdentitiesWhosePacksItRemoves(test *testing.T) {
	test.Parallel()

	store := Open(test.TempDir(), nil)
	now := time.Now()
	// The sweep's own pack is the oldest of all, a month old, so only its identity keeps its markers.
	own := packOf(test, store, "w", now.Add(-30*24*time.Hour))
	swept := []struct {
		executable string
		place      PackPlace
		kept       bool
	}{
		{executable: "w", place: own, kept: true},
		// Each an hour older than the one before it, so the third, z, is past the kept few.
		{executable: "x", place: packOf(test, store, "x", now), kept: true},
		{executable: "y", place: packOf(test, store, "y", now.Add(-time.Hour)), kept: true},
		{executable: "z", place: packOf(test, store, "z", now.Add(-2*time.Hour))},
		{executable: "v", place: PackPlace{Identity: PackIdentity("v"), Name: PackName([]string{"v"})}},
	}
	if keptOtherIdentities != 2 {
		test.Fatalf("the test keeps two other identities, the sweep %d", keptOtherIdentities)
	}
	for _, identity := range swept {
		if markError := store.MarkRan(identity.place); markError != nil {
			test.Fatal(markError)
		}
	}
	store.RemoveOtherIdentitiesPacks(own.Identity)
	for _, identity := range swept {
		_, statError := os.Stat(filepath.Dir(store.ranPath(identity.place)))
		if identity.kept != store.HasRun(identity.place) || identity.kept == errors.Is(statError, fs.ErrNotExist) {
			test.Errorf("want %s's ran marker kept %t, got the marker %t and its directory %v", identity.executable,
				identity.kept, store.HasRun(identity.place), statError)
		}
	}
}

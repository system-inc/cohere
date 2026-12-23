package replace

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// pair is a target and the finished file beside it, as a write has them the moment before it replaces one with the
// other.
type pair struct {
	directory string
	target    string
	temporary string
}

func newPair(test *testing.T, held string) pair {
	test.Helper()
	directory := test.TempDir()
	made := pair{
		directory: directory,
		target:    filepath.Join(directory, "a.ts"),
		temporary: filepath.Join(directory, ".a.ts.cohere-1"),
	}
	save(test, made.target, held)
	save(test, made.temporary, "new")
	return made
}

// save writes text to path through a rename, as an editor saves.
func save(test *testing.T, path string, text string) {
	test.Helper()
	saving := path + ".saving"
	if writeError := os.WriteFile(saving, []byte(text), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
	if renameError := os.Rename(saving, path); renameError != nil {
		test.Fatal(renameError)
	}
}

// assertHolds fails unless the target holds want and nothing stands beside it.
func (files pair) assertHolds(test *testing.T, want string) {
	test.Helper()
	held, readError := os.ReadFile(files.target)
	if readError != nil {
		test.Fatal(readError)
	}
	if string(held) != want {
		test.Fatalf("the target holds %q, want %q", held, want)
	}
	entries, listError := os.ReadDir(files.directory)
	if listError != nil {
		test.Fatal(listError)
	}
	if len(entries) != 1 {
		test.Fatalf("something was left beside the target: %v", entries)
	}
}

// exchange stands in for the kernel's swap on every platform, three renames where nobody else is looking.
func exchange(one string, other string) error {
	aside := one + ".aside"
	return errors.Join(os.Rename(one, aside), os.Rename(other, one), os.Rename(aside, other))
}

// savingBefore is exchange with each of saves landing in the target right before one swap, in order.
func savingBefore(test *testing.T, files pair, saves ...string) func(string, string) error {
	swaps := 0
	return func(one string, other string) error {
		if swaps < len(saves) && saves[swaps] != "" {
			save(test, files.target, saves[swaps])
		}
		swaps++
		return exchange(one, other)
	}
}

// What Unchanged answers and leaves, for every moment somebody else can write: before it looks, between its look and
// its swap, and between that swap and the one that puts a save back, once and twice over. The last save is always what
// the file ends with, and the temporary file is always gone. Without reading what the swap brought out, each save after
// the look is lost.
func TestUnchangedReplacesOnlyWhatItWasMadeFrom(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name, held string
		saves      []string
		want       Outcome
		holds      string
	}{
		{name: "nobody writes", held: "old", want: Written, holds: "new"},
		{name: "a save before the look", held: "mine", want: Changed, holds: "mine"},
		{name: "another run wrote the same before the look", held: "new", want: Already, holds: "new"},
		{name: "a save after the look", held: "old", saves: []string{"mine"}, want: Changed, holds: "mine"},
		{name: "another run wrote the same after the look", held: "old", saves: []string{"new"}, want: Already,
			holds: "new"},
		{name: "a second save while the first is put back", held: "old", saves: []string{"mine", "mine again"},
			want: Changed, holds: "mine again"},
		{name: "a third save while the second is put back", held: "old", saves: []string{"one", "two", "three"},
			want: Changed, holds: "three"},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := newPair(test, testCase.held)
			outcome, unchangedError := unchanged(savingBefore(test, files, testCase.saves...), files.temporary,
				files.target, []byte("old"), []byte("new"))
			if unchangedError != nil || outcome != testCase.want {
				test.Fatalf("answered %d and %v, want %d", outcome, unchangedError, testCase.want)
			}
			files.assertHolds(test, testCase.holds)
		})
	}
}

// Where the file system has no swap the comparison and the rename are what there is: an unchanged file is replaced, and
// a changed one is kept.
func TestUnchangedRenamesWhereThereIsNoSwap(test *testing.T) {
	test.Parallel()
	none := func(string, string) error { return errors.ErrUnsupported }
	files := newPair(test, "old")
	if outcome, renamedError := unchanged(none, files.temporary, files.target, []byte("old"), []byte("new")); outcome !=
		Written || renamedError != nil {
		test.Fatalf("answered %d and %v, want it written", outcome, renamedError)
	}
	files.assertHolds(test, "new")

	saved := newPair(test, "mine")
	if outcome, keptError := unchanged(none, saved.temporary, saved.target, []byte("old"), []byte("new")); outcome !=
		Changed || keptError != nil {
		test.Fatalf("answered %d and %v, want it changed", outcome, keptError)
	}
	saved.assertHolds(test, "mine")
}

// A file removed before the look, after it, or while its last save is being put back, stays removed.
func TestUnchangedNeverBringsBackARemovedFile(test *testing.T) {
	test.Parallel()
	for _, testCase := range []struct {
		name string
		// removedOn is the swap the file is removed before, zero for before the look.
		removedOn int
	}{
		{name: "before the look"},
		{name: "after the look", removedOn: 1},
		{name: "while a save is put back", removedOn: 2},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := newPair(test, "old")
			remove := func() {
				if removeError := os.Remove(files.target); removeError != nil {
					test.Fatal(removeError)
				}
			}
			if testCase.removedOn == 0 {
				remove()
			}
			swaps := 0
			removing := func(one string, other string) error {
				swaps++
				if swaps == testCase.removedOn {
					remove()
					return os.ErrNotExist
				}
				save(test, files.target, "mine")
				return exchange(one, other)
			}
			outcome, unchangedError := unchanged(removing, files.temporary, files.target, []byte("old"), []byte("new"))
			if unchangedError != nil || outcome != Changed {
				test.Fatalf("answered %d and %v, want it changed", outcome, unchangedError)
			}
			entries, listError := os.ReadDir(files.directory)
			if listError != nil {
				test.Fatal(listError)
			}
			if len(entries) != 0 {
				test.Fatalf("the removed file, or something beside it, is back: %v", entries)
			}
		})
	}
}

// A save that can't be put back is never thrown away: the error names the file that still holds it.
func TestUnchangedKeepsASaveItCannotPutBack(test *testing.T) {
	test.Parallel()
	files := newPair(test, "old")
	refused := errors.New("the disk went away")
	swaps := 0
	outcome, unchangedError := unchanged(func(one string, other string) error {
		swaps++
		if swaps > 1 {
			return refused
		}
		save(test, files.target, "mine")
		return exchange(one, other)
	}, files.temporary, files.target, []byte("old"), []byte("new"))
	if outcome != Unsettled || !errors.Is(unchangedError, refused) ||
		!strings.Contains(unchangedError.Error(), files.temporary) {
		test.Fatalf("answered %d and %v, want the refusal naming %s", outcome, unchangedError, files.temporary)
	}
	if kept, readError := os.ReadFile(files.temporary); readError != nil || string(kept) != "mine" {
		test.Fatalf("the save is not in %s: %q, %v", files.temporary, kept, readError)
	}
}

// A file saved again before every swap ends the following of it, with the save that came out last kept and named.
func TestUnchangedStopsFollowingEndlessSaves(test *testing.T) {
	test.Parallel()
	files := newPair(test, "old")
	swaps := 0
	_, unchangedError := unchanged(func(one string, other string) error {
		swaps++
		save(test, files.target, strings.Repeat("mine", swaps))
		return exchange(one, other)
	}, files.temporary, files.target, []byte("old"), []byte("new"))
	if unchangedError == nil || swaps != swapBackLimit+1 {
		test.Fatalf("it swapped %d times and answered %v, want an error after %d", swaps, unchangedError,
			swapBackLimit+1)
	}
	if kept, readError := os.ReadFile(files.temporary); readError != nil || !strings.HasPrefix(string(kept), "mine") {
		test.Fatalf("no save is kept in %s: %q, %v", files.temporary, kept, readError)
	}
}

// The kernel's own swap exchanges the two files here, so the machines cohere is built and run on have it, and Unchanged
// doesn't quietly fall back to the rename on all of them.
func TestThisPlatformSwapsTwoFiles(test *testing.T) {
	test.Parallel()
	files := newPair(test, "old")
	swapError := swap(files.temporary, files.target)
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		if !errors.Is(swapError, errors.ErrUnsupported) {
			test.Fatalf("a platform with no swap answered %v", swapError)
		}
		return
	}
	if swapError != nil {
		test.Fatal(swapError)
	}
	target, targetError := os.ReadFile(files.target)
	temporary, temporaryError := os.ReadFile(files.temporary)
	if targetError != nil || temporaryError != nil || string(target) != "new" || string(temporary) != "old" {
		test.Fatalf("after the swap the target holds %q (%v) and the other %q (%v)", target, targetError, temporary,
			temporaryError)
	}
	if missingError := swap(files.temporary, files.target+".gone"); !errors.Is(missingError, os.ErrNotExist) {
		test.Fatalf("a swap with a missing file answered %v, want that it is missing", missingError)
	}
}

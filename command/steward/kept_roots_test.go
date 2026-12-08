//go:build unix

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	treestamp "github.com/system-inc/steward-go/source/tree"
)

// A directory inside the place swapped for a link to a copy of it before the proof is never read through: both the
// proof before the checkout (proveKeptEntries) and the stamp after it (stampSettledFiles) leave the copy's files their
// inode, modification time and change time, and read the files beneath the link as missed, while a file beside it is
// proven and stamped, and the proof names the link, only the one nearest the place, where the merge has a directory.
// Each directory's root is opened from its parent's by its one name (keptRoots), so neither a copy outside the place,
// linked by its whole path, nor one inside it, linked beside the directory, is reached. A root of the directory opened
// by its whole path from the place's root follows the second link, and one opened by path outright follows both.
func TestAProofNeverReadsThroughADirectorySwappedForALink(test *testing.T) {
	test.Parallel()
	files := map[string]string{"top.txt": "top\n", "a/b/c.txt": "gamma\n", "a/b/d.txt": "delta\n"}
	for _, row := range []struct {
		name string
		// swapped is the directory swapped for the link, slash-separated from the place.
		swapped string
		// copied is where the copy of swapped stands, its own directory's path, and target what the link names.
		copied func(place string, outside string) (string, string)
	}{
		{"a directory linked to a copy outside the place", "a/b", func(_ string, outside string) (string, string) {
			return filepath.Join(outside, "b"), filepath.Join(outside, "b")
		}},
		{"an ancestor linked to a copy beside it in the place", "a", func(place string, _ string) (string, string) {
			return filepath.Join(place, "copy"), "copy"
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			place, outside := filepath.Join(test.TempDir(), "place"), test.TempDir()
			listing := ""
			for _, path := range slices.Sorted(func(yield func(string) bool) {
				for path := range files {
					if !yield(path) {
						return
					}
				}
			}) {
				writeFixtureFile(test, filepath.Join(place, filepath.FromSlash(path)), files[path])
				listing += fmt.Sprintf("100644 blob %x\t%s\x00", gitBlobHash([]byte(files[path])), path)
			}
			copied, target := row.copied(place, outside)
			swapped := filepath.Join(place, filepath.FromSlash(row.swapped))
			if renameError := os.Rename(swapped, copied); renameError != nil {
				test.Fatal(renameError)
			}
			if linkError := os.Symlink(target, swapped); linkError != nil {
				test.Fatal(linkError)
			}
			copies := map[string]fileStatus{}
			for _, path := range []string{"a/b/c.txt", "a/b/d.txt"} {
				held := filepath.Join(copied, filepath.FromSlash(path[len(row.swapped)+1:]))
				copies[held] = statusOf(test, held)
			}
			entries := keptRootsEntries(test, listing)
			standing, closeError := proveKeptEntries(keptIndexRoot(test, place), entries, nil, keptIndexLater)
			if closeError != nil {
				test.Fatal(closeError)
			}
			if want := []string{row.swapped + " where the merge has a directory"}; !slices.Equal(standing, want) {
				test.Errorf("the proof found links standing at %q, not %q", standing, want)
			}
			for _, entry := range entries {
				want := entry.blob.path == "top.txt"
				if entry.proven != want || (!want && entry.stat != keptStat{}) {
					test.Errorf("the proof read %s as proven %t with %+v, want proven %t", entry.blob.path,
						entry.proven, entry.stat, want)
				}
			}
			missed, stampError := stampSettledFiles([]keptSettled{{checkout: keptCheckout{place: place},
				entries: keptRootsEntries(test, listing), written: time.Now()}}, true, keptStampSeams{now: time.Now,
				sleep: keptStampNoSleep(test)})
			want := []string{filepath.Join(place, "a", "b", "c.txt"), filepath.Join(place, "a", "b", "d.txt")}
			if stampError != nil || !slices.Equal(missed, want) {
				test.Errorf("the stamp missed %q (%v), not %q", missed, stampError, want)
			}
			stamp, timeError := treestamp.ObjectTime(fmt.Sprintf("%x", gitBlobHash([]byte(files["top.txt"]))))
			if information, statError := os.Lstat(filepath.Join(place, "top.txt")); timeError != nil ||
				statError != nil || !information.ModTime().Equal(stamp) {
				test.Errorf("top.txt, beside the link, isn't at its stamp %v (%v, %v)", stamp, timeError, statError)
			}
			for held, before := range copies {
				if after := statusOf(test, held); after != before {
					test.Errorf("the copy's %s was read through the link: %+v, then %+v", held, before, after)
				}
			}
		})
	}
}

// keptRootsEntries is the entries of listing, none proven, failing the test when they can't be read.
func keptRootsEntries(test *testing.T, listing string) []keptIndexEntry {
	test.Helper()
	entries, entriesError := keptIndexEntries(listing)
	if entriesError != nil {
		test.Fatal(entriesError)
	}
	return entries
}

package format

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/system-inc/cohere/internal/edit/write_root"
)

// WriteAllAtomically rewrites each file of files as one set, for files that only make sense together, as a rename's
// do: a file renamed alone leaves its references broken. Every file's new contents are staged in a temporary file
// beside it first, and only once every one is staged are they renamed into place, in the order of their names. A file
// that cannot be staged or written removes every temporary file and writes nothing. A rename into place that fails once
// others are in place puts the files already replaced back as they were, and partlyWritten names any it did not put
// back, the only case that leaves the set half written. A file outside root is refused as WriteAtomically refuses it,
// with its *write_root.OutsideRootError, before any file is placed, so the set is not written.
//
// A file that no longer holds the bytes its rewrite was made from refuses the whole set with its *ChangedFileError.
// Every file is asked before any is placed, so a save made during a long proof stops the set before it starts, and each
// is asked again right before it is placed. A file somebody saves after it was placed is never put back over what they
// saved: it is one of partlyWritten. A file that holds its new contents already was written by another run over the
// same tree, so it is done, and it is that run's: a set that stops leaves it as it is.
//
// Two names of one file, as a link and what it links to are, are written once, and refused when files would have the
// two hold different bytes.
func WriteAllAtomically(
	root write_root.WriteRoot, files map[string]Rewrite,
) (partlyWritten []string, writeError error) {
	return writeAllAtomically(root, files, putInPlace)
}

// writeAllAtomically is WriteAllAtomically with the step that puts a staged file in place given, so a test can fail a
// placement after others have succeeded, or save a file between two placements, neither of which a real file system can
// be asked for, and see the files already placed put back.
func writeAllAtomically(
	root write_root.WriteRoot,
	files map[string]Rewrite,
	place func(stagedFile) (bool, error),
) (partlyWritten []string, writeError error) {
	staged := make([]stagedFile, 0, len(files))
	removeStaged := func(from int) {
		for _, each := range staged[from:] {
			// Ignored: the temporary file is ours, and the error worth returning is the one that stopped the set.
			_ = os.Remove(each.temporary)
		}
	}
	nameOf := map[string]string{}
	for _, file := range slices.Sorted(maps.Keys(files)) {
		each, stageError := stage(root, file, files[file])
		if stageError != nil {
			removeStaged(0)
			return nil, stageError
		}
		if name, held := nameOf[each.target]; held {
			// Ignored: the temporary file is ours, and its target is staged already under its other name.
			_ = os.Remove(each.temporary)
			if !bytes.Equal(files[name].To, files[file].To) {
				removeStaged(0)
				return nil, fmt.Errorf("%s and %s are one file, which cannot hold what each is to hold", name, file)
			}
			continue
		}
		nameOf[each.target] = file
		staged = append(staged, each)
	}
	for _, each := range staged {
		if _, changedError := awaits(each); changedError != nil {
			removeStaged(0)
			return nil, changedError
		}
	}
	ours := make([]stagedFile, 0, len(staged))
	for index, each := range staged {
		placed, placeError := place(each)
		if placed {
			ours = append(ours, each)
		}
		if placeError == nil {
			continue
		}
		removeStaged(index + 1)
		for _, written := range ours {
			// Made from what the set put there, so a file saved since keeps what was saved.
			restoreError := WriteAtomically(root, written.file,
				Rewrite{From: written.rewrite.To, To: written.rewrite.From})
			if restoreError != nil {
				partlyWritten = append(partlyWritten, written.file)
				placeError = errors.Join(placeError, restoreError)
			}
		}
		return partlyWritten, placeError
	}
	return nil, nil
}

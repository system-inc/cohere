package format

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// savedSource is what somebody saves in a file while a run is on.
const savedSource = formattedSource + "\n// Mine is a line a person added while the run was on.\n"

// requireOnly fails unless directory holds exactly names, so a temporary file a refused write left behind is seen.
func requireOnly(test *testing.T, directory string, names ...string) {
	test.Helper()
	entries, readError := os.ReadDir(directory)
	if readError != nil {
		test.Fatal(readError)
	}
	held := make([]string, 0, len(entries))
	for _, entry := range entries {
		held = append(held, entry.Name())
	}
	if !slices.Equal(held, names) {
		test.Fatalf("%s holds %v, want %v", directory, held, names)
	}
}

// save writes contents over file, as an editor's save does.
func save(test *testing.T, file string, contents string) {
	test.Helper()
	if writeError := os.WriteFile(file, []byte(contents), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// threeFiles is a directory of three files that hold formattedSource, their paths in order, and the set that would have
// each hold callSource.
func threeFiles(test *testing.T) (string, []string, map[string]Rewrite) {
	test.Helper()
	root := test.TempDir()
	files := []string{}
	rewrites := map[string]Rewrite{}
	for _, name := range []string{"first.go", "second.go", "third.go"} {
		file := filepath.Join(root, name)
		save(test, file, formattedSource)
		files = append(files, file)
		rewrites[file] = Rewrite{From: []byte(formattedSource), To: []byte(callSource)}
	}
	return root, files, rewrites
}

// requireChanged fails unless writeError says file changed.
func requireChanged(test *testing.T, writeError error, file string) {
	test.Helper()
	var changed *ChangedFileError
	if !errors.As(writeError, &changed) || changed.File != file {
		test.Fatalf("want a ChangedFileError naming %s, got %v", file, writeError)
	}
}

// A file saved since its rewrite was made keeps what was saved, and one removed since stays removed: each write is
// refused by the file's name and leaves no temporary file.
func TestAFileChangedSinceItsRewriteWasMadeIsNotWritten(test *testing.T) {
	test.Parallel()

	file := writeFile(test, savedSource)
	root := rootOf(test, filepath.Dir(file))
	rewrite := Rewrite{From: []byte(formattedSource), To: []byte(callSource)}
	requireChanged(test, WriteAtomically(root, file, rewrite), file)
	requireContents(test, file, savedSource)
	requireOnly(test, filepath.Dir(file), "file.go")

	removed := writeFile(test, formattedSource)
	staged, stageError := stage(rootOf(test, filepath.Dir(removed)), removed, rewrite)
	if stageError != nil {
		test.Fatal(stageError)
	}
	if removeError := os.Remove(removed); removeError != nil {
		test.Fatal(removeError)
	}
	_, placeError := putInPlace(staged)
	requireChanged(test, placeError, removed)
	requireOnly(test, filepath.Dir(removed))
}

// The long-line wrap is made from the bytes the run read before its load, so a file saved while the load was on keeps
// what was saved: its wrap is declined, naming why. The wrap here is asked after the run read the file, and saves it.
func TestAFileSavedBeforeItsWrapIsWrittenKeepsTheSave(test *testing.T) {
	test.Parallel()

	file := writeFile(test, callSource)
	saving := func(string, []byte) Wrapping {
		save(test, file, savedSource)
		return Wrapping{Output: []byte(callWrapped), Lines: 1}
	}
	result := RunWrap([]Source{{File: file, Contents: []byte(callSource)}},
		Options{Write: true, Root: rootOf(test, filepath.Dir(file)), Wrap: saving})
	wantReason := "the wrap could not be written: " + (&ChangedFileError{File: file}).Error()
	if len(result.Changed) != 0 || len(result.WrapDeclined) != 1 || result.WrapDeclined[0].Reason != wantReason {
		test.Fatalf("want the wrap declined as %q, got %+v", wantReason, result)
	}
	requireContents(test, file, savedSource)
	requireOnly(test, filepath.Dir(file), "file.go")
}

// A set one of whose files was saved while its rewrites were being proven places none of them: every file is asked
// before the first is placed, so the last file's save costs the first no write.
func TestASetWithAFileSavedSinceIsNotStarted(test *testing.T) {
	test.Parallel()

	root, files, rewrites := threeFiles(test)
	save(test, files[2], savedSource)
	placements := 0
	counting := func(staged stagedFile) (bool, error) {
		placements++
		return putInPlace(staged)
	}
	partlyWritten, writeError := writeAllAtomically(rootOf(test, root), rewrites, counting)
	requireChanged(test, writeError, files[2])
	if placements != 0 || len(partlyWritten) != 0 {
		test.Fatalf("want no file placed, got %d placed, partly written %v", placements, partlyWritten)
	}
	requireContents(test, files[0], formattedSource)
	requireContents(test, files[1], formattedSource)
	requireContents(test, files[2], savedSource)
	requireOnly(test, root, "first.go", "second.go", "third.go")
}

// A file saved after the set began is asked again right before it is placed: the save is kept, and the file placed
// before it is put back, so the set is written nowhere.
func TestAFileSavedBetweenTwoPlacementsPutsTheSetBack(test *testing.T) {
	test.Parallel()

	root, files, rewrites := threeFiles(test)
	savedBetween := func(staged stagedFile) (bool, error) {
		if staged.file == files[1] {
			save(test, files[1], savedSource)
		}
		return putInPlace(staged)
	}
	partlyWritten, writeError := writeAllAtomically(rootOf(test, root), rewrites, savedBetween)
	requireChanged(test, writeError, files[1])
	if len(partlyWritten) != 0 {
		test.Fatalf("want every placed file put back, got partly written %v", partlyWritten)
	}
	requireContents(test, files[0], formattedSource)
	requireContents(test, files[1], savedSource)
	requireContents(test, files[2], formattedSource)
	requireOnly(test, root, "first.go", "second.go", "third.go")
}

// A file saved after the set placed it is never put back over the save: it keeps what was saved, which was made from
// what the set put there, and is named as partly written, so the run says the set is half there.
func TestAFileSavedAfterItWasPlacedIsNotPutBack(test *testing.T) {
	test.Parallel()

	const savedOverPlaced = callSource + "\n// Mine is a line a person added while the run was on.\n"
	root, files, rewrites := threeFiles(test)
	savedAfter := func(staged stagedFile) (bool, error) {
		if staged.file == files[2] {
			save(test, files[0], savedOverPlaced)
			save(test, files[2], savedSource)
		}
		return putInPlace(staged)
	}
	partlyWritten, writeError := writeAllAtomically(rootOf(test, root), rewrites, savedAfter)
	requireChanged(test, writeError, files[2])
	if !slices.Equal(partlyWritten, files[:1]) {
		test.Fatalf("want the first file alone partly written, got %v", partlyWritten)
	}
	requireContents(test, files[0], savedOverPlaced)
	requireContents(test, files[1], formattedSource)
	requireContents(test, files[2], savedSource)
	requireOnly(test, root, "first.go", "second.go", "third.go")
}

// A file the set names twice, as itself and through a link, is written once when both names ask the same of it, and
// refuses the set when they do not. Written twice, the second write would find the first's bytes and read them as a
// save.
func TestAFileASetNamesTwiceIsWrittenOnce(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	file, link := filepath.Join(root, "file.go"), filepath.Join(root, "link.go")
	save(test, file, formattedSource)
	if linkError := os.Symlink("file.go", link); linkError != nil {
		test.Fatal(linkError)
	}
	rewrite := Rewrite{From: []byte(formattedSource), To: []byte(callSource)}
	if _, writeError := WriteAllAtomically(rootOf(test, root),
		map[string]Rewrite{file: rewrite, link: rewrite}); writeError != nil {
		test.Fatalf("one file under two names was refused: %v", writeError)
	}
	requireContents(test, file, callSource)
	if _, linkError := os.Readlink(link); linkError != nil {
		test.Fatalf("the link was replaced: %v", linkError)
	}

	_, writeError := WriteAllAtomically(rootOf(test, root), map[string]Rewrite{
		file: {From: []byte(callSource), To: []byte(formattedSource)},
		link: {From: []byte(callSource), To: []byte(reformattedSource)},
	})
	if writeError == nil {
		test.Fatal("one file was asked to hold two texts, and the set was written")
	}
	requireContents(test, file, callSource)
	requireOnly(test, root, "file.go", "link.go")
}

// A file that holds its new contents already was written by another run over the same tree, as two minds formatting one
// checkout at once do, and is done: neither a write nor the wrap says it changed. Refused, the second of two runs that
// agree would fail.
func TestAFileAnotherRunWroteFirstIsDone(test *testing.T) {
	test.Parallel()

	file := writeFile(test, callSource)
	rewrite := Rewrite{From: []byte(formattedSource), To: []byte(callSource)}
	if writeError := WriteAtomically(rootOf(test, filepath.Dir(file)), file, rewrite); writeError != nil {
		test.Fatalf("a file that holds its new contents was refused: %v", writeError)
	}
	requireContents(test, file, callSource)
	requireOnly(test, filepath.Dir(file), "file.go")

	wrapped := writeFile(test, callSource)
	first := func(string, []byte) Wrapping {
		save(test, wrapped, callWrapped)
		return Wrapping{Output: []byte(callWrapped), Lines: 1}
	}
	result := RunWrap([]Source{{File: wrapped, Contents: []byte(callSource)}},
		Options{Write: true, Root: rootOf(test, filepath.Dir(wrapped)), Wrap: first})
	if len(result.WrapDeclined) != 0 || len(result.Changed) != 1 || !result.Changed[0].Written {
		test.Fatalf("want the wrap another run wrote counted as written, got %+v", result)
	}
}

// Two runs that write one set at once both finish it, whichever places each file: here the other run placed the first
// file before this one began, and the last between two of this one's placements.
func TestASetAnotherRunIsWritingTooIsFinished(test *testing.T) {
	test.Parallel()

	root, files, rewrites := threeFiles(test)
	save(test, files[0], callSource)
	besideAnother := func(staged stagedFile) (bool, error) {
		if staged.file == files[2] {
			save(test, files[2], callSource)
		}
		return putInPlace(staged)
	}
	partlyWritten, writeError := writeAllAtomically(rootOf(test, root), rewrites, besideAnother)
	if writeError != nil || len(partlyWritten) != 0 {
		test.Fatalf("want the set finished, got %v, partly written %v", writeError, partlyWritten)
	}
	for _, file := range files {
		requireContents(test, file, callSource)
	}
	requireOnly(test, root, "first.go", "second.go", "third.go")
}

// A set that stops puts back only what it placed: the file another run wrote first keeps that run's contents, since
// putting it back would undo a write this set never made.
func TestASetThatStopsLeavesWhatAnotherRunWrote(test *testing.T) {
	test.Parallel()

	root, files, rewrites := threeFiles(test)
	save(test, files[0], callSource)
	stopped := func(staged stagedFile) (bool, error) {
		if staged.file == files[2] {
			save(test, files[2], savedSource)
		}
		return putInPlace(staged)
	}
	partlyWritten, writeError := writeAllAtomically(rootOf(test, root), rewrites, stopped)
	requireChanged(test, writeError, files[2])
	if len(partlyWritten) != 0 {
		test.Fatalf("want the one file this set placed put back, got partly written %v", partlyWritten)
	}
	requireContents(test, files[0], callSource)
	requireContents(test, files[1], formattedSource)
	requireContents(test, files[2], savedSource)
}

// A run that writes names the files another run formatted first, whose bytes on disk are what gofmt makes of the bytes
// its caller holds, and no other: not one the disk holds as the caller does, nor one somebody saved with a change of
// their own, formatted though it is. A check reads what its caller holds, so it names none.
func TestARunNamesTheFilesAnotherRunFormattedFirst(test *testing.T) {
	test.Parallel()

	root := test.TempDir()
	alike := filepath.Join(root, "alike.go")
	first := filepath.Join(root, "first.go")
	saved := filepath.Join(root, "saved.go")
	save(test, alike, unformattedSource)
	save(test, first, reformattedSource)
	save(test, saved, savedSource)
	files := []string{alike, first, saved}
	held := func(string) ([]byte, bool) { return []byte(unformattedSource), true }
	if checked := Run(files, Options{Held: held}); len(checked.FormattedFirst) != 0 {
		test.Fatalf("a check, which reads what is held, names %v", checked.FormattedFirst)
	}
	written := Run(files, Options{Write: true, Root: rootOf(test, root), Held: held})
	if !slices.Equal(written.FormattedFirst, []string{first}) {
		test.Fatalf("want the file another run formatted named alone, got %v", written.FormattedFirst)
	}
}

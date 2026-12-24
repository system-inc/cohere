//go:build linux || darwin

package format

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// placeWhile puts staged in place with between run after the write read what its file holds and before it replaces the
// file, where no other test can stand. A pipe takes the file's name, so the write's read of it goes on until this
// closes the pipe: it gives the read the bytes the write was made from, runs between, which puts something else under
// the file's name, and only then lets the read end.
func placeWhile(test *testing.T, staged stagedFile, between func()) (bool, error) {
	test.Helper()
	if pipeError := errors.Join(os.Remove(staged.target), syscall.Mkfifo(staged.target, 0o644)); pipeError != nil {
		test.Fatal(pipeError)
	}
	given := make(chan error, 1)
	go func() {
		pipe, openError := os.OpenFile(staged.target, os.O_WRONLY, 0)
		if openError != nil {
			given <- openError
			return
		}
		_, writeError := pipe.Write(staged.rewrite.From)
		between()
		given <- errors.Join(writeError, pipe.Close())
	}()
	placed, placeError := putInPlace(staged)
	select {
	case givenError := <-given:
		if givenError != nil {
			test.Fatal(givenError)
		}
	case <-time.After(time.Minute):
		test.Fatal("the write never read the file it was to replace")
	}
	return placed, placeError
}

// saveByRename puts contents under file's name as an editor that saves through a rename does. It runs beside the test,
// so it reports a failure without stopping it.
func saveByRename(test *testing.T, file string, contents string) {
	test.Helper()
	saving := filepath.Join(test.TempDir(), "saving")
	saveError := errors.Join(os.WriteFile(saving, []byte(contents), 0o644), os.Rename(saving, file))
	if saveError != nil {
		test.Error(saveError)
	}
}

// A save that lands after the write read the file and before it replaces it is kept, and the write says the file
// changed. A comparison and a rename lose it, since a rename never asks what it replaces.
func TestASaveBetweenTheReadAndTheReplacementIsKept(test *testing.T) {
	test.Parallel()

	file := writeFile(test, formattedSource)
	staged, stageError := stage(rootOf(test, filepath.Dir(file)), file,
		Rewrite{From: []byte(formattedSource), To: []byte(callSource)})
	if stageError != nil {
		test.Fatal(stageError)
	}
	placed, placeError := placeWhile(test, staged, func() { saveByRename(test, file, savedSource) })
	requireChanged(test, placeError, file)
	if placed {
		test.Fatal("the write says it placed a file it left to a save")
	}
	requireContents(test, file, savedSource)
	requireOnly(test, filepath.Dir(file), "file.go")
}

// A write that fails after the file took its new contents is put back with the rest of its set, so the set is written
// nowhere. Here a directory takes the file's name between the write's read and its replacement, so what came out cannot
// be read: it stays beside the file, under the name the error gives. Counted as a file never placed, it would keep the
// new contents while the run said that nothing was written.
func TestAWriteThatFailsOnceItsFileIsReplacedIsPutBackWithItsSet(test *testing.T) {
	test.Parallel()

	root, files, rewrites := threeFiles(test)
	stranded := ""
	replacedByDirectory := func(staged stagedFile) (bool, error) {
		if staged.file != files[1] {
			return putInPlace(staged)
		}
		stranded = staged.temporary
		return placeWhile(test, staged, func() {
			if directoryError := errors.Join(os.Remove(files[1]), os.Mkdir(files[1], 0o755)); directoryError != nil {
				test.Error(directoryError)
			}
		})
	}
	partlyWritten, writeError := writeAllAtomically(rootOf(test, root), rewrites, replacedByDirectory)
	if writeError == nil || !strings.Contains(writeError.Error(), stranded) {
		test.Fatalf("want an error naming %s, which holds what came out, got %v", stranded, writeError)
	}
	if len(partlyWritten) != 0 {
		test.Fatalf("want every file put back, got partly written %v", partlyWritten)
	}
	for _, file := range files {
		requireContents(test, file, formattedSource)
	}
	requireOnly(test, root, filepath.Base(stranded), "first.go", "second.go", "third.go")
}

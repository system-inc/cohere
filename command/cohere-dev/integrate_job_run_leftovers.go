package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// The tests' leftovers, removed beside the checks (#ca09g8n). J-qy8mqym's Tests step ran 78.5 s, and the box's own
// steps in it add to about 70: two things in the gap said no seconds. The job measured and removed the work directories
// its go tests kept, 1,074,464 KiB, with a `du` and a removal on the step's path, and the script's exit removed the
// tests' temporary directory, every directory of it given back its write first. Both are the job's own scratch, which
// nothing reads once the tests' logs are read, so each is renamed aside, one rename on its volume, and measured and
// removed beside the checks, the account saying each one's size and seconds once the checks end, and how long the job
// then waited for them. A job killed before its end leaves them aside, and the next job's tests remove them first.

// leftoversDirectory is where the tests' leftovers wait to be removed, under the job's own scratch.
func (job *integrateJobRun) leftoversDirectory() string {
	return filepath.Join(job.scratch, "leftovers")
}

// testsTemporary is the tests' temporary directory as macBoxTemporaryBlock makes it in an integrate job: `temporary`
// in the kept cache when one is kept, else in the script's base, macBoxScratch under the job's home, which holds the
// job's own scratch.
func (job *integrateJobRun) testsTemporary() string {
	if job.cache != "" {
		return filepath.Join(job.cache, "temporary")
	}
	return filepath.Join(filepath.Dir(job.scratch), "temporary")
}

// removeLeftLeftovers removes what a job killed before its end left in leftoversDirectory, saying its seconds when
// there was anything, before the tests make new ones.
func (job *integrateJobRun) removeLeftLeftovers() {
	aside := job.leftoversDirectory()
	if _, statError := os.Lstat(aside); errors.Is(statError, fs.ErrNotExist) {
		return
	}
	started := time.Now()
	if removeError := removeWhole(aside); removeError != nil {
		job.say("disk leftovers a job before left at %s weren't removed: %v", aside, removeError)
		return
	}
	job.say("disk leftovers a job before left at %s removed in %s", aside, integrateJobSeconds(time.Since(started)))
}

// setAsideLeftovers renames each of leftovers, a name for the account and its path, into leftoversDirectory and starts
// measuring and removing them there, beside whatever the job runs next, for awaitLeftovers to say. A path that isn't
// there is nothing to set aside, and one that can't be renamed is removed where it lies, on the step's path as
// before, its seconds said.
func (job *integrateJobRun) setAsideLeftovers(leftovers [][2]string) {
	aside := job.leftoversDirectory()
	makeError := os.MkdirAll(aside, 0o755)
	moved := [][3]string{}
	for index, leftover := range leftovers {
		if _, statError := os.Lstat(leftover[1]); errors.Is(statError, fs.ErrNotExist) {
			continue
		}
		// The job's own temporary directory is what the checks after write in, so a leftover holding it stays.
		if temporary := os.Getenv("TMPDIR"); temporary != "" && isWithin(filepath.Clean(temporary), leftover[1]) {
			job.say("disk %s at %s holds the job's own TMPDIR, so it stays", leftover[0], leftover[1])
			continue
		}
		target := filepath.Join(aside, fmt.Sprintf("%d-%s", index, filepath.Base(leftover[1])))
		renameError := makeError
		if renameError == nil {
			renameError = os.Rename(leftover[1], target)
		}
		if renameError != nil {
			started := time.Now()
			if removeError := removeWhole(leftover[1]); removeError != nil {
				job.say("disk %s at %s couldn't be set aside (%v), nor removed in place: %v", leftover[0],
					leftover[1], renameError, removeError)
				continue
			}
			job.say("disk %s at %s couldn't be set aside (%v), so removed in place in %s", leftover[0], leftover[1],
				renameError, integrateJobSeconds(time.Since(started)))
			continue
		}
		moved = append(moved, [3]string{leftover[0], leftover[1], target})
	}
	if len(moved) == 0 {
		return
	}
	removed := make(chan []string, 1)
	job.leftovers = removed
	go func() {
		said := []string{}
		for _, leftover := range moved {
			sized := time.Now()
			size, sizeError := sizeKilobytes(leftover[2])
			sizeSpent := time.Since(sized)
			started := time.Now()
			removeError := removeWhole(leftover[2])
			line := fmt.Sprintf("disk %s %d KiB at %s (du -sk, %s), removed beside the checks in %s", leftover[0],
				size, leftover[1], integrateJobSeconds(sizeSpent), integrateJobSeconds(time.Since(started)))
			if sizeError != nil {
				line = fmt.Sprintf("disk %s at %s unmeasured (%v), removed beside the checks in %s", leftover[0],
					leftover[1], sizeError, integrateJobSeconds(time.Since(started)))
			}
			if removeError != nil {
				line += fmt.Sprintf(", and the removal failed: %v", removeError)
			}
			said = append(said, line)
		}
		// Ignored: a directory a failed removal left something in stays, said above, for the next job to remove.
		_ = os.Remove(aside)
		removed <- said
	}()
}

// awaitLeftovers waits for the leftovers setAsideLeftovers is removing, says each, and how long the job waited for
// them after the steps before, and does nothing when none were set aside.
func (job *integrateJobRun) awaitLeftovers() {
	if job.leftovers == nil {
		return
	}
	started := time.Now()
	said := <-job.leftovers
	job.leftovers = nil
	for _, line := range said {
		job.say("%s", line)
	}
	job.say("disk leftovers waited for %s after the steps", integrateJobSeconds(time.Since(started)))
}

// isWithin reports whether place is directory or lies under it, both clean paths.
func isWithin(place string, directory string) bool {
	relative, relativeError := filepath.Rel(directory, place)
	return relativeError == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

// removeWhole removes path and everything under it, first giving every directory its owner's read, write and search,
// since a test may leave one read-only, and a go command's module cache is written so: os.RemoveAll can't empty a
// directory its owner can't write. A path that isn't there is removed already.
func removeWhole(path string) error {
	walkError := filepath.WalkDir(path, func(place string, entry fs.DirEntry, pathError error) error {
		if pathError != nil {
			// Ignored: an entry gone or unreadable is the removal's to say, which reads it again below.
			return nil
		}
		if !entry.IsDir() {
			return nil
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return nil
		}
		if mode := information.Mode().Perm(); mode&0o700 != 0o700 {
			return os.Chmod(place, mode|0o700)
		}
		return nil
	})
	if walkError != nil {
		return fmt.Errorf("giving %s back its owner's write: %w", path, walkError)
	}
	return os.RemoveAll(path)
}

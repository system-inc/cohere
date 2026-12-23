package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// standingCheckout is a checkout about to be archived and taken out: where it is, its path in the worktree, empty for
// the worktree itself, the repository it is a worktree of, the commit it left main at, what it held when it was read,
// and whether it holds work of its own, as a clean copy of a submodule doesn't.
type standingCheckout struct {
	directory  string
	path       string
	repository string
	left       string
	reading    checkoutReading
	holdsWork  bool
}

// stillAsRead is why the checkout isn't as it was read, or nil when its head, its untracked files' modes and bytes, and
// the patch of its tracked files are the same, no other file is there, git was told to pass nothing by, and it
// ignores none but caches.
func (checkout standingCheckout) stillAsRead() error {
	head, headError := gitOutput(checkout.directory, "rev-parse", "HEAD")
	if headError != nil {
		return headError
	}
	if head != checkout.reading.head {
		return fmt.Errorf("%s moved to %s as it was being taken out", checkout.directory, shortCommit(head))
	}
	untracked, untrackedError := untrackedFiles(checkout.directory)
	if untrackedError != nil {
		return untrackedError
	}
	for _, name := range checkout.reading.untracked {
		standing, readError := fileReading(filepath.Join(checkout.directory, filepath.FromSlash(name)))
		if readError != nil {
			return readError
		}
		if standing != checkout.reading.files[name] {
			return fmt.Errorf("%s changed as its worktree was being taken out", name)
		}
	}
	for _, name := range untracked {
		if !slices.Contains(checkout.reading.untracked, name) {
			return fmt.Errorf("%s appeared as its worktree was being taken out", name)
		}
	}
	links, linksError := project.GitlinksOf(checkout.directory)
	if linksError != nil {
		return linksError
	}
	patch, patchError := checkoutPatch(checkout.directory, links)
	if patchError != nil {
		return patchError
	}
	if !bytes.Equal(patch, checkout.reading.patch) {
		return fmt.Errorf("a tracked file of %s changed as it was being taken out", checkout.directory)
	}
	// The patch leaves out an edit git was told to pass by since the last look, and a pin staged since.
	if passedByError := checkNothingPassedBy(checkout.directory); passedByError != nil {
		return passedByError
	}
	if stagedError := checkNothingStagedAlone(checkout.directory); stagedError != nil {
		return stagedError
	}
	return checkIgnoredAreCaches(checkout.directory)
}

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// git keeps no lock over a repository's worktree registrations, `worktrees/<id>` in its common git directory, and an
// add writes its registration a file at a time. A `git worktree list`, `add` or `remove`, or a `git fetch`, reads every
// registration the repository holds, and stops when it meets one whose commondir file is there and still empty, as
// another hand's add leaves it for a moment: two hands making worktrees at once failed that way (#74dhqk4). So every
// git command steward runs that reads or changes a repository's registrations holds an exclusive lock on a file in
// that repository's common git directory, registrationsLockName. An add holds it only to register the worktree,
// `--no-checkout`, and checks the worktree out after with the lock let go, as git's own add checks one out, by
// `git reset --hard` in it, so no hand waits on another's checkout of 70,000 files.

// registrationsLockName is the lock steward holds over a repository's worktree registrations, a file in its common git
// directory, where git reads only the files it knows.
const registrationsLockName = "steward-worktrees.lock"

// registrationsWait is how long a hand waits for another to let the registrations go before it stops, saying so. A
// hand holds them for a git command over the registrations or a fetch, seconds at most.
const registrationsWait = 10 * time.Minute

// registrationsPoll is how often a waiting hand tries the lock again.
const registrationsPoll = 20 * time.Millisecond

// commonGitDirectory is the common git directory of the repository the worktree at path belongs to, where its
// registrations are kept.
func commonGitDirectory(path string) (string, error) {
	common, gitOutputError := gitOutput(path, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if gitOutputError != nil {
		return "", fmt.Errorf("reading the git directory of %s: %w", path, gitOutputError)
	}
	return common, nil
}

// holdingRegistrations runs run holding the lock on the worktree registrations of the repository whose common git
// directory is common, waiting up to registrationsWait for another hand to let it go.
func holdingRegistrations(common string, run func() error) error {
	place := filepath.Join(common, registrationsLockName)
	lock, openError := os.OpenFile(place, os.O_CREATE|os.O_RDWR, 0o644)
	if openError != nil {
		return fmt.Errorf("opening %s, the lock over %s's worktrees: %w", place, common, openError)
	}
	// Ignored: the lock file is never written, and its lock goes with the descriptor.
	defer lock.Close()
	deadline := time.Now().Add(registrationsWait)
	for said := false; ; said = true {
		taken, tryLockFileError := tryLockFile(lock)
		if tryLockFileError != nil {
			return fmt.Errorf("taking %s, the lock over %s's worktrees: %w", place, common, tryLockFileError)
		}
		if taken {
			break
		}
		if !said {
			fmt.Fprintf(streams.Errors, "steward: waiting for another hand to let go of %s, the lock over %s's "+
				"worktrees\n", place, common)
			streams.Show(streams.Errors)
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("another hand has held %s, the lock over %s's worktrees, for %s, so this goes no "+
				"further", place, common, registrationsWait)
		}
		time.Sleep(registrationsPoll)
	}
	defer unlockFile(lock)
	return run()
}

// registeredGitCombined runs gitCombined in directory holding the registrations of the repository whose common git
// directory is common, for a git command that reads or changes them.
func registeredGitCombined(common string, directory string, arguments ...string) (string, error) {
	output := ""
	var gitCombinedError error
	if holdError := holdingRegistrations(common, func() error {
		output, gitCombinedError = gitCombined(directory, arguments...)
		return nil
	}); holdError != nil {
		return "", holdError
	}
	return output, gitCombinedError
}

// registeredGitOutput is registeredGitCombined for a command whose standard output alone is read, as gitOutput reads
// it.
func registeredGitOutput(common string, directory string, arguments ...string) (string, error) {
	output := ""
	var gitOutputError error
	if holdError := holdingRegistrations(common, func() error {
		output, gitOutputError = gitOutput(directory, arguments...)
		return nil
	}); holdError != nil {
		return "", holdError
	}
	return output, gitOutputError
}

// addRegisteredWorktree adds a detached worktree at path, at commit, of the repository whose common git directory is
// common, run as git in directory with leading before `worktree add` (a --git-dir, or nothing), and with --force
// when force. It registers the worktree holding the registrations (registerWorktree), then checks it out with them let
// go (checkOutRegistered). It returns what git said.
func addRegisteredWorktree(common string, directory string, leading []string, path string, commit string,
	force bool) (string, error) {
	if output, registerError := registerWorktree(common, directory, leading, path, commit,
		force); registerError != nil {
		return output, registerError
	}
	return checkOutRegistered(path)
}

// registerWorktree registers a worktree as addRegisteredWorktree does and checks nothing out, so a caller can mark it
// in its git directory before it holds a file.
func registerWorktree(common string, directory string, leading []string, path string, commit string,
	force bool) (string, error) {
	arguments := append(slices.Clone(leading), "worktree", "add", "--quiet", "--no-checkout")
	if force {
		arguments = append(arguments, "--force")
	}
	arguments = append(arguments, "--detach", path, commit)
	return registeredGitCombined(common, directory, arguments...)
}

// checkOutRegistered checks out the head of the worktree at path that registerWorktree registered, as git's own add
// does after registering one: `git reset --hard --no-recurse-submodules` in it.
func checkOutRegistered(path string) (string, error) {
	return gitCombined(path, "reset", "--hard", "--quiet", "--no-recurse-submodules")
}

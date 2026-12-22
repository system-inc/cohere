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

// unlandedCommits lists, one a line, the commits of the worktree at path that base, origin/main's commit, doesn't hold:
// empty when its work has landed. A move, a removal and a retirement all read it, so they agree on what is landed.
//
// origin/main is where a pull request lands, so a commit it holds is landed though the checkout of main's own branch
// never saw it. So is a commit whose patch origin/main holds, by patch id: a lead brings a hand's unit home by
// cherry-pick, or cuts a branch again for a long subject, which gives it a new hash, and base..`HEAD` would refuse that
// hand's worktree for good. And so is one whose patch differs but whose every file reached origin/main as it left it
// (filesLanded), as a branch cut again over a neighbor's change, or together with another commit, lands it (#51bjpvt).
//
// The patches are read by `git log --cherry-pick --right-only base...HEAD`, which marks a commit landed exactly as `git
// cherry base HEAD` marks one `-`: both drop a commit whose patch id a commit on base's side holds. They differ on a
// merge: git cherry passes merge commits by, so a worktree whose only commit of its own is a merge, holding a
// conflict's resolution, would read as landed and be retired, and this lists the merge, which has no patch id and whose
// files are not read, as unlanded.
func unlandedCommits(path string, base string) (string, error) {
	listing, listingError := gitOutput(path, "log", "--format=%H%x09%P%x09%h %s", "--cherry-pick", "--right-only",
		base+"...HEAD")
	if listingError != nil || listing == "" {
		return "", listingError
	}
	// Ignored: histories that share no commit have no place the worktree left main at, so nothing reads as landed after
	// it.
	left, _ := gitOutput(path, "merge-base", base, "HEAD")
	// What main's commits put where since the worktree left, read once for all of its commits and only when one asks.
	var landed map[string]bool
	unlanded := []string{}
	for line := range strings.SplitSeq(listing, "\n") {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			return "", fmt.Errorf("git log listed a commit as %q", line)
		}
		if left != "" && len(strings.Fields(fields[1])) == 1 {
			if landed == nil {
				// --full-history, since git would leave out a side branch whose change main later undid. Every path is
				// read, not the commits' alone, so none has to be spelled to git as git printed it.
				listed, listedError := gitOutput(path, "log", "--full-history", "--raw", "--no-renames", "--no-abbrev",
					"--format=", left+".."+base)
				if listedError != nil {
					return "", listedError
				}
				landed = changedFiles(listed)
			}
			recut, recutError := filesLanded(path, fields[0], landed)
			if recutError != nil {
				return "", recutError
			}
			if recut {
				continue
			}
		}
		unlanded = append(unlanded, fields[2])
	}
	return strings.Join(unlanded, "\n"), nil
}

// filesLanded reports whether every file commit changed is in landed, what main's commits did since the worktree left
// it (changedFiles): at the mode and content commit left it, or taken out where commit took it out. Only since then:
// a commit that puts a file back as it was before holds content main once had, and is work main doesn't hold. A
// commit that changed no file has none to find, so it is never landed by this.
func filesLanded(path string, commit string, landed map[string]bool) (bool, error) {
	changed, changedError := gitOutput(path, "diff-tree", "-r", "--raw", "--no-commit-id", "--no-renames",
		"--no-abbrev", commit)
	if changedError != nil {
		return false, changedError
	}
	files := changedFiles(changed)
	for file := range files {
		if !landed[file] {
			return false, nil
		}
	}
	return len(files) > 0, nil
}

// changedFiles is each file git's raw listing says a commit changed, as its mode and content after and its path. git
// writes a line `:<mode before> <mode after> <hash before> <hash after> <letter>`, a tab and the path, the mode and
// hash after all zeros for a file taken out.
func changedFiles(listing string) map[string]bool {
	files := map[string]bool{}
	for line := range strings.SplitSeq(listing, "\n") {
		change, path, isChange := strings.Cut(line, "\t")
		fields := strings.Fields(change)
		if !isChange || !strings.HasPrefix(change, ":") || len(fields) != 5 {
			continue
		}
		files[fields[1]+" "+fields[3]+"\t"+path] = true
	}
	return files
}

// clearEmptyModules takes out the folder of submodule repositories in the git directory of the worktree at path when it
// is empty: git refuses to remove a worktree whose git directory holds one, whatever is in it, and an old checkout can
// leave it behind. os.Remove takes only an empty folder, so one that holds a repository stays, and git's refusal with
// it.
func clearEmptyModules(path string) error {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return gitDirectoryError
	}
	modules := filepath.Join(gitDirectory, "modules")
	entries, readError := os.ReadDir(modules)
	if errors.Is(readError, fs.ErrNotExist) || readError == nil && len(entries) > 0 {
		return nil
	}
	if readError != nil {
		return readError
	}
	return os.Remove(modules)
}

// stewardUnlandedMarker is the file steward writes in a named worktree's own git directory when a make's retiring finds
// it holds commits origin/main doesn't: the head it read them at.
const stewardUnlandedMarker = "steward-unlanded"

// worktreeUnlandedFor is how long that finding stands before a make reads the worktree again. Reading one costs a
// walk of main's commits since it left, about two seconds, and dozens of idle worktrees hold commits that will never
// land, so every make read each of them again. A worktree whose work lands meanwhile is retired up to a day later
// than it could be.
const worktreeUnlandedFor = 24 * time.Hour

// knownUnlanded reports whether a make found the worktree at path to hold unlanded commits within worktreeUnlandedFor,
// at the head it still stands at.
func knownUnlanded(path string) bool {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	if gitDirectoryError != nil {
		return false
	}
	marker := filepath.Join(gitDirectory, stewardUnlandedMarker)
	information, statError := os.Stat(marker)
	if statError != nil || time.Since(information.ModTime()) >= worktreeUnlandedFor {
		return false
	}
	found, readError := os.ReadFile(marker)
	head, headError := gitOutput(path, "rev-parse", "HEAD")
	return readError == nil && headError == nil && string(found) == head
}

// markUnlanded keeps that the worktree at path holds unlanded commits at its head now (knownUnlanded). It says nothing
// and fails nothing: a marker it can't write costs the next make another read.
func markUnlanded(path string) {
	gitDirectory, gitDirectoryError := worktreeGitDirectory(path)
	head, headError := gitOutput(path, "rev-parse", "HEAD")
	if gitDirectoryError != nil || headError != nil {
		return
	}
	// Ignored: as above.
	_ = os.WriteFile(filepath.Join(gitDirectory, stewardUnlandedMarker), []byte(head), 0o644)
}

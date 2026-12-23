package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/go_language/project"
)

// checkNothingPassedBy refuses the checkout at directory, a worktree or its own copy of a submodule, when git was told
// to pass changes by in any file of it, by skip-worktree or assume-unchanged, edited or not. An edit to such a file
// shows in no status and no diff, and git's own `worktree remove` takes it without a word, so a checkout that reads
// clean may hold somebody's work. Every road that removes or moves one asks this last, once everything else let it go,
// and a listing that can't be read refuses too.
//
// The refusal is one line however many files are flagged: it names the first and counts them. A sparse checkout, which
// flags every file it leaves out, is refused by that name, with the one command that ends it.
//
// A submodule's place is flagged by steward itself while it is a link to the shared checkout (markLinkedSubmodule), so
// one that is a link is passed over, by the test that sets the mark, and so is one with nothing in it, as steward
// leaves it for git right before a removal. A copy of its own there is not: the flag would hide that it is at another
// commit than its pin. Which paths are submodules is asked only once something is flagged, so a checkout with nothing
// flagged costs one git command.
func checkNothingPassedBy(directory string) error {
	// Each file with a letter before it: S for skip-worktree, and any in lowercase for assume-unchanged.
	listed, listError := gitOutput(directory, "ls-files", "-v", "-z")
	if listError != nil {
		return fmt.Errorf("which files git was told to pass by can't be read: %w", listError)
	}
	flagged := []string{}
	for entry := range strings.SplitSeq(strings.TrimSuffix(listed, "\x00"), "\x00") {
		letter, _, lettered := strings.Cut(entry, " ")
		if entry != "" && !lettered {
			return fmt.Errorf("which files git was told to pass by can't be read: git lists one as %q", entry)
		}
		if letter == "S" || letter != strings.ToUpper(letter) {
			flagged = append(flagged, entry)
		}
	}
	if len(flagged) == 0 {
		return nil
	}
	links, linksError := project.GitlinksOf(directory)
	if linksError != nil {
		return linksError
	}
	flagged = slices.DeleteFunc(flagged, func(entry string) bool {
		_, file, _ := strings.Cut(entry, " ")
		return slices.ContainsFunc(links, func(link project.Gitlink) bool { return link.Path == file }) &&
			!holdsFiles(filepath.Join(directory, filepath.FromSlash(file)))
	})
	if len(flagged) == 0 {
		return nil
	}
	return passedByRefusal(directory, flagged)
}

// passedByRefusal says that git was told to pass changes by in flagged, files of the checkout at directory as `git
// ls-files -v` lists them, and the command that has git see them again.
func passedByRefusal(directory string, flagged []string) error {
	letter, file, _ := strings.Cut(flagged[0], " ")
	flag := "assume-unchanged"
	if strings.EqualFold(letter, "S") {
		flag = "skip-worktree"
	}
	files := file
	if len(flagged) > 1 {
		files = fmt.Sprintf("%d files, first %s", len(flagged), file)
	}
	git := "git -C " + shellQuoted(directory)
	clearing := fmt.Sprintf("%s update-index --no-%s %s has git see it again", git, flag, shellQuoted(file))
	// Ignored: git answers an error where it isn't set, and it only chooses which command is named.
	if sparse, _ := gitOutput(directory, "config", "--type=bool", "--get", "core.sparseCheckout"); sparse == "true" {
		clearing = fmt.Sprintf("it is a sparse checkout, and %s sparse-checkout disable has git see them all again",
			git)
	}
	return fmt.Errorf("git was told to pass by changes to %s (%s), so an edit there shows in no status; %s", files,
		flag, clearing)
}

// holdsFiles reports whether directory is a folder, not a link to one, that isn't empty. One that can't be read
// counts as holding files.
func holdsFiles(directory string) bool {
	information, statError := os.Lstat(directory)
	if statError != nil {
		return !errors.Is(statError, fs.ErrNotExist)
	}
	if information.Mode()&fs.ModeSymlink != 0 {
		return false
	}
	entries, readError := os.ReadDir(directory)
	return readError != nil || len(entries) > 0
}

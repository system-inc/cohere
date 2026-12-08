package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	treestamp "github.com/system-inc/steward-go/source/tree"
)

// A tree copied fresh in each integrate job reads to Go's test cache as all new (#e94a6r4, J-wk7r0nz): a test's result
// replays only when every file it opened or statted inside the module has the size, mode and modification time it had
// when the result was saved. So the job stamps each tree it copies by content through steward-go's tree package
// (treestamp.Stamp): every tracked file by its blob, every directory and the root by the names and kinds in it, and
// its .git at treestamp.GitEntryTime. The scheme is treestamp.StampScheme, the one each job's rerun record keeps and
// gotest.ExplainReruns compares the last job's against, so the stamp the job writes and the one it reads are one.
//
// A kept tree moved to the next merge has its files stamped as its checkout's settle proves them (stampSettledFiles),
// and then its directories, its .git and its root alone (stampDirectoryTimes), which the library stamps only beside
// every file.

// stampDirectoryTimes stamps tree's directories at stamps, treestamp.DirectoryTimes of its listing, the directories
// deepest first, then its own .git, then its root, as treestamp.StampListing stamps them once a tree's files are
// stamped, for a kept tree whose files its settle stamped (stampMovedTrees). A path already at its stamp is left as it
// is, so a kept tree moved to the next merge restamps only what the move changed: stamped again, a directory keeps its
// time but its change time moves. A path that isn't on disk is passed over: a directory git tracks only through files
// that aren't checked out has nothing on disk to stamp, and a tree copied without a .git of its own has none.
func stampDirectoryTimes(tree string, stamps map[string]time.Time) error {
	directories := []string{}
	for path := range stamps {
		if path != "." {
			directories = append(directories, path)
		}
	}
	// Deepest first, so a directory is stamped after every directory inside it, and by path beside, so two runs over
	// one tree stamp in one order.
	slices.SortFunc(directories, func(first string, second string) int {
		if depth := strings.Count(second, "/") - strings.Count(first, "/"); depth != 0 {
			return depth
		}
		return strings.Compare(first, second)
	})
	// The tree's own .git, a worktree's file naming its git directory, is written whenever the tree is copied, and git
	// never tracks it, so it is stamped at treestamp.GitEntryTime, before the root: a test that lists the root reads
	// its stat, and one that finds the repository opens it (#ntrewm3). Shackler copies each job's tree afresh, and a
	// .git written anew reran every package whose tests read the root, 48 of 441 on an identical tree (J-pn426fv).
	const gitEntry = ".git"
	for _, path := range slices.Concat(directories, []string{gitEntry, "."}) {
		when := stamps[path]
		if path == gitEntry {
			when = treestamp.GitEntryTime()
		}
		place := filepath.Join(tree, filepath.FromSlash(path))
		if information, statError := os.Lstat(place); statError == nil && information.ModTime().Equal(when) {
			continue
		}
		if changeError := os.Chtimes(place, when, when); changeError != nil && !errors.Is(changeError, os.ErrNotExist) {
			return fmt.Errorf("stamping %s: %w", path, changeError)
		}
	}
	return nil
}

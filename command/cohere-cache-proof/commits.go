package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// readFiles are git's patterns for the files cohere reads in a project: what it type-checks, lints and formats, the
// settings of each, and what says which files count. A commit that changes none of them replays by design, so laying
// it would spend a step and prove nothing.
var readFiles = []string{
	"*.ts", "*.tsx", "*.mts", "*.cts", "*.js", "*.jsx", "*.mjs", "*.cjs", "*.a", "*.go", "*.swift",
	"*.json", "*.jsonc", "*.css", "*.graphql", "*.gql", "*.md", "*.yaml", "*.yml",
	"go.mod", "**/go.mod", "go.sum", "**/go.sum", "go.work", "staticcheck.conf", "**/staticcheck.conf",
	".gitignore", "**/.gitignore", ".gitattributes", "**/.gitattributes", ".gitmodules",
}

// commitsRead is commitsReadAs with each commit named by its hash alone.
func commitsRead(repository string, revisions string, until string, count int) ([]string, error) {
	listed, listError := commitsReadAs("%H", repository, revisions, until, count)
	return strings.Fields(listed), listError
}

// commitsReadAs lists the commits of revisions that change a file cohere reads or move a submodule, oldest first,
// merges left out, a line each in git's format: the last count of them, or every one when count is zero.
func commitsReadAs(format string, repository string, revisions string, until string, count int) (string, error) {
	submodules, listError := submodulePaths(repository, until)
	if listError != nil {
		return "", listError
	}
	// Without --full-history git drops a side branch whose changes to these files a merge took from elsewhere.
	arguments := []string{"log", "--format=" + format, "--reverse", "--topo-order", "--no-merges", "--full-history"}
	if count > 0 {
		arguments = append(arguments, fmt.Sprintf("--max-count=%d", count))
	}
	arguments = append(append(append(arguments, revisions, "--"), readFiles...), submodules...)
	return gitOutput(repository, arguments...)
}

// submodulePaths are the paths of the submodules commit pins.
func submodulePaths(repository string, commit string) ([]string, error) {
	listing, listError := gitOutput(repository, "ls-tree", "-r", "--full-tree", commit)
	if listError != nil {
		return nil, listError
	}
	found := []string{}
	for line := range strings.Lines(listing) {
		entry, path, _ := strings.Cut(strings.TrimRight(line, "\n"), "\t")
		if strings.HasPrefix(entry, "160000 ") {
			found = append(found, path)
		}
	}
	return found, nil
}

// commitsToWalk is the commit whose tree fills the caches and then each one compared, oldest first: the last --commits
// up to --until, or, with --after, the first --commits after it, the rest said to be left.
func commitsToWalk(repository string, given options, output io.Writer) ([]string, error) {
	if given.after == "" {
		commits, listError := commitsRead(repository, given.until, given.until, given.commits)
		if listError != nil {
			return nil, listError
		}
		if len(commits) > 0 {
			parent, parentError := gitOutput(repository, "rev-list", "--max-count=1", "--skip=1", "--first-parent",
				commits[0])
			if parentError != nil {
				return nil, parentError
			}
			// The first commit of all has none, so its own tree fills the caches.
			commits = append(strings.Fields(parent), commits...)
		}
		if len(commits) < 2 {
			return nil, fmt.Errorf("%s holds %d commits at %s that change a file cohere reads, and a walk needs two",
				repository, len(commits), given.until)
		}
		return commits, nil
	}
	commits, listError := commitsRead(repository, given.after+".."+given.until, given.until, 0)
	if listError != nil {
		return nil, listError
	}
	if len(commits) == 0 {
		return nil, fmt.Errorf("no commit of %s after %s changes a file cohere reads", repository,
			shortCommit(given.after))
	}
	walked := commits[:min(len(commits), given.commits)]
	if _, writeError := fmt.Fprintf(output, "Walking %d commits, to %s, with %d left after it\n", len(walked),
		walked[len(walked)-1], len(commits)-len(walked)); writeError != nil {
		return nil, writeError
	}
	return append([]string{given.after}, walked...), nil
}

// listCommits prints the commits after --after that a walk would lay, oldest first, each with its time in seconds, so
// a caller with several repositories can share one number of commits out among them.
func listCommits(given options, output io.Writer) error {
	if given.after == "" {
		return errors.New("--list needs --after, the commit it lists from")
	}
	listed, listError := commitsReadAs("%H %ct", given.repository, given.after+".."+given.until, given.until, 0)
	if listError != nil || listed == "" {
		return listError
	}
	_, writeError := fmt.Fprintln(output, listed)
	return writeError
}

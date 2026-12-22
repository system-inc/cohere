package main

import (
	"errors"
	"fmt"
	"io"
	"strings"
)

// commitsOf lists the commits of revisions, oldest first, merges left out, a line each in git's format: the last count
// of them, or every one when count is zero. None is passed over for what it changes: cohere reads files of nearly every
// kind, and one an embed names can be of any, so a list of the kinds that count would leave some out unsaid.
func commitsOf(format string, repository string, revisions string, count int) (string, error) {
	arguments := []string{"log", "--format=" + format, "--reverse", "--topo-order", "--no-merges"}
	if count > 0 {
		arguments = append(arguments, fmt.Sprintf("--max-count=%d", count))
	}
	return gitOutput(repository, append(arguments, revisions)...)
}

// commitsToWalk is the commit whose tree fills the caches and then each one compared, oldest first: the last --commits
// up to --until, or, with --after, the first --commits after it, the rest said to be left.
func commitsToWalk(repository string, given options, output io.Writer) ([]string, error) {
	if given.after == "" {
		listed, listError := commitsOf("%H", repository, given.until, given.commits)
		if listError != nil {
			return nil, listError
		}
		commits := strings.Fields(listed)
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
			return nil, fmt.Errorf("%s holds %d commits at %s, and a walk needs two", repository, len(commits),
				given.until)
		}
		return commits, nil
	}
	listed, listError := commitsOf("%H", repository, given.after+".."+given.until, 0)
	if listError != nil {
		return nil, listError
	}
	commits := strings.Fields(listed)
	if len(commits) == 0 {
		return nil, fmt.Errorf("no commit of %s is after %s", repository, shortCommit(given.after))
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
	listed, listError := commitsOf("%H %ct", given.repository, given.after+".."+given.until, 0)
	if listError != nil || listed == "" {
		return listError
	}
	_, writeError := fmt.Fprintln(output, listed)
	return writeError
}

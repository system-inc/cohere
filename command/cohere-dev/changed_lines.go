package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// changedLines are the lines a landing's merge changes against its first parent, the main it lands on: by each file
// the merge leaves, slash-separated from the repository's root, the lines of it on the new side of each hunk of
// `git diff --unified=0`. A file the merge deletes leaves no line, and so holds none.
type changedLines map[string]map[int]bool

// diffHunkNewSide reads a hunk's header, `@@ -<start>[,<count>] +<start>[,<count>] @@`, for its new side's start and
// count, a count left out being 1.
var diffHunkNewSide = regexp.MustCompile(`^@@ -[0-9]+(?:,[0-9]+)? \+([0-9]+)(?:,([0-9]+))? @@`)

// readChangedLines reads the lines commit, a landing's merge, changes against its first parent in repository. Each
// option that config could turn is named, so a house's diff settings never change what is read: no external diff or
// text conversion, no color, the a/ and b/ prefixes, and renames found, so a file the merge moves keeps main's lines
// as main's.
func readChangedLines(repository string, commit string) (changedLines, error) {
	difference, diffError := gitOutput(repository, "-c", "core.quotePath=false", "diff", "--no-ext-diff",
		"--no-textconv", "--no-color", "--src-prefix=a/", "--dst-prefix=b/", "--find-renames", "--unified=0",
		commit+"^1", commit)
	if diffError != nil {
		return nil, fmt.Errorf("reading the lines %s changes: %w", shortCommit(commit), diffError)
	}
	changed, file := changedLines{}, ""
	for _, line := range strings.Split(difference, "\n") {
		if named, isNewSide := strings.CutPrefix(line, "+++ "); isNewSide {
			// git quotes a name holding a quote, a backslash or a control character, as Go quotes one.
			if unquoted, unquoteError := strconv.Unquote(named); unquoteError == nil {
				named = unquoted
			}
			file, _ = strings.CutPrefix(named, "b/")
			if named == "/dev/null" {
				file = ""
			}
			continue
		}
		hunk := diffHunkNewSide.FindStringSubmatch(line)
		if hunk == nil || file == "" {
			continue
		}
		// Ignored: the pattern holds only digits, and a count past an int names no hunk git prints.
		start, _ := strconv.Atoi(hunk[1])
		count := 1
		if hunk[2] != "" {
			// Ignored: as the start is.
			count, _ = strconv.Atoi(hunk[2])
		}
		for number := start; number < start+count; number++ {
			if changed[file] == nil {
				changed[file] = map[int]bool{}
			}
			changed[file][number] = true
		}
	}
	return changed, nil
}

// whose is the change a red's line at line of file is, by changed: `this change` when the merge changed it,
// `unchanged` when it didn't, and empty when there is no merge to judge it by or no place to judge. A line the merge
// didn't change is said as that, never as main's: a change can cause a finding on a line it left alone, a changed
// signature flagging an untouched caller.
func (changed changedLines) whose(file string, line int) string {
	switch {
	case changed == nil || file == "" || line < 1:
		return ""
	case changed[file][line]:
		return "this change"
	}
	return "unchanged"
}

// lineEnd is what one of firstFailure's lines at line of file ends with, ` (this change)` or ` (a line this pull
// request didn't change)`, empty when whose is.
func (changed changedLines) lineEnd(file string, line int) string {
	switch changed.whose(file, line) {
	case "this change":
		return " (this change)"
	case "unchanged":
		return " (a line this pull request didn't change)"
	}
	return ""
}

// messageEnd is what firstFailure's message ends with for the first failure's place, line of file, empty when whose
// is.
func (changed changedLines) messageEnd(file string, line int) string {
	switch changed.whose(file, line) {
	case "this change":
		return ", on a line this pull request changed"
	case "unchanged":
		return ", on a line this pull request didn't change"
	}
	return ""
}

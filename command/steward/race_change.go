package main

import (
	"fmt"
	"slices"
	"strings"
)

// A -race entry that names ruleOnly narrows to those tests when the change under judgment touches only rules and sets
// (#ed15d0h). The whole package's -race run of internal/driver found two real races in three weeks, in tests nobody
// would call concurrency tests, so a change that could reach that code runs it whole: the driver's own files, and the
// packages it runs concurrently. What a change to rules alone can bring is a rule with state shared between files,
// which the driver's concurrency tests and one test running every registered rule over a mixed tree on many workers
// are there to catch, and the rest of the package is code the change didn't touch.

// ruleOnlyPrefixes are the directories, slash-separated from the repository root, whose files a change may alone touch
// for a ruleOnly entry to narrow: the TypeScript rules, and the sets' data and generated definitions. A file outside
// every prefix is one the decision can't call a rule's or a set's, and the run stays whole, which covers the driver,
// the program, the settings reader, rule_runner, the registry's own files and a file nobody listed.
var ruleOnlyPrefixes = []string{
	"internal/typescript_language/rules/",
	"internal/settings/sets/",
	"internal/settings/library_sets/",
}

// raceChange is what the integrate job knows of the change it judges: the files it changes against its first parent,
// slash-separated from the repository root, or why it doesn't know them. A change whose files are unread is never a
// reason to narrow.
type raceChange struct {
	files []string
	// unread is why the files are not known, empty when they are.
	unread string
}

// raceNarrowing is a decision about one entry's -race run: whether it narrows, and the words the race step says it in.
type raceNarrowing struct {
	narrowed bool
	said     string
}

// ruleOnlyRun is the go test -run pattern selecting exactly the tests of a ruleOnly list.
func ruleOnlyRun(tests []string) string {
	sorted := slices.Sorted(slices.Values(tests))
	return "^(" + strings.Join(sorted, "|") + ")$"
}

// decide is whether entry's -race run narrows to its ruleOnly tests for change: only when the files are known, there is
// at least one, and every one is under a ruleOnlyPrefixes directory. Anything else runs the entry whole, and says which
// file or what unreadness made it so. An entry with no ruleOnly list never narrows and says nothing.
func (change raceChange) decide(entry raceEntry) raceNarrowing {
	if len(entry.ruleOnly) == 0 {
		return raceNarrowing{}
	}
	if change.unread != "" {
		return raceNarrowing{said: fmt.Sprintf("whole, since the change's files are unread: %s", change.unread)}
	}
	if len(change.files) == 0 {
		return raceNarrowing{said: "whole, since no changed file was found to say it is only rules and sets"}
	}
	for _, file := range change.files {
		if !slices.ContainsFunc(ruleOnlyPrefixes, func(prefix string) bool { return strings.HasPrefix(file, prefix) }) {
			return raceNarrowing{said: fmt.Sprintf("whole, since %s changed", file)}
		}
	}
	return raceNarrowing{
		narrowed: true,
		said:     fmt.Sprintf("narrowed to %d tests, since only rules and sets changed", len(entry.ruleOnly)),
	}
}

// raceNarrowingsSaid is one line for each entry of the list that has a ruleOnly list, `-race <directory>: <decision>`,
// in the list's order, for the race step to say which way it went and why.
func raceNarrowingsSaid(change raceChange) []string {
	said := []string{}
	for _, entry := range raceGated {
		if decision := change.decide(entry); decision.said != "" {
			said = append(said, fmt.Sprintf("-race %s: %s", entry.directory, decision.said))
		}
	}
	return said
}

// readRaceChange reads the files merge changes against base, its first parent, in repository, each as git names it,
// slash-separated from the root, with renames taken apart so a file moved out of a rules directory is named at both
// ends. A base the job doesn't have (a fill judges the commit it runs at) or a diff git can't read is a change whose
// files are unread, and says why. The first parent is the whole change only because main's merge queue merges one pull
// request at a time (ruleset 28179520: ALLGREEN, max_entries_to_merge 1); if it ever groups several, the change must
// become the group's diff against main, or a group's earlier pull requests would go unread.
func readRaceChange(repository string, base string, merge string) raceChange {
	if base == "" {
		return raceChange{unread: "this job judges a commit itself, with no merge to read a change from"}
	}
	listing, diffError := gitOutput(repository, "-c", "core.quotePath=false", "diff", "--name-only", "--no-renames",
		base, merge)
	if diffError != nil {
		return raceChange{unread: diffError.Error()}
	}
	files := []string{}
	for _, file := range strings.Split(listing, "\n") {
		if file != "" {
			files = append(files, file)
		}
	}
	return raceChange{files: files}
}

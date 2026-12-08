package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/system-inc/steward-go/source/gotest"
)

// A test that reads the repository's root, a stat of it or an open (rootReads), reruns whenever any top-level entry is
// added or removed. Nearly every such read is an accident, a walk that resolves its way up to the root or a child
// started there, so a test package that ran and whose log reads the root refuses the landing unless it is a whole tree
// reader (wholeTreeReaders), one that reads the tree on purpose and is keyed for it (#z15hs2d).

// rootReadCure is what a refusal of a root read says to do about it.
const rootReadCure = "a test reads the repository root by accident, so any new top-level file reruns it: find the " +
	"call that made this line (an EvalSymlinks or Abs walk, exec with Dir at the root, a loader or importer working " +
	"from an in-repository folder) and read from a copy or by name"

// rootReadsUndeclared is a refusal for each package of logs, the test logs of the packages that ran by import path,
// whose log reads root, the laid tree's root (rootReads), and which is no whole tree reader of readers, each naming
// the package, its reads of the root and the cure, sorted by import path; and why each package that couldn't be judged
// wasn't. directoryOf is the directory of an import path of our own modules, slash separated from root, which a log's
// relative paths are read from; a package of no module of ours has none, and is said rather than judged. Every whole
// tree reader is held elsewhere, to its key and to the list (proveWholeTree, wholeTreeWalkersUnlisted), so a declared
// one, keyed, gated or kept in Tests, is never judged here.
func rootReadsUndeclared(
	root string,
	logs map[string][]string,
	readers []wholeTreeReader,
	directoryOf func(importPath string) (string, bool),
) ([]string, []string) {
	targets := rootTargets(root)
	refusals, unjudged := []string{}, []string{}
	for _, importPath := range slices.Sorted(maps.Keys(logs)) {
		directory, ours := directoryOf(importPath)
		if !ours {
			unjudged = append(unjudged, importPath+" is in no module of ours, so its log's paths have no directory "+
				"to be read from")
			continue
		}
		if slices.ContainsFunc(readers, func(reader wholeTreeReader) bool { return reader.directory == directory }) {
			continue
		}
		said := rootReads(root, directory, logs[importPath], targets)
		if len(said) == 0 {
			continue
		}
		refusals = append(refusals, fmt.Sprintf("%s reads `%s`: %s", importPath, strings.Join(said, "`, `"),
			rootReadCure))
	}
	return refusals, unjudged
}

// rootReadsError is the refusal of a landing whose tests read the repository's root by accident, nil when none did
// (rootReadsUndeclared), judged once the tests' verdict is green from output, the tests' script's, and reads,
// gotest.TestReads of the tests' work folder, nil when that couldn't be read. Every package that ran in a part of the
// tests, the plain run, a shard, the whole tree readers' own run or a -race part (testParts), is judged by its log from
// that part's work directory, a package that ran in several parts by all of them. A package that replayed ran no test
// and left no log, and is not judged: its result is one an earlier run of the same inputs gave, and a package a change
// reaches always runs, so a root read it adds is judged on the landing that adds it. A log that is missing or unread
// for a package that ran is said in the account and refuses nothing, since why a log is missing is another check's to
// judge (proveWholeTree's, wholeTreeUnprovenError's). Under the runner's go-test verb, which keeps no test log, nothing
// is judged, as goTestVerbLogsUnread says.
func (job *integrateJobRun) rootReadsError(output []byte, reads map[string]map[string][]string) error {
	if job.goTestRunner != "" {
		return nil
	}
	if reads == nil {
		job.say("root reads not judged: the tests' work folder at %s wasn't read", job.testWork())
		return nil
	}
	parts, partsError := testParts(output)
	if partsError != nil {
		job.say("root reads the tests' output is unread past a line, so no part after it is judged: %v", partsError)
	}
	logs := map[string][]string{}
	for _, part := range parts {
		named := cmp.Or(part.name, "the plain run")
		ran, ranError := gotest.RanPackages(part.Stream)
		if ranError != nil {
			job.say("root reads %s not judged, its output unread: %v", named, ranError)
			continue
		}
		if len(ran) == 0 {
			continue
		}
		if missing := testLogsMissing(reads, part.Work, job.testWork()); missing != "" {
			job.say("root reads %s's %d package(s) that ran not judged, their test logs not found: %s", named,
				len(ran), missing)
			continue
		}
		for _, ranPackage := range ran {
			log, logged := reads[part.Work][ranPackage]
			if !logged {
				job.say("root reads %s in %s not judged: its work directory %s holds no test log of it", ranPackage,
					named, part.Work)
				continue
			}
			logs[ranPackage] = append(logs[ranPackage], log...)
		}
	}
	listing, listError := readTreeListing(job.tree, "HEAD")
	if listError != nil {
		job.say("root reads not judged: the copied tree couldn't be listed: %v", listError)
		return nil
	}
	modules, modulesError := listing.modules(job.tree)
	if modulesError != nil {
		job.say("root reads not judged: the copied tree's modules couldn't be read: %v", modulesError)
		return nil
	}
	refusals, unjudged := rootReadsUndeclared(job.tree, logs, wholeTreeReaders, func(importPath string) (string, bool) {
		return ourDirectory(modules, importPath)
	})
	for _, reason := range unjudged {
		job.say("root reads not judged: %s", reason)
	}
	if len(refusals) > 0 {
		return fmt.Errorf("a test package that ran reads the repository's root, so nothing integrates:\n  %s",
			strings.Join(refusals, "\n  "))
	}
	return nil
}

// testLogsMissing is why a part's go test has no logs in reads, gotest.TestReads of the tests' work folder, to read,
// empty when its work directory is there: the folder wasn't read, the go test named no work directory, or the one it
// named was never moved into folder.
func testLogsMissing(reads map[string]map[string][]string, work string, folder string) string {
	switch {
	case reads == nil:
		return "the tests' work folder at " + folder + " wasn't read"
	case work == "":
		return "its go test named no work directory"
	case reads[work] == nil:
		return "its work directory " + work + " isn't in " + folder
	}
	return ""
}

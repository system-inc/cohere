package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/system-inc/steward-go/source/gotest"
	"golang.org/x/mod/modfile"
)

// A why-line that names a read a test made says which path moved, but not which test read it, and a read seen on one
// box can be one no other machine makes (#ed15d0h: J-j2q9n0c's internal/driver and command/cohere-dispatch read a
// rule's source on Shackler, and neither does on a Mac). Go's test log carries no test names, only what the test
// process opened, statted, read from its environment and changed directory to, in order, so the lines around a read say
// what the test was doing when it made it: the module it walked, the file it loaded, the program it was about to run.
// Each named read is said with the lines of the log around it.

// readContextLines is how many of a test log's lines a named read is said with, before it and after it.
const readContextLines = 8

// readContextMost is the most named reads a rerun's test log is said around, so one package that read a hundred moved
// files fills no job log.
const readContextMost = 3

// readContext is the lines of log, one test package's test log, around the first read of each path in changed, the
// tree-relative paths a why-line names (gotest.Rerun.Changed), at most readContextMost of them, each read with
// readContextLines lines before and after it. A read is found as the why-line found it (gotest.TreeReads): each
// relative path read from directory, the tested package's, and each chdir after it, every log starting from directory
// again at its header line, and named from tree, the root, as handed or with its links followed. Each block opens on a
// line naming the path and where it sits in the log, and marks the read's own line.
func readContext(log []string, changed []string, directory string, tree string) []string {
	roots := []string{filepath.Clean(tree)}
	if resolved, resolveError := filepath.EvalSymlinks(tree); resolveError == nil && resolved != roots[0] {
		roots = append(roots, resolved)
	}
	firstRead := map[string]int{}
	working := directory
	for index, line := range log {
		if line == gotest.LogHeaderLine {
			working = directory
			continue
		}
		kind, readPath, found := strings.Cut(line, " ")
		if !found || (kind != "open" && kind != "stat" && kind != "chdir") {
			continue
		}
		if !filepath.IsAbs(readPath) {
			readPath = filepath.Join(working, readPath)
		}
		readPath = filepath.Clean(readPath)
		if kind == "chdir" {
			working = readPath
			continue
		}
		for _, root := range roots {
			relative, relativeError := filepath.Rel(root, readPath)
			outside := relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator))
			if relativeError != nil || outside {
				continue
			}
			if _, seen := firstRead[filepath.ToSlash(relative)]; !seen {
				firstRead[filepath.ToSlash(relative)] = index
			}
			break
		}
	}
	said := []string{}
	named := 0
	for _, path := range changed {
		at, read := firstRead[path]
		if !read {
			continue
		}
		if named == readContextMost {
			said = append(said, fmt.Sprintf("and %d more reads, not shown", len(changed)-named))
			break
		}
		named++
		said = append(said, fmt.Sprintf("its test log reads %s at line %d of %d:", path, at+1, len(log)))
		for index := max(0, at-readContextLines); index <= min(len(log)-1, at+readContextLines); index++ {
			mark := " "
			if index == at {
				mark = ">"
			}
			said = append(said, fmt.Sprintf("  %s %s", mark, log[index]))
		}
	}
	return said
}

// packageDirectory is where the package importPath lies in tree: under the tree's own module, named by its go.mod's
// module line, the rest of its path, and anywhere else, as a package of a nested module, tree itself, from which only
// its absolute reads and those after a chdir are found.
func packageDirectory(tree string, importPath string) string {
	contents, readError := os.ReadFile(filepath.Join(tree, "go.mod"))
	if readError != nil {
		return tree
	}
	module := modfile.ModulePath(contents)
	if module == "" {
		return tree
	}
	if importPath == module {
		return tree
	}
	if rest, under := strings.CutPrefix(importPath, module+"/"); under {
		return filepath.Join(tree, filepath.FromSlash(rest))
	}
	return tree
}

// sayReadContext says readContext's lines for the rerun named by named, its package and its part, whose test log is log
// and whose why-line named changed, each line after the rerun's own.
func (job *integrateJobRun) sayReadContext(named string, log []string, changed []string) {
	for _, line := range readContext(log, changed, packageDirectory(job.tree, strings.Fields(named)[0]), job.tree) {
		job.say("why tests %s: %s", named, line)
	}
}

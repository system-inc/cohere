package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/package_closure"
	"github.com/system-inc/cohere/internal/testing/tagged_tests"
	"github.com/system-inc/steward-go/source/gotest"
)

// submitBoxTests is every test's run, started beside the other checks: one go test of every package, and one of each
// tagged_tests row, whose tests compile only under its tag. They write nothing until they are asked for their end,
// since the checks beside them write the streams meanwhile.
type submitBoxTests struct {
	tree      string
	runs      []*submitBoxTestRun
	rows      []tagged_tests.Row
	started   time.Time
	openGates bool
	// environment is go test's, and common what every run of it is given.
	environment []string
	common      []string
	// sharded are the packages that run in shards, each a run of its own after the one of every other package.
	sharded []gotest.ShardRow
	// inTurn is whether each run waits for the one before it, where the disk is too small for all of them at once.
	inTurn bool
}

// startSubmitBoxTests starts go test of every package of covered in tree and of each of rows, each gated tree test's
// gate open with openGates.
func startSubmitBoxTests(
	tree string,
	covered project.Workspace,
	environment []string,
	openGates bool,
	rows []tagged_tests.Row,
) *submitBoxTests {
	testing := &submitBoxTests{tree: tree, openGates: openGates, rows: rows, started: time.Now(),
		environment: slices.Clone(environment), common: []string{"-work", "-timeout", submitBoxTestsMost}}
	if openGates {
		for _, reader := range whole_tree_readers.Readers {
			if reader.Gate != "" {
				testing.environment = append(testing.environment, reader.Gate+"=1")
			}
		}
	}
	testing.start(covered.Patterns())
	return testing
}

// start starts go test of the packages patterns name, of each sharded package, and of each row's tests.
func (testing *submitBoxTests) start(patterns []string) {
	start := func(run *submitBoxTestRun, name string, arguments ...string) {
		testing.runs = append(testing.runs, run)
		if run.startError != nil {
			return
		}
		run.command = exec.Command(name, arguments...)
		run.command.Dir, run.command.Env = testing.tree, testing.environment
		run.command.Stdout, run.command.Stderr = &run.output, &run.output
		run.startError = run.command.Start()
		if testing.inTurn && run.startError == nil {
			run.isEnded, run.endError = true, run.command.Wait()
		}
	}
	goTest := func(run *submitBoxTestRun, arguments ...string) {
		start(run, "go", slices.Concat([]string{"test", "-json"}, testing.common, arguments)...)
	}
	// go test of no pattern tests the folder it runs in, so where every package runs in shards there is no such run.
	if len(patterns) > 0 || len(testing.sharded) == 0 {
		goTest(&submitBoxTestRun{}, patterns...)
	}
	for _, row := range testing.sharded {
		start(&submitBoxTestRun{isSharded: true}, "bash", "-c", submitMacShards(row, macBoxCores()))
	}
	for _, row := range testing.rows {
		run := &submitBoxTestRun{tagged: &row}
		selection, selectionError := tagged_tests.Run(testing.tree, row, false)
		names, namesError := tagged_tests.Names(filepath.Join(testing.tree, filepath.FromSlash(row.Directory)),
			row.Tag, false)
		run.selected, run.startError = names, errors.Join(selectionError, namesError)
		goTest(run, "-tags", row.Tag, "-run", selection, "./"+row.Directory)
	}
}

// end waits for the tests and returns their exit code and note, each test file no run compiled named in it. It writes
// to said what failed, whole, and each test that skipped itself, by name.
//
// Mutates: said what the runs have to say is written to it
func (testing *submitBoxTests) end(said *strings.Builder) (int, string) {
	packages, failed, skips, tagged := 0, 0, 0, []string{}
	for _, run := range testing.runs {
		verdict, passed := run.end(said)
		if !passed {
			failed++
		}
		skips += len(testsNamed(verdict.skipped))
		if run.tagged == nil {
			packages = verdict.packagesPassed
			continue
		}
		tagged = append(tagged, fmt.Sprintf("%d of %s behind %s", len(run.selected), run.tagged.Directory,
			run.tagged.Tag))
	}
	if failed > 0 {
		return 1, fmt.Sprintf("%d packages passed, and %d of %d runs of go test failed", packages, failed,
			len(testing.runs))
	}
	note := fmt.Sprintf("%d packages on %s/%s in %s beside the checks above", packages, runtime.GOOS, runtime.GOARCH,
		submitSeconds(time.Since(testing.started)))
	if len(tagged) > 0 {
		note += ", and the tests a build tag holds, " + strings.Join(tagged, ", ")
	}
	note += fmt.Sprintf(", %d tests skipped themselves there, named in the job's log", skips)
	if !testing.openGates {
		note += ", the tree tests behind a gate among them, since the change adds no package and moves no rule"
	}
	refusals := []string{}
	unbuilt, readError := testing.unbuilt()
	if readError == nil {
		var work string
		if work, readError = testing.keptWork(); readError == nil {
			refusals, readError = testing.rootReads(work)
		}
	}
	if len(unbuilt) > 0 {
		note += ", and no run there compiles " + strings.Join(unbuilt, ", ")
	}
	if readError != nil {
		refusals = append(refusals, "what the tests read couldn't be read: "+readError.Error())
	}
	if len(refusals) == 0 {
		return 0, note
	}
	fmt.Fprintf(said, "every test passed, and the integrate job would refuse them:\n%s\n",
		strings.Join(refusals, "\n"))
	return 1, note
}

// unbuilt is each test file of the tree that no run here compiles (tagged_tests.Unbuilt). Files go test never reads,
// under a testdata folder, aren't tests.
func (testing *submitBoxTests) unbuilt() ([]string, error) {
	listing, listError := readTreeListing(testing.tree, "HEAD")
	if listError != nil {
		return nil, listError
	}
	files := slices.DeleteFunc(slices.Sorted(maps.Keys(listing.modes)), func(file string) bool {
		return slices.Contains(strings.Split(file, "/"), "testdata")
	})
	return tagged_tests.Unbuilt(testing.tree, files, testing.rows, runtime.GOOS, runtime.GOARCH)
}

// keptWork is a folder holding a link to each work directory go said it kept, as gotest.TestReads reads them. They are
// found by the names go printed and never by a `GOTMPDIR` of the run's own, which every test would take for its own
// temporary directory too.
func (testing *submitBoxTests) keptWork() (string, error) {
	folder, folderError := os.MkdirTemp("", "steward-submit-tests-")
	if folderError != nil {
		return "", folderError
	}
	for _, each := range testing.runs {
		runs, splitError := gotest.SplitRuns(each.output.Bytes())
		if splitError != nil {
			return "", splitError
		}
		for _, run := range runs {
			if run.Work == "" {
				continue
			}
			linkError := os.Symlink(filepath.Join(os.TempDir(), run.Work), filepath.Join(folder, run.Work))
			if linkError != nil {
				return "", linkError
			}
		}
	}
	return folder, nil
}

// rootReads is each reason the integrate job would refuse what the tests read, by the logs go kept in work
// (wholeTreeWalkersUnlisted): a package that reads the repository's root and isn't listed as a reader of the whole tree
// passes every test, and costs a queue cycle (#1496). With the gates open a gated reader reads it on purpose, so none
// is asked about.
func (testing *submitBoxTests) rootReads(work string) ([]string, error) {
	logs, logsError := gotest.TestReads(work)
	if logsError != nil {
		return nil, logsError
	}
	listing, listError := readTreeListing(testing.tree, "HEAD")
	if listError != nil {
		return nil, listError
	}
	modules, modulesError := listing.modules(testing.tree)
	if modulesError != nil {
		return nil, modulesError
	}
	reads := map[string][]string{}
	for _, packages := range logs {
		for importPath, log := range packages {
			directory, _ := package_closure.OurDirectory(modules, importPath)
			if testing.openGates && slices.ContainsFunc(whole_tree_readers.Readers,
				func(reader whole_tree_readers.Reader) bool {
					return reader.Gate != "" && reader.Directory == directory
				}) {
				continue
			}
			reads[importPath] = append(reads[importPath], log...)
		}
	}
	if len(reads) == 0 {
		return nil, errors.New("the tests ran and left no log")
	}
	return wholeTreeWalkersUnlisted(testing.tree, reads, nil, whole_tree_readers.Readers,
		func(importPath string) (string, bool) { return package_closure.OurDirectory(modules, importPath) }), nil
}

// submitBoxTestsPassed is whether a run that ended with runError and said verdict passed: its exit and its events
// alike, read whole, and one package at the least, since a run of none exits 0 too.
func submitBoxTestsPassed(verdict boxVerdict, runError error) bool {
	return runError == nil && !verdict.failed() && verdict.unread == nil && verdict.packagesPassed > 0
}

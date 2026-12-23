package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/steward-go/source/gotest"
)

// submitBoxTests is the run of every test, started beside the other checks. It writes nothing until it is asked for its
// end, since the checks beside it write the streams meanwhile.
type submitBoxTests struct {
	tree       string
	run        *exec.Cmd
	output     bytes.Buffer
	startError error
	started    time.Time
	openGates  bool
}

// startSubmitBoxTests starts go test of every package of covered in tree, but for submitBoxLeftTests, each gated tree
// test's gate open with openGates.
func startSubmitBoxTests(tree string, covered project.Workspace, environment []string, openGates bool) *submitBoxTests {
	names := []string{}
	for _, left := range submitBoxLeftTests {
		names = append(names, regexp.QuoteMeta(left.test))
	}
	testing := &submitBoxTests{tree: tree, openGates: openGates, started: time.Now()}
	testing.run = exec.Command("go", slices.Concat([]string{"test", "-json", "-work", "-timeout", submitBoxTestsMost,
		"-skip", "^(" + strings.Join(names, "|") + ")$"}, covered.Patterns())...)
	testing.run.Dir, testing.run.Env = tree, slices.Clone(environment)
	if openGates {
		for _, reader := range whole_tree_readers.Readers {
			if reader.Gate != "" {
				testing.run.Env = append(testing.run.Env, reader.Gate+"=1")
			}
		}
	}
	testing.run.Stdout, testing.run.Stderr = &testing.output, &testing.output
	testing.startError = testing.run.Start()
	return testing
}

// end waits for the tests and says what failed, whole, and each test that skipped itself, by name.
func (testing *submitBoxTests) end() (int, string) {
	runError := testing.startError
	if runError == nil {
		runError = testing.run.Wait()
	}
	verdict := readTestJson(testing.output.Bytes())
	for _, skipped := range testsNamed(verdict.skipped) {
		fmt.Fprintf(streams.Output, "skipped itself: %s\n", skipped)
	}
	note := fmt.Sprintf("%d packages on %s/%s in %s beside the checks above, %d tests skipped themselves there, "+
		"named in the job's log", verdict.packagesPassed, runtime.GOOS, runtime.GOARCH,
		submitSeconds(time.Since(testing.started)), len(testsNamed(verdict.skipped)))
	if !testing.openGates {
		note += ", the tree tests behind a gate among them, since the change adds no package and moves no rule"
	}
	if submitBoxTestsPassed(verdict, runError) {
		work, readError := testing.keptWork()
		refusals := []string{}
		if readError == nil {
			refusals, readError = testing.rootReads(work)
		}
		if readError != nil {
			refusals = append(refusals, "what the tests read couldn't be read: "+readError.Error())
		}
		if len(refusals) == 0 {
			return 0, note
		}
		fmt.Fprintf(streams.Output, "every test passed, and the integrate job would refuse them:\n%s\n",
			strings.Join(refusals, "\n"))
		return 1, note
	}
	if verdict.unread != nil {
		fmt.Fprintf(streams.Output, "the tests' output couldn't be read whole: %v\n", verdict.unread)
	}
	for _, failed := range verdict.failedTests {
		fmt.Fprintf(streams.Output, "FAIL %s\n%s", failed, strings.Join(verdict.failedOutput[failed], ""))
	}
	for _, failed := range verdict.packagesFailed {
		fmt.Fprintf(streams.Output, "FAIL %s\n%s%s", failed, strings.Join(verdict.failedOutput[failed+" "], ""),
			strings.Join(verdict.timeouts[failed], ""))
	}
	// A package that didn't build says why outside any event, so what isn't one is said too.
	for line := range bytes.Lines(testing.output.Bytes()) {
		if !bytes.HasPrefix(line, []byte("{")) {
			fmt.Fprintf(streams.Output, "%s", line)
		}
	}
	var exited *exec.ExitError
	if runError != nil && !errors.As(runError, &exited) {
		fmt.Fprintf(streams.Output, "go test didn't run: %v\n", runError)
	}
	return 1, fmt.Sprintf("%d packages passed and %d failed", verdict.packagesPassed, len(verdict.packagesFailed))
}

// keptWork is a folder holding a link to each work directory go said it kept, as gotest.TestReads reads them. They are
// found by the names go printed and never by a `GOTMPDIR` of the run's own, which every test would take for its own
// temporary directory too.
func (testing *submitBoxTests) keptWork() (string, error) {
	runs, splitError := gotest.SplitRuns(testing.output.Bytes())
	if splitError != nil {
		return "", splitError
	}
	folder, folderError := os.MkdirTemp("", "steward-submit-tests-")
	if folderError != nil {
		return "", folderError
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
			directory, _ := ourDirectory(modules, importPath)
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
		func(importPath string) (string, bool) { return ourDirectory(modules, importPath) }), nil
}

// submitBoxTestsPassed is whether a run that ended with runError and said verdict passed: its exit and its events
// alike, read whole, and one package at the least, since a run of none exits 0 too.
func submitBoxTestsPassed(verdict boxVerdict, runError error) bool {
	return runError == nil && !verdict.failed() && verdict.unread == nil && verdict.packagesPassed > 0
}

package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/steward-go/source/gotest"
)

// Why each test package reran (Kirk's ask on #d49qcjg). Go's test cache explains its misses only under `GODEBUG`,
// which reaches every test binary, enters every test's key, breaks internal/go_language's and load's tests, and
// names no input under gocachetest at all; and `go test -exec`, which could keep it off the binaries, turns the test
// cache off whole. So the account reads the cause from what steward can read itself, through steward-go's
// gotest.ExplainReruns, against a record the last job left (gotest.RerunRecord):
//
//   - its test binary changed: the test package's build ID, or a build ID of a package it is built from, isn't the
//     last job's, so its own code or a package it imports changed, which is a rerun a change should cause;
//   - an input it reads changed while its binary didn't: a path its own test log says it opened or stat'd whose
//     object in the copied tree isn't the last job's, named (gotest.ReadsChanged), a path the last job's tests left off
//     the stamp, which the next lookup then misses, or a variable of the tests' environment whose value isn't the last
//     job's, named as a candidate, since the record can't say which package read which;
//   - unexplained: its binary is the last job's and nothing named moved, the case that says something not yet known;
//   - a keyed whole tree reader that ran apart: its whole tree key missed, which is the whole of why, since go never
//     replays a run through the wrapper (wholeTreeRerunCause), cohere's own cause in place of the library's.
//
// Every part of the tests is explained, each from its own go test's logs (testParts): the plain run, each shard of a
// sharded package, and each -race part, the -race run and its shards, against binaries compiled under -race. A
// package's shards are one test binary run once a shard, so one shard that replayed never hides another that ran: the
// driver's command/cohere ran 37 to 40 s in shard 2 of 3 on every job, its other shards replayed, and the plain
// run's reading took the package as replayed, so no line said why (#9pzhgen, #39hqrxk).

// rerunRecordName is the record's file in rerunRecordDirectory.
const rerunRecordName = "steward-test-binaries.json"

// rerunRecordDirectory is where the record is kept between jobs: the folder the integrate job keeps everything it keeps
// in (replayDirectory). Empty when there is none, and nothing is kept.
func (job *integrateJobRun) rerunRecordDirectory() string {
	return job.replayDirectory()
}

// listingGo runs go as gotest.Go does, under environment whole, the gate's (gateEnvironment), never this process's
// with it set over, so the listing of the test binaries after the tests is a cache hit in every compile. A run that
// fails is an error carrying what go wrote on standard error.
func listingGo(environment []string) gotest.Go {
	return func(directory string, arguments ...string) (string, error) {
		command := exec.Command("go", arguments...)
		command.Dir, command.Env = directory, environment
		var standardError bytes.Buffer
		command.Stderr = &standardError
		output, runError := command.Output()
		if runError != nil {
			return "", fmt.Errorf("%w: %s", runError, strings.TrimSpace(standardError.String()))
		}
		return string(output), nil
	}
}

// rerunCauseOf is why rerun's package ran in a part of the tests, race set for a -race part and apart set for the
// whole tree readers' own run: for a keyed whole tree reader whose run of that kind ran apart, its own key's miss
// (wholeTreeRerunCause), and for every other package go's cache's miss, the cause ExplainReruns read
// (gotest.CauseOfRerun). A gated reader's package runs in Tests too, its gate unset, under go's own key (#unexpl1),
// so its run there is go's miss, never its key's: on J-n3txe9q load's Tests shards said its key had missed.
func (job *integrateJobRun) rerunCauseOf(rerun gotest.Rerun, race bool, apart bool) string {
	_, gated := job.wholeTreeGating.keyed[rerun.Package]
	if missed, ranApart := job.wholeTreeRanApart[rerun.Package+raceSaid(race)]; ranApart && (apart || race || !gated) {
		return wholeTreeRerunCause(missed, rerun.Changed)
	}
	return rerun.Cause
}

// wholeTreeRerunCause is why a keyed whole tree reader that ran apart ran: apart, its key's miss as the line saying it
// runs apart puts it, and changed, the paths its own test log says it read that moved since the last job, named after
// it when there are any. go's cache is no part of it: go saves no result of a run through the wrapper
// (wholeTreeTestLogName), so a reader its key finds due always runs. Read as go's miss, a reader whose binary was the
// last job's and whose walk read nothing that moved said unexplained, as seven did on J-wtaf7fz, whose change touched
// only `.github`, which their walks skip and every key's names part holds.
func wholeTreeRerunCause(apart string, changed []string) string {
	cause := "its whole tree key missed, and go never replays a whole tree reader's run: " + apart
	if len(changed) > 0 {
		cause += "; " + gotest.ChangedReadsSaid(changed)
	}
	return cause
}

// testPart is one go test of the tests' script, as its output says it: which part it is, as a why-line names it, empty
// for the plain run, `shard 2 of 3` for a shard, `-race` for the -race run and `-race shard 2 of 3` for its shards; the
// step of the box whose job printed it, as the step line after the job's output names it, `tests`, `sharded:<package>`,
// `whole-tree`, `race`, `race-sharded:<package>`, `race-runs` or `whole-tree-race`, empty when no step line followed
// it; and the go test itself, the work directory it named, by its name in testWork, empty when it named none, the
// lines it printed, and whether it is a -race part, as gotest.ExplainReruns and gotest.JoinedLogs read a run.
type testPart struct {
	name string
	step string
	gotest.TestRun
}

// testParts reads output, the tests' script's, into its go tests in the order it printed them. The script prints each
// job's output whole, then its step line, a shard's after its marker and the -race parts after boxRaceMarker, so the
// output is cut at each of those lines first, and each piece between them split at the work directory each go test
// opens its own lines with (gotest.SplitRuns): a part runs from a marker, a step line or its work directory's line to
// the next of them, and the step line names the step of every part since the last. A job of several go tests, the
// -race runs narrowed to their tests, is a part for each. Output read only in part, a line past the reader's buffer,
// returns the parts before it and why.
func testParts(output []byte) ([]testPart, error) {
	section := ""
	parts := []testPart{}
	// piece is the lines since the last cut, which open a part named name.
	piece, name := []byte{}, ""
	// stepped is the first part no step line has named yet.
	stepped := 0
	cut := func() error {
		runs, splitError := gotest.SplitRuns(piece)
		for _, run := range runs {
			run.Race = strings.HasPrefix(name, "-race")
			parts = append(parts, testPart{name: name, TestRun: run})
		}
		piece = []byte{}
		return splitError
	}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		step, isStep := strings.CutPrefix(line, boxStepMarker)
		shard, isShard := strings.CutPrefix(line, boxShardMarker)
		if line != boxRaceMarker && !isStep && !isShard {
			piece = append(append(piece, line...), '\n')
			continue
		}
		if cutError := cut(); cutError != nil {
			return parts, cutError
		}
		switch {
		case line == boxRaceMarker:
			section = "-race"
			name, stepped = section, len(parts)
		case isStep:
			if fields := strings.Fields(step); len(fields) > 0 {
				for index := stepped; index < len(parts); index++ {
					parts[index].step = fields[0]
				}
			}
			name, stepped = section, len(parts)
		default:
			name = section
			if fields := strings.Fields(shard); len(fields) >= 3 && fields[1] == "of" {
				name = strings.TrimSpace(section + " shard " + fields[0] + " of " + fields[2])
			}
		}
	}
	// The last piece is cut before its parts are returned, read in full or only in part.
	cutError := cut()
	return parts, errors.Join(cutError, scanner.Err())
}

// racePackages is each race token's package, its run cut off (racePatterns), each once, in order.
func racePackages(races []string) []string {
	packages := []string{}
	for _, token := range races {
		if directory, _, _ := strings.Cut(token, raceRunSeparator); !slices.Contains(packages, directory) {
			packages = append(packages, directory)
		}
	}
	return packages
}

// plainLogs is every package's test log from the plain run's parts of output, the run before boxRaceMarker, each
// package's lines from all of its parts joined in the order they ran, read from reads by each part's work directory
// (gotest.JoinedLogs): the shape proveWholeTree holds a whole tree reader's reads to (#39hqrxk). The -race parts are
// left out, since a reader's plain run is proven by the plain key; raceLogs reads them. Output read only in part is no
// log of every part, so it returns none and why.
func plainLogs(output []byte, reads map[string]map[string][]string) (map[string][]string, error) {
	return logsOfParts(output, reads, false)
}

// raceLogs is plainLogs for the -race parts, the run after boxRaceMarker: a keyed reader's -race run is proven by
// these (proveWholeTreeRaces).
func raceLogs(output []byte, reads map[string]map[string][]string) (map[string][]string, error) {
	return logsOfParts(output, reads, true)
}

// logsOfParts is every package's test log from the parts of output that are -race parts when race is set and plain
// ones otherwise.
func logsOfParts(output []byte, reads map[string]map[string][]string, race bool) (map[string][]string, error) {
	parts, partsError := testParts(output)
	return logsOfRunParts(parts, partsError, reads, race)
}

// logsOfRunParts is logsOfParts of parts, the tests' go tests in order on either road (testParts, libraryTestParts),
// read only in part when partsError says why.
func logsOfRunParts(parts []testPart, partsError error, reads map[string]map[string][]string,
	race bool) (map[string][]string, error) {
	if partsError != nil {
		return nil, fmt.Errorf("the tests' output was read only in part: %w", partsError)
	}
	chosen := []gotest.TestRun{}
	for _, part := range parts {
		if part.Race == race {
			chosen = append(chosen, part.TestRun)
		}
	}
	return gotest.JoinedLogs(chosen, reads), nil
}

// sayWhy says, for each test package that ran rather than replayed in each of parts, the tests' go tests in order on
// either road (testParts, libraryTestParts), read only in part when partsError says why, why it ran
// (gotest.ExplainReruns, then rerunCauseOf), against the record the last job left in rerunRecordDirectory, then leaves
// this job's record there for the next, and keeps what it read for the library's units (rerunReport). A part's
// reruns are read from its own go test's logs in reads, by its work directory. Every part but the plain run is named
// after the package, and one whose log isn't there says so before its cause (gotest.Rerun.Why); the plain run's lines
// are the package and its cause alone, and it says once that its logs aren't there. Nothing it can't read stops the
// job: the account says what it couldn't read, and the tests' verdict is the tests'.
func (job *integrateJobRun) sayWhy(parts []testPart, partsError error, packages []string, races []string,
	moved []string, environment []string, listing []string, reads map[string]map[string][]string,
) {
	directory := job.rerunRecordDirectory()
	if directory == "" {
		job.say("why tests not read: no kept cache and no runner's shared Go cache to keep the record in")
		return
	}
	place := filepath.Join(directory, rerunRecordName)
	var last *gotest.RerunRecord
	contents, readError := os.ReadFile(place)
	switch {
	case readError == nil:
		last = &gotest.RerunRecord{}
		if json.Unmarshal(contents, last) != nil {
			job.say("why tests the last job's record at %s doesn't read, so no cause is read", place)
			last = nil
		}
	case !errors.Is(readError, fs.ErrNotExist):
		job.say("why tests the last job's record at %s is unread: %v", place, readError)
	}
	tree, treeError := copiedTreeObjects(job.repository, job.merge)
	if treeError != nil {
		job.say("why tests the copy's objects are unread, so no read is named: %v", treeError)
	}
	if partsError != nil {
		job.say("why tests the tests' output is unread past a line, so no part after it names a cause: %v", partsError)
	}
	runs := make([]gotest.TestRun, 0, len(parts))
	for _, part := range parts {
		runs = append(runs, part.TestRun)
	}
	started := time.Now()
	report, explainError := gotest.ExplainReruns(gotest.RerunInputs{
		Tree:         job.tree,
		Go:           listingGo(listing),
		Packages:     packages,
		RacePackages: racePackages(races),
		Runs:         runs,
		Reads:        reads,
		Objects:      tree,
		Last:         last,
		Environment:  environment,
		Moved:        moved,
	})
	if explainError != nil {
		job.say("why tests not read: %v", explainError)
		return
	}
	job.rerunReport = &report
	logs := 0
	for _, held := range reads {
		logs += len(held)
	}
	job.say("why tests %d test binaries read, %d test logs, against the record at %s (%s)",
		len(report.Next.Binaries)+len(report.Next.RaceBinaries), logs, place,
		integrateJobSeconds(time.Since(started)))
	// Each thing ExplainReruns couldn't read is its own error, joined, and said on a line of its own.
	unread := []error{report.Unread}
	if joined, isJoined := report.Unread.(interface{ Unwrap() []error }); isJoined {
		unread = joined.Unwrap()
	}
	for _, unreadError := range unread {
		if unreadError != nil {
			job.say("why tests %v", unreadError)
		}
	}
	// The plain parts that have said their logs aren't there, by their index among the parts.
	plainMissingSaid := map[int]bool{}
	for _, rerun := range report.Reruns {
		part := parts[rerun.Run]
		rerun.Cause = job.rerunCauseOf(rerun, part.Race, part.step == wholeTreeJobStep)
		if job.rerunCauses == nil {
			job.rerunCauses = map[string]string{}
		}
		if part.name != "" {
			job.rerunCauses[testRunKey(rerun.Package, rerun.Run)] = rerun.Why()
			job.say("why tests %s %s: %s", rerun.Package, part.name, rerun.Why())
			continue
		}
		// A work directory reads has no entry for is why every rerun of the part has no log, said once for the
		// part; one that holds none of a package's is that package's alone, and the plain run's lines don't say it.
		if _, held := reads[part.Work]; !held && !plainMissingSaid[rerun.Run] {
			plainMissingSaid[rerun.Run] = true
			job.say("why tests the plain run's test logs weren't found, so no read of its reruns is named: %s",
				rerun.LogMissing)
		}
		job.rerunCauses[testRunKey(rerun.Package, rerun.Run)] = rerun.Cause
		job.say("why tests %s: %s", rerun.Package, rerun.Cause)
	}
	encoded, encodeError := json.Marshal(report.Next)
	if encodeError == nil {
		encodeError = os.MkdirAll(directory, 0o755)
	}
	if encodeError == nil {
		encodeError = writeFileByRename(place, encoded)
	}
	if encodeError != nil {
		job.say("why tests this job's record wasn't kept at %s: %v", place, encodeError)
	}
}

// writeFileByRename writes contents to place through a temporary file beside it, renamed over it, so a job reading the
// record never reads half of one.
func writeFileByRename(place string, contents []byte) error {
	temporary, createError := os.CreateTemp(filepath.Dir(place), filepath.Base(place)+".partial-*")
	if createError != nil {
		return createError
	}
	_, writeError := temporary.Write(contents)
	closeError := temporary.Close()
	if joined := errors.Join(writeError, closeError); joined != nil {
		// Ignored: the write's own error is the one returned, and a partial file left is one the next write replaces.
		_ = os.Remove(temporary.Name())
		return joined
	}
	return os.Rename(temporary.Name(), place)
}

// copiedTreeObjects is every path of merge's tree, its submodules' gitlinks among them, by its mode, type and object
// (gotest.TreeObjects), read in one ls-tree, so the next job compares what a test read by its object, as the tree
// stamp times each file by its object (treestamp.Stamp).
func copiedTreeObjects(repository string, merge string) (map[string]string, error) {
	listing, listError := gitOutput(repository, "ls-tree", "-r", "-t", "-z", merge)
	if listError != nil {
		return nil, listError
	}
	return gotest.TreeObjects(listing)
}

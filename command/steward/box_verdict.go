package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/project"
	"github.com/system-inc/cohere/internal/testing/needs"
	"golang.org/x/mod/modfile"
)

// A box's verdict on a landing's tests, read from what its run printed: the integrate job runs macBoxScript on
// Shackler and reads the run here (readBoxRun, verdictLine, integrate_job_run.go), as Kirk's Mac read a gate box's
// when a landing's tests ran on one of our Macs (#rr818c8). The module's `go test` runs on the exact commit being
// landed, the -race run of the raceGated packages with it, and a test the run skipped is named on the job's account as
// run nowhere.
//
// A box failing a test refuses the landing. A box that refuses, gives no verdict, or says it tested another tree
// refuses it too, in its own words.

// boxMarker opens the line a gate box's run prints before its tests: the commit it checked out and the platform it
// tests on, which the integrate job reads to know whose verdict it holds.
const boxMarker = "steward-gate: tested "

// boxRaceMarker is the line a gate box's run prints before its -race run of the raceGated packages, which the integrate
// job reads apart from the module's run before it (#bnabymg).
const boxRaceMarker = "steward-gate: race"

// boxStepMarker opens each line a gate box's run prints when a step of it ends, `<step> <seconds>`, so a landing says
// what its gate's time went to (#bc8nf0r).
const boxStepMarker = "steward-gate: step "

// boxApartMarker is the line a gate box's run prints before the whole tree readers' own plain run, whose
// events then run to the next step line (#unexpl1). A gated reader's package runs in Tests too, in shards when it is a
// row of boxShardTable, so its keyed run's events, which follow its shards, would read as its last shard ending again
// and its gated tests ending twice: none of them is any shard's.
const boxApartMarker = "steward-gate: apart"

// boxStepBeside ends a step's line when the step ran beside others (#df7s7ej): its seconds are its own, said so the
// account shows where each job's time went, and never added to the run's wall, which the step named beside, the
// stage's own wall, counts once.
const boxStepBeside = "beside"

// slowestPackagesShown is how many of a run's slowest test binaries the job's account names, each with its time.
const slowestPackagesShown = 8

// boxVerdict is what a gate box's run said: the commit and platform it tested, each package's result, the tests it
// failed with their output, and the tests it skipped, each by import path and test name.
type boxVerdict struct {
	commit, operatingSystem, architecture string
	packagesPassed                        int
	packagesFailed                        []string
	failedTests                           []string
	failedOutput                          map[string][]string
	skipped                               map[string][]string
	// race is what the box's -race run of the raceGated packages said, nil when none was asked for.
	race *boxVerdict
	// refused is why the box refused to run the tests at all (sharedBoxRefusedMarker), empty when it ran them.
	refused string
	// verbRefused is the first way the runner's go-test verb refused a run or didn't run it (verbRefusal), empty when
	// it ran every run asked of it. readBoxRun makes it the box's refusal when nothing failed, and failureReport names
	// it beside the failures when something did.
	verbRefused string
	// unread is why the run's output was read only in part, a line past the reader's buffer, nil when it was read
	// whole: a run read in part is no verdict, since a failure past the line would read as a pass.
	unread error
	// optIn is every test or subtest, by import path, whose skip said it is opt-in (needs.OptInPhrase): no gate's
	// test, so the job's account names it as opt-in rather than as run nowhere.
	optIn map[string][]string
	// raceReports is each race the run reported, whole, in the order it printed them. test2json gives a report to
	// whichever test it was framing when the report was printed, often one that passed, so a report is read from the
	// stream itself: printing only the failed tests' output dropped every stack (#bnabymg, Nov 12).
	raceReports []string
	// timeouts is, for each package whose test binary hit go test's -timeout, everything it printed from its timeout's
	// panic on: the tests still running and every goroutine's stack. test2json gives that text to whichever test it
	// was framing, which never ends with a pass or a fail, so printing only the failed tests' output dropped it and a
	// timeout read as a bare `FAIL` with no test named (internal/go_language on Sun2, Nov 23, #r28e4nh).
	timeouts map[string][]string
	// steps is each step the box's run said it ended, `<step> <seconds>`, in order, and stepsWall their sum, the run's
	// wall from its first step's start; packageSeconds each package's test binary's run, from its pass or fail.
	steps          []string
	stepsWall      time.Duration
	packageSeconds map[string]float64
	// budget is the core budget the box's run said it kept to (boxBudgetMarker), empty when it kept to none.
	budget string
	// box names who ran the tests, as the gate's lines say it: the integrate job's box. It is the reader's to set,
	// since the box's own output never names it.
	box string
	// packagesReported is every package the run ended, by import path, in order: each pass, each fail and each
	// package-level skip, a package with no test files.
	packagesReported []string
	// shardedRuns is what the run said of each package it ran in shards (sharded_run.go), by import path, and
	// shardedPackages those packages in the order their listings were said. shardCounts is each one's shards, for the
	// timing report, and shardGaps every way their shards failed to run each listed test exactly once.
	shardedRuns     map[string]*shardedRun
	shardedPackages []string
	shardCounts     map[string]int
	shardGaps       []string
	// stopped is each job the run stopped at its first red rather than print (boxStoppedMarker), its name and the
	// package whose red stopped it: their packages ran in part or not at all, so none is counted (#1j7qd09).
	stopped []string
	// taggedRuns is what the run said of each tagged job (tagged_run.go), in order, held to the tests it selected and
	// apart from the shards of the package it runs in.
	taggedRuns []*taggedRun
}

// timeoutPanic opens what a test binary prints when go test's -timeout ends it (testing's own words).
const timeoutPanic = "panic: test timed out after "

// raceReportStart and raceReportEnd are the race detector's lines around each report it prints.
const (
	raceReportStart = "WARNING: DATA RACE"
	raceReportEnd   = "=================="
)

// raceReportsShown is how many race reports a refused landing prints whole; the rest are counted.
const raceReportsShown = 3

// testEvent is one line of `go test -json`.
type testEvent struct {
	Action  string
	Package string
	Test    string
	Output  string
	// Elapsed is a pass's or a fail's seconds: a package's is its test binary's run, its compile not counted.
	Elapsed float64
}

// readTestJson reads `go test -json` from output, with the box's marker line before it, and anything else it printed
// ignored: a gap prints its own lines around the command's.
func readTestJson(output []byte) boxVerdict {
	verdict := boxVerdict{failedOutput: map[string][]string{}, skipped: map[string][]string{},
		optIn: map[string][]string{}, timeouts: map[string][]string{}, packageSeconds: map[string]float64{},
		shardedRuns: map[string]*shardedRun{}, shardCounts: map[string]int{}}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	// reading is whether the stream is inside a race report, from its first line to the rule that ends it.
	reading := false
	// timedOut is each package whose timeout panic the stream is inside, from its panic's line to the package's end.
	timedOut := map[string]bool{}
	// shardPackage and shardIndex are the sharded package and the shard whose output the stream is in, from its
	// marker on, empty and 0 before any.
	shardPackage, shardIndex := "", 0
	// apart is whether the stream is inside the whole tree readers' own run, from boxApartMarker to the step line that
	// ends it, where no event is a shard's.
	apart := false
	// tagged is the tagged job whose output the stream is in, from its marker to the next marker or step line, nil
	// before any: its events are its own, never a shard's.
	var tagged *taggedRun
	for scanner.Scan() {
		line := scanner.Text()
		if why, isRefusal := strings.CutPrefix(line, sharedBoxRefusedMarker); isRefusal {
			verdict.refused = strings.TrimSpace(why)
			continue
		}
		// The runner's go-test verb refusing, or not running, is never a failing test's (#stewverb): the first one
		// said is kept for readBoxRun.
		if refusal, isVerb := verbRefusal(line); isVerb {
			if verdict.verbRefused == "" {
				verdict.verbRefused = refusal
			}
			continue
		}
		if stopped, isStopped := strings.CutPrefix(line, boxStoppedMarker); isStopped {
			verdict.stopped = append(verdict.stopped, strings.TrimSpace(stopped))
			continue
		}
		if budget, isBudget := strings.CutPrefix(line, boxBudgetMarker); isBudget {
			verdict.budget = strings.TrimSpace(budget)
			continue
		}
		if line == boxApartMarker {
			apart = true
			tagged = nil
			continue
		}
		if step, isStep := strings.CutPrefix(line, boxStepMarker); isStep {
			apart = false
			tagged = nil
			name, rest, _ := strings.Cut(strings.TrimSpace(step), " ")
			seconds, mark, _ := strings.Cut(rest, " ")
			// Ignored: a step whose seconds don't read is said as 0s, since steps only say where the time went and no
			// verdict comes from them.
			spent, _ := strconv.Atoi(seconds)
			said := name + " " + (time.Duration(spent) * time.Second).String()
			if mark == boxStepBeside {
				verdict.steps = append(verdict.steps, said+" "+boxStepBeside)
				continue
			}
			verdict.steps = append(verdict.steps, said)
			verdict.stepsWall += time.Duration(spent) * time.Second
			continue
		}
		if listing, isListing := strings.CutPrefix(line, boxShardListingMarker); isListing {
			verdict.readShardListing(listing)
			tagged = nil
			continue
		}
		if shard, isShard := strings.CutPrefix(line, boxShardMarker); isShard {
			shardPackage, shardIndex = verdict.readShardMarker(shard)
			tagged = nil
			continue
		}
		if marker, isTagged := strings.CutPrefix(line, boxTaggedMarker); isTagged {
			if tagged = readTaggedMarker(marker); tagged != nil {
				verdict.taggedRuns = append(verdict.taggedRuns, tagged)
			}
			continue
		}
		if rest, isMarker := strings.CutPrefix(line, boxMarker); isMarker {
			commit, platform, _ := strings.Cut(rest, " on ")
			verdict.commit = strings.TrimSpace(commit)
			verdict.operatingSystem, verdict.architecture, _ = strings.Cut(strings.TrimSpace(platform), "/")
			continue
		}
		var event testEvent
		if !strings.HasPrefix(line, "{") || json.Unmarshal([]byte(line), &event) != nil || event.Package == "" {
			continue
		}
		key := event.Package + " " + event.Test
		// A sharded package's test binary ends once a shard, so its one result is read from them all once the stream
		// ends (finishShardedRuns), and every top-level test's end is kept for the shards' coverage.
		if tagged != nil {
			// A tagged job's events are held to its own selection. Its test binary ending is never a shard's, but a
			// failing one still fails the package its shards report as one.
			if run := verdict.shardedRuns[event.Package]; tagged.readEvent(event) && run != nil {
				run.failed = run.failed || event.Action == "fail"
				timedOut[event.Package] = false
				continue
			}
		} else if run := verdict.shardedRuns[event.Package]; run != nil && !apart {
			index := 0
			if event.Package == shardPackage {
				index = shardIndex
			}
			if run.readShardEvent(event, index) {
				timedOut[event.Package] = false
				continue
			}
		}
		switch {
		// A timeout's text is kept once, as the package's, never again as the output of the test it was framed in.
		case event.Action == "output" && (timedOut[event.Package] ||
			strings.HasPrefix(strings.TrimSpace(event.Output), timeoutPanic)):
			timedOut[event.Package] = true
			verdict.timeouts[event.Package] = append(verdict.timeouts[event.Package], event.Output)
		case event.Action == "output":
			verdict.failedOutput[key] = append(verdict.failedOutput[key], event.Output)
			text := strings.TrimSpace(event.Output)
			switch {
			case text == raceReportStart:
				reading = true
				verdict.raceReports = append(verdict.raceReports, event.Output)
			case reading && text == raceReportEnd:
				reading = false
			case reading:
				verdict.raceReports[len(verdict.raceReports)-1] += event.Output
			}
		// A gated whole tree reader's package passes twice when its keyed run ran, in Tests and in the whole-tree job
		// (#unexpl1), and is counted twice: the count says how many runs passed, and nothing is judged by it.
		case event.Test == "" && event.Action == "pass":
			timedOut[event.Package] = false
			verdict.packageSeconds[event.Package] = event.Elapsed
			verdict.packagesPassed++
			verdict.packagesReported = append(verdict.packagesReported, event.Package)
		case event.Test == "" && event.Action == "fail":
			timedOut[event.Package] = false
			verdict.packageSeconds[event.Package] = event.Elapsed
			verdict.packagesFailed = append(verdict.packagesFailed, event.Package)
			verdict.packagesReported = append(verdict.packagesReported, event.Package)
		case event.Test == "" && event.Action == "skip":
			verdict.packagesReported = append(verdict.packagesReported, event.Package)
		case event.Action == "fail":
			verdict.failedTests = append(verdict.failedTests, key)
		// A package-level skip is a package with no test files, which skipped no test. An opt-in skip, said in the
		// test's own output before its skip, is no gate's test, so it is named as opt-in, never as run nowhere.
		case event.Action == "skip" && event.Test != "" &&
			slices.ContainsFunc(verdict.failedOutput[key], func(line string) bool {
				return strings.Contains(line, needs.OptInPhrase)
			}):
			verdict.optIn[event.Package] = append(verdict.optIn[event.Package], event.Test)
		// A subtest is named whole, since its parent and the subtests beside it ran.
		case event.Action == "skip" && event.Test != "":
			if !slices.Contains(verdict.skipped[event.Package], event.Test) {
				verdict.skipped[event.Package] = append(verdict.skipped[event.Package], event.Test)
			}
		}
	}
	verdict.unread = scanner.Err()
	verdict.finishShardedRuns()
	// Each tagged job's gaps join the shards', after them.
	for _, run := range verdict.taggedRuns {
		verdict.shardGaps = append(verdict.shardGaps, run.coverageGaps(verdict.shardedPackages, verdict.shardedRuns)...)
	}
	return verdict
}

// failed reports whether the verdict holds a failure: a failed package, which a build failure is too, or a test.
func (verdict boxVerdict) failed() bool {
	return len(verdict.packagesFailed) > 0 || len(verdict.failedTests) > 0
}

// readShardListing reads the line after boxShardListingMarker, a sharded package's listing (sharded_run.go), into
// verdict. A run lists a package once, so a second listing of it is a gap, and the first is the one its shards are held
// to.
func (verdict *boxVerdict) readShardListing(line string) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return
	}
	if verdict.shardedRuns[fields[0]] != nil {
		verdict.shardGaps = append(verdict.shardGaps, fmt.Sprintf("%s's tests were listed twice", fields[0]))
		return
	}
	verdict.shardedRuns[fields[0]] = &shardedRun{listed: fields[1:], shards: map[int][][]string{},
		packageEnds: map[int]int{}, testEnds: map[string][]int{}, walls: map[int]time.Duration{}}
	verdict.shardedPackages = append(verdict.shardedPackages, fields[0])
}

// readShardMarker reads the line after boxShardMarker, a shard's (sharded_run.go), into verdict, and returns the
// package it names and the shard's index, which the events after it belong to. A marker that doesn't read, or names a
// package no listing named, is none: its events read as the stream's, and the shards' coverage finds its tests
// missing. Its wall, `<seconds>s` after the package, is kept for the timing report; no test's name reads as one, so a
// marker without it, a stand-in's, holds its tests from there.
func (verdict *boxVerdict) readShardMarker(line string) (string, int) {
	fields := strings.Fields(line)
	if len(fields) < 4 || fields[1] != "of" {
		return "", 0
	}
	index, indexError := strconv.Atoi(fields[0])
	count, countError := strconv.Atoi(fields[2])
	run := verdict.shardedRuns[fields[3]]
	if indexError != nil || countError != nil || run == nil {
		return "", 0
	}
	run.count = max(run.count, count)
	names := fields[4:]
	if len(names) > 0 {
		if seconds, isWall := strings.CutSuffix(names[0], "s"); isWall {
			if spent, wallError := strconv.Atoi(seconds); wallError == nil {
				run.walls[index] = time.Duration(spent) * time.Second
				names = names[1:]
			}
		}
	}
	run.shards[index] = append(run.shards[index], names)
	return fields[3], index
}

// finishShardedRuns reads each sharded package's shards as one package result: passed only if every shard's test
// binary passed, its seconds the slowest shard's, reported once. A package whose shards never ended is not reported,
// and its tests' coverage names them. Each package's gaps join the verdict's.
func (verdict *boxVerdict) finishShardedRuns() {
	for _, importPath := range verdict.shardedPackages {
		run := verdict.shardedRuns[importPath]
		verdict.shardGaps = append(verdict.shardGaps, run.coverageGaps(importPath)...)
		ended := 0
		for _, ends := range run.packageEnds {
			ended += ends
		}
		if ended == 0 {
			continue
		}
		verdict.shardCounts[importPath] = run.count
		verdict.packageSeconds[importPath] = run.slowest
		verdict.packagesReported = append(verdict.packagesReported, importPath)
		if run.failed {
			verdict.packagesFailed = append(verdict.packagesFailed, importPath)
			continue
		}
		verdict.packagesPassed++
	}
}

// shardRefusal is why a run's shards give no verdict, its -race run's among them, every gap named, or empty: when
// they covered each listing exactly once, and when the run refused or is red, since a refusal or a failing test is
// said first and a red run's shards can be short of their listing without the gate being any less red.
func (verdict boxVerdict) shardRefusal() string {
	gaps := slices.Clone(verdict.shardGaps)
	if verdict.race != nil {
		for _, gap := range verdict.race.shardGaps {
			gaps = append(gaps, "under -race, "+gap)
		}
	}
	if len(gaps) == 0 || verdict.refused != "" || verdict.failed() ||
		(verdict.race != nil && verdict.race.failed()) {
		return ""
	}
	return fmt.Sprintf("%s's shards didn't run each listed test exactly once, so its verdict is none: %s",
		verdict.box, strings.Join(gaps, "; "))
}

// testsNeverCompiledOn is every top-level test, by import path, in a file of modules that the lander's platform
// (landerSystem/landerArchitecture, the integrate job's) compiles and the platform operatingSystem/architecture never
// does, by its name or its build constraint: a box on another platform cannot report a test that does not exist there,
// so the job's account names it as run nowhere. The lander's platform is named rather than read from the build context,
// so a test of this runs the same on any machine (#acdf5mc).
func testsNeverCompiledOn(
	root string,
	modules []project.Module,
	landerSystem string,
	landerArchitecture string,
	operatingSystem string,
	architecture string,
) (map[string][]string, error) {
	lander := build.Default
	lander.GOOS, lander.GOARCH = landerSystem, landerArchitecture
	other := build.Default
	other.GOOS, other.GOARCH = operatingSystem, architecture
	found := map[string][]string{}
	for _, module := range modules {
		moduleRoot := filepath.Join(root, module.Directory)
		walkError := filepath.WalkDir(moduleRoot, func(file string, entry fs.DirEntry, pathError error) error {
			if pathError != nil {
				return pathError
			}
			name := entry.Name()
			if entry.IsDir() {
				if file != moduleRoot && (name == "testdata" || strings.HasPrefix(name, ".") ||
					strings.HasPrefix(name, "_") || fileExists(filepath.Join(file, "go.mod"))) {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(name, "_test.go") {
				return nil
			}
			directory := filepath.Dir(file)
			onLander, landerError := lander.MatchFile(directory, name)
			onOther, otherError := other.MatchFile(directory, name)
			if landerError != nil || otherError != nil || !onLander || onOther {
				return nil
			}
			parsed, parseError := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
			if parseError != nil {
				return parseError
			}
			relative, relativeError := filepath.Rel(moduleRoot, directory)
			if relativeError != nil {
				return relativeError
			}
			// The workspace leaves the root module's path empty, since its pattern is ./..., so it is read from the
			// module's go.mod: an empty one named the root's packages by their directory alone, which go test can't
			// load (command/cohere [setup failed], Nov 12).
			importPath := modulePath(moduleRoot, module.Path)
			if relative != "." {
				importPath = path.Join(importPath, filepath.ToSlash(relative))
			}
			for _, declaration := range parsed.Decls {
				function, isFunction := declaration.(*ast.FuncDecl)
				if isFunction && function.Recv == nil && strings.HasPrefix(function.Name.Name, "Test") &&
					!slices.Contains(found[importPath], function.Name.Name) {
					found[importPath] = append(found[importPath], function.Name.Name)
				}
			}
			return nil
		})
		if walkError != nil {
			return nil, fmt.Errorf("reading %s for tests %s/%s never compiles: %w", moduleRoot, operatingSystem,
				architecture, walkError)
		}
	}
	return found, nil
}

// modulePath is a module's import path: the one the workspace recorded, or, when it recorded none, the one its
// go.mod at moduleRoot declares.
func modulePath(moduleRoot string, recorded string) string {
	if recorded != "" {
		return recorded
	}
	// Ignored: a module with no readable go.mod has no path to read, and its tests are named by an empty one, which
	// go test refuses by name.
	goMod, _ := os.ReadFile(filepath.Join(moduleRoot, "go.mod"))
	return modfile.ModulePath(goMod)
}

func fileExists(file string) bool {
	_, statError := os.Stat(file)
	return statError == nil
}

// testsNamed is every test of a box's run, as "Name (import path)", sorted.
func testsNamed(tests map[string][]string) []string {
	named := []string{}
	for importPath, names := range tests {
		for _, name := range names {
			named = append(named, name+" ("+importPath+")")
		}
	}
	sort.Strings(named)
	return named
}

// readBoxRun reads what box's run of commit printed, output, ended as runError says, its module's run and then its
// -race run, asked for races, and returns its verdict, or why it is no verdict, which refuses the landing.
func readBoxRun(output []byte, runError error, box string, commit string, races []string) (boxVerdict, string) {
	verdict, refusal, decided := readBoxHalves(output, runError, box, commit)
	if decided {
		return verdict, refusal
	}
	raceFailed := verdict.race != nil && verdict.race.failed()
	switch {
	// A module half whose every job was stopped at a red in the -race half passed nothing, and is that red's.
	case verdict.packagesPassed == 0 && !verdict.failed() && !raceFailed:
		return boxVerdict{}, box + "'s run passed no package"
	// A module run that passed is followed by the -race run, so one that passed with no -race run after it was cut
	// short, and says nothing of the races it was asked about.
	case len(races) > 0 && !verdict.failed() && verdict.race == nil:
		return boxVerdict{}, box + "'s run said nothing of its -race run"
	case verdict.race != nil && verdict.race.packagesPassed == 0 && !raceFailed:
		return boxVerdict{}, box + "'s -race run passed no package"
	}
	return verdict, ""
}

// readWholeTreeOnlyRun reads what box's run of commit printed, output, ended as runError says, in the mode that runs
// the due whole tree readers alone (macBoxWholeTreeOnlyLine), plain being the import paths of the readers due for
// their plain run and race those due for their -race run, and returns its verdict, or why it is no verdict. It holds
// the run to what readBoxRun does but the packages each half passed: a module half holding the whole-tree job alone,
// or nothing when only -race runs are due, is that run's. A run that failed is its verdict, the failure read as it is.
// A run that passed must say every due reader in its half, plain or -race, and nothing else, since a package no due
// reader is says the run tested more than the readers, and a reader it never said is one nothing proves.
func readWholeTreeOnlyRun(output []byte, runError error, box string, commit string, plain []string,
	race []string) (boxVerdict, string) {
	verdict, refusal, decided := readBoxHalves(output, runError, box, commit)
	if decided {
		return verdict, refusal
	}
	raceReported := []string{}
	if verdict.race != nil {
		raceReported = verdict.race.packagesReported
	}
	if verdict.failed() || (verdict.race != nil && verdict.race.failed()) {
		return verdict, ""
	}
	for _, half := range []struct {
		due, reported []string
		said          string
	}{{due: plain, reported: verdict.packagesReported}, {due: race, reported: raceReported, said: " -race"}} {
		for _, importPath := range half.reported {
			if !slices.Contains(half.due, importPath) {
				return boxVerdict{}, fmt.Sprintf("%s's run ran %s%s, which no due whole tree reader is", box,
					importPath, half.said)
			}
		}
		for _, importPath := range half.due {
			if !slices.Contains(half.reported, importPath) {
				return boxVerdict{}, fmt.Sprintf("%s's run said nothing of the due whole tree reader %s%s", box,
					importPath, half.said)
			}
		}
	}
	return verdict, ""
}

// readBoxHalves reads what box's run of commit printed, output, ended as runError says, into its verdict, its module
// half and its -race half after boxRaceMarker, and decides what any reading of a run decides: a run read only in part,
// one that never said the commit or the platform it tested, or tested another commit, one stopped at a red that
// printed no failure, and one that ended in an error with no test failing are no verdict, refusal saying why, and a
// box's refusal is the verdict. decided is false when none of those holds, the verdict then the caller's to judge by
// what each half passed.
func readBoxHalves(output []byte, runError error, box string, commit string) (boxVerdict, string, bool) {
	moduleOutput, raceOutput, raced := bytes.Cut(output, []byte("\n"+boxRaceMarker+"\n"))
	verdict := readTestJson(moduleOutput)
	verdict.box = box
	if raced {
		race := readTestJson(raceOutput)
		race.box = box
		verdict.race = &race
		// A refusal said in the -race half, as a -race shard's job says one, is the run's, read as one said in the
		// module half is, so it never reads as a run that ended with no test failing (#zhkwys7).
		if verdict.refused == "" && race.refused != "" {
			verdict.refused = "its -race run: " + race.refused
		}
	}
	raceFailed := verdict.race != nil && verdict.race.failed()
	// A refusal of the runner's go-test verb is the box's refusal when nothing failed, and is named beside the
	// failures when something did, so neither a red test nor the road's failure hides the other (#stewverb).
	if verdict.race != nil && verdict.verbRefused == "" && verdict.race.verbRefused != "" {
		verdict.verbRefused = "its -race run: " + verdict.race.verbRefused
	}
	if verdict.verbRefused != "" && verdict.refused == "" && !verdict.failed() && !raceFailed {
		verdict.refused = verdict.verbRefused
	}
	// A run stopped at its first red names the jobs it stopped in either half, and is red whichever half held the red.
	stopped := slices.Clone(verdict.stopped)
	if verdict.race != nil {
		stopped = append(stopped, verdict.race.stopped...)
	}
	unread := verdict.unread
	if verdict.race != nil {
		unread = errors.Join(unread, verdict.race.unread)
	}
	switch {
	case unread != nil:
		return boxVerdict{}, fmt.Sprintf("%s's run couldn't be read whole: %v", box, unread), true
	// A refusal is the box declining to vouch for this landing: a mirror that doesn't hold the commit, a toolchain
	// that isn't the pinned one, or a module cache that doesn't match go.sum.
	case verdict.refused != "":
		return verdict, "", true
	case verdict.commit == "":
		return boxVerdict{}, fmt.Sprintf("%s's run never said what it tested (%s)", box,
			lastWords(output, describeEnd(runError))), true
	case verdict.commit != commit:
		return boxVerdict{}, fmt.Sprintf("%s tested %s, not %s", box, shortCommit(verdict.commit),
			shortCommit(commit)), true
	case verdict.operatingSystem == "" || verdict.architecture == "":
		return boxVerdict{}, box + "'s run never said which platform it tested on", true
	// A stop is only ever for a red, so one with no failure printed is a run that can't be read, never a green.
	case len(stopped) > 0 && !verdict.failed() && !raceFailed:
		return boxVerdict{}, fmt.Sprintf("%s's run stopped %s at a red, and printed no failure", box,
			strings.Join(stopped, "; ")), true
	case runError != nil && !verdict.failed() && !raceFailed:
		return boxVerdict{}, fmt.Sprintf("%s's run ended %s with no test failing (%s)", box,
			describeEnd(runError), lastWords(output, describeEnd(runError))), true
	}
	return verdict, "", false
}

// gapRefusedExitCode is gap's exit when it refused the command, so it never ran (LoomGapCommandLineInterface.ts).
const gapRefusedExitCode = 3

// gapHeld reports whether gap refused a command because another holds the box: it exits gapRefusedExitCode and says
// "<box> stayed held by <who> for <n> minutes" when a Mac's claim outlasted its wait (LoomHandGap.ts), "is held by"
// for another hand's gap, or "<box> holds hand job <id> (<mind>, ...): one job per box" for a hand job
// (LoomGapCommandLineInterface.ts); any other refusal is the box's word on this landing. It reads the exit from the
// error itself, since exitCodeOf reports an error it can't read and a gap that ran has none: it printed
// "steward: <nil>" on every landing Home took (Nov 12).
func gapHeld(runError error, output []byte) bool {
	var exited *exec.ExitError
	return errors.As(runError, &exited) && exited.ExitCode() == gapRefusedExitCode &&
		(bytes.Contains(output, []byte("held by")) || bytes.Contains(output, []byte("holds hand job")))
}

// terminalColor is a terminal's color sequence, which gap writes around its verdict words.
var terminalColor = regexp.MustCompile("\x1b\\[[0-9;]*m")

// lastWords is the last line of output that says something, its terminal colors taken out, so a refusal names why a
// box gave no verdict in gap's own words, "refused · ..." among them; fallback when it said nothing.
func lastWords(output []byte, fallback string) string {
	lines := strings.Split(strings.TrimSpace(terminalColor.ReplaceAllString(string(output), "")), "\n")
	if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
		return last + ", " + fallback
	}
	return fallback
}

// timingReport is where a run's time went, in one line: each step it said, then its slowest test binaries, each by
// import path and seconds, then each sharded package's shards' walls, so the bar on a test binary is read off every
// shard. It is empty when the run said none of them.
func (verdict boxVerdict) timingReport() string {
	parts := []string{}
	if verdict.budget != "" {
		parts = append(parts, "within "+verdict.budget)
	}
	if len(verdict.steps) > 0 {
		parts = append(parts, "by step "+strings.Join(verdict.steps, ", "))
	}
	packages := slices.Collect(maps.Keys(verdict.packageSeconds))
	slices.SortFunc(packages, func(one string, other string) int {
		return cmp.Or(cmp.Compare(verdict.packageSeconds[other], verdict.packageSeconds[one]), cmp.Compare(one, other))
	})
	slowest := []string{}
	for _, named := range packages[:min(slowestPackagesShown, len(packages))] {
		// A sharded package's seconds are its slowest shard's, said with how many shards ran it.
		shards := ""
		if count := verdict.shardCounts[named]; count > 0 {
			shards = fmt.Sprintf(" (slowest of %d shards)", count)
		}
		slowest = append(slowest, fmt.Sprintf("%s %.1fs%s", named, verdict.packageSeconds[named], shards))
	}
	if len(slowest) > 0 {
		parts = append(parts, "slowest test binaries "+strings.Join(slowest, ", "))
	}
	for _, importPath := range verdict.shardedPackages {
		if walls := verdict.shardedRuns[importPath].wallsSaid(importPath); walls != "" {
			parts = append(parts, walls)
		}
	}
	return strings.Join(parts, "; ")
}

// gateSkipsName is the file in the integrate job's record directory (rerunRecordDirectory) holding what the last job
// whose gate passed skipped, which the next job's skipJump reads against. Main's merge bodies once said the count, when
// a land verb wrote them; under the merge queue a merge's body is its pull request's title, which says none, so
// the jobs keep it themselves (#fqq150p).
const gateSkipsName = "steward-gate-skips.json"

// gateSkips is that record: how many tests the passed gate skipped, and the merge it tested.
type gateSkips struct {
	Skipped int    `json:"skipped"`
	Merge   string `json:"merge"`
}

// previousSkips is what verdictLine compares a gate's skips against: the last passed gate's count, or, when there is
// none to read, why, which is said and never read as a count.
type previousSkips struct {
	count   int
	merge   string
	unknown string
}

// readGateSkips reads the last passed gate's record in directory, unknown, saying why, when there is no directory to
// keep it in, no record there yet, or one that doesn't read.
func readGateSkips(directory string) previousSkips {
	if directory == "" {
		return previousSkips{unknown: "no kept cache and no runner's shared Go cache to keep the last gate's count in"}
	}
	place := filepath.Join(directory, gateSkipsName)
	contents, readError := os.ReadFile(place)
	if errors.Is(readError, fs.ErrNotExist) {
		return previousSkips{unknown: "no job before this one kept its gate's count at " + place}
	}
	if readError != nil {
		return previousSkips{unknown: fmt.Sprintf("the last gate's count at %s is unread: %v", place, readError)}
	}
	var kept gateSkips
	if json.Unmarshal(contents, &kept) != nil || kept.Skipped < 0 || kept.Merge == "" {
		return previousSkips{unknown: "the last gate's count at " + place + " doesn't read"}
	}
	return previousSkips{count: kept.Skipped, merge: kept.Merge}
}

// keepGateSkips leaves a passed gate's count in directory for the next job, nothing when there is no directory.
func keepGateSkips(directory string, kept gateSkips) error {
	if directory == "" {
		return nil
	}
	encoded, encodeError := json.Marshal(kept)
	if encodeError != nil {
		return encodeError
	}
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		return makeError
	}
	return writeFileByRename(filepath.Join(directory, gateSkipsName), encoded)
}

// skipJumpFloor is the least growth in skipped tests skipJump calls a jump, so a handful more on a small count never
// reads as one.
const skipJumpFloor = 20

// skipJump says, loudly, when a gate skipped far more tests than the last passed gate did, at before's merge: more
// than twice as many and at least skipJumpFloor more. 196 against 10 printed and changed nothing twice (#3kpxrdt); a
// jump that large is a gate that stopped running something, not a box that lacked a tool. It is empty when there is
// no jump.
func skipJump(now int, before previousSkips) string {
	if now <= 2*before.count || now-before.count < skipJumpFloor {
		return ""
	}
	return fmt.Sprintf("look before trusting this green: %d tests skipped, against %d at the last passed gate (%s), "+
		"so something this gate used to run ran nowhere", now, before.count, shortCommit(before.merge))
}

// failureReport is each failed test and package with its output, and each package's timeout whole, every goroutine's
// stack included, so a timeout names what it was waiting on.
func (verdict boxVerdict) failureReport() string {
	report := strings.Builder{}
	for _, failure := range slices.Concat(verdict.failedTests, verdict.packagesFailed) {
		fmt.Fprintf(&report, "  %s\n", failure)
		for _, line := range slices.Concat(verdict.failedOutput[failure], verdict.failedOutput[failure+" "]) {
			fmt.Fprintf(&report, "    %s", line)
		}
		if timeout := verdict.timeouts[failure]; len(timeout) > 0 {
			report.WriteString("    its test binary timed out, which printed:\n")
			for _, line := range timeout {
				fmt.Fprintf(&report, "      %s", line)
			}
		}
	}
	if verdict.verbRefused != "" {
		fmt.Fprintf(&report, "  and a run the runner's go-test verb was asked for never ran: %s\n", verdict.verbRefused)
	}
	return report.String()
}

func describeEnd(runError error) string {
	if runError == nil {
		return "with exit 0"
	}
	return runError.Error()
}

// verdictLine says a box's verdict on a landing's tests, read whole (readBoxRun), and returns the exit code and where
// they ran, as the job's account says it after what was tested, trust saying what the verdict holds against: a
// refusal, a failing test or a failing -race run refuses the landing, saying why, and a pass is said with its packages,
// the tests it skipped or never compiled and where its time went, and a jump in its skips against previous, or that
// previous holds no count to read one against. The integrate job says its verdict through it (integrate_job_run.go).
func verdictLine(
	worktree string,
	covered project.Workspace,
	verdict boxVerdict,
	trust string,
	previous previousSkips,
) (int, string) {
	if verdict.refused != "" {
		fmt.Fprintf(streams.Errors, "steward: %s refused to test this landing, so nothing landed: %s\n",
			verdict.box, verdict.refused)
		return 1, ""
	}
	platform := verdict.operatingSystem + "/" + verdict.architecture
	// Where the gate's time went, said whatever its verdict, so a slow gate can be read from any landing (#bc8nf0r).
	if timing := verdict.timingReport(); timing != "" {
		fmt.Fprintf(streams.Errors, "steward: %s's gate, %s\n", verdict.box, timing)
	}
	if verdict.race != nil {
		if timing := verdict.race.timingReport(); timing != "" {
			fmt.Fprintf(streams.Errors, "steward: %s's -race run, %s\n", verdict.box, timing)
		}
	}
	if verdict.failed() {
		fmt.Fprintf(streams.Errors, "steward: %s's tests on %s failed, so nothing landed:\n", verdict.box,
			platform)
		fmt.Fprint(streams.Errors, verdict.failureReport())
		return 1, ""
	}
	if verdict.race != nil && verdict.race.failed() {
		fmt.Fprintf(streams.Errors, "steward: %s's -race run on %s failed, so nothing landed:\n",
			verdict.race.box, platform)
		fmt.Fprint(streams.Errors, verdict.race.failureReport())
		printRaceReports(verdict.race.raceReports)
		return 1, ""
	}
	fmt.Fprintf(streams.Errors, "steward: %s's tests on %s passed, %d packages\n", verdict.box, platform,
		verdict.packagesPassed)
	where := fmt.Sprintf("on %s (%s, %d packages, %s)", verdict.box, platform, verdict.packagesPassed, trust)
	if verdict.race != nil {
		fmt.Fprintf(streams.Errors, "steward: %s's -race run passed, %d packages\n", verdict.box,
			verdict.race.packagesPassed)
		where += fmt.Sprintf(", %d of them again under -race", verdict.race.packagesPassed)
	}
	// A box on this machine's own platform compiles every test it does. One on another never compiles some, which
	// nothing runs, so they are named.
	if verdict.operatingSystem != runtime.GOOS || verdict.architecture != runtime.GOARCH {
		neverCompiled, neverCompiledError := testsNeverCompiledOn(worktree, covered.Modules, runtime.GOOS,
			runtime.GOARCH, verdict.operatingSystem, verdict.architecture)
		if neverCompiledError != nil {
			fmt.Fprintf(streams.Errors, "steward: %v\n", neverCompiledError)
			return 2, ""
		}
		if named := testsNamed(neverCompiled); len(named) > 0 {
			fmt.Fprintf(streams.Errors, "steward: %d tests never compiled on %s, so run nowhere: %s\n",
				len(named), platform, strings.Join(named, ", "))
			where += fmt.Sprintf(", %d never compiled on %s and run nowhere: %s", len(named), platform,
				strings.Join(named, ", "))
		}
	}
	skipped := testsNamed(verdict.skipped)
	if len(skipped) == 0 {
		where += ", nothing it skipped"
	} else {
		fmt.Fprintf(streams.Errors, "steward: %d tests skipped on %s, so run nowhere: %s\n", len(skipped),
			verdict.box, strings.Join(skipped, ", "))
		where += fmt.Sprintf(", %d skipped on %s and run nowhere: %s", len(skipped), verdict.box,
			strings.Join(skipped, ", "))
	}
	if previous.unknown != "" {
		fmt.Fprintf(streams.Errors, "steward: no skip count to read a jump against: %s\n", previous.unknown)
		where += "; no skip count to read a jump against"
	} else if jump := skipJump(len(skipped), previous); jump != "" {
		fmt.Fprintf(streams.Errors, "steward: %s\n", jump)
		where += "; " + jump
	}
	if optIn := testsNamed(verdict.optIn); len(optIn) > 0 {
		fmt.Fprintf(streams.Errors, "steward: opt-in, so run by no gate: %s\n", strings.Join(optIn, ", "))
		where += "; opt-in, which no gate runs: " + strings.Join(optIn, ", ")
	}
	// Where the gate's time went joins the landing's body too, so main's history holds it beside the gate's total.
	if timing := verdict.timingReport(); timing != "" {
		where += "; its gate " + timing
	}
	if verdict.race != nil {
		if timing := verdict.race.timingReport(); timing != "" {
			where += "; its -race run " + timing
		}
	}
	return 0, where
}

// printRaceReports prints the first raceReportsShown of a run's race reports whole, and counts the rest, so a refused
// landing shows where each race is without a lander pulling the stacks from the box by hand.
func printRaceReports(reports []string) {
	if len(reports) == 0 {
		return
	}
	fmt.Fprintf(streams.Errors, "steward: %d races reported, the first %d whole:\n", len(reports),
		min(len(reports), raceReportsShown))
	for _, report := range reports[:min(len(reports), raceReportsShown)] {
		for _, line := range strings.SplitAfter(strings.TrimRight(report, "\n"), "\n") {
			fmt.Fprintf(streams.Errors, "    %s", strings.TrimRight(line, "\n")+"\n")
		}
	}
	if len(reports) > raceReportsShown {
		fmt.Fprintf(streams.Errors, "steward: and %d more races, not shown\n", len(reports)-raceReportsShown)
	}
}

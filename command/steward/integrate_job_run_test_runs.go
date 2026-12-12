package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Schema 6 of the integrate job's report (Kirk's ask on #kv2qe2s, its shape agreed with Loom's API there) says the
// tests step by its parts, testParts, and every package run that ran rather than replayed, testRuns, so the pull
// request's comment can break Tests down as it does Verify and name the slowest package runs, why each ran and its
// slowest test. The unit is a package's run, not a test function: go runs each package as one binary with its tests
// beside each other, so the run is what costs the step its wall.

// reportTestParts is the tests step by its parts as schema 6 says it, each in seconds, left out when it didn't run:
// plain, the plain run's job (the whole tree readers' own go test runs inside it, after the plain one); shards, the
// sharded packages' jobs; race, the -race run's jobs; and box, the rest of the step, outside every test job. beside is
// whether the jobs ran at once, as the job's forecast asks when few will rerun: then shards and race are each the
// slowest of their jobs, beside plain, and box is the step less the stage's wall. Run one after another, shards and
// race are their jobs summed, and the four add up to the step. A -race run the box never printed, after a plain run
// that failed, is in box, since no step says its seconds.
type reportTestParts struct {
	Plain  *float64 `json:"plain,omitempty"`
	Shards *float64 `json:"shards,omitempty"`
	Race   *float64 `json:"race,omitempty"`
	Box    *float64 `json:"box,omitempty"`
	Beside bool     `json:"beside,omitempty"`
}

// reportTestRun is one package run that ran as schema 6's testRuns says it: the package by its path below the module,
// `.` the module's own, its run's seconds, which shard of its package it was and whether it ran under -race, left out
// when not, why it ran, and its slowest top-level test, each left out when the job read none that Loom takes.
type reportTestRun struct {
	Package     string             `json:"package"`
	Seconds     float64            `json:"seconds"`
	Shard       *reportShard       `json:"shard,omitempty"`
	Race        bool               `json:"race,omitempty"`
	Why         string             `json:"why,omitempty"`
	SlowestTest *reportSlowestTest `json:"slowestTest,omitempty"`
}

// reportShard is which shard a run was, index from 1, of how many.
type reportShard struct {
	Index int `json:"index"`
	Of    int `json:"of"`
}

// reportSlowestTest is a run's slowest top-level test, by its elapsed seconds as go test -json says them.
type reportSlowestTest struct {
	Name    string  `json:"name"`
	Seconds float64 `json:"seconds"`
}

// reportTestRunsDetailed is how many of the slowest test runs keep their why and slowest test whatever the line's
// size (reportLine), the ones the comment shows.
const reportTestRunsDetailed = 10

// reportTestRunsMost is the most rows testRuns holds under schema, the slowest kept, as Loom takes them: 400 from
// schema 7 (IntegrateJobTestRunsMost on loom's main), and 100 before it, which Loom's schema 6 reader holds a report
// to.
func reportTestRunsMost(schema int) int {
	if schema >= 7 {
		return 400
	}
	return 100
}

// The patterns Loom takes a run's texts by, its own (IntegrateLandings.ts, integrateJobTest*Pattern): a package
// or a test opens with a letter, a digit or an underscore, the root package being `.`. A row whose package doesn't fit
// is left out, and a why or a test name that doesn't fit is left out of its row. A why longer than its bound is cut at
// a word first (reportWhy). Each is also held free of reportHousePaths.
var (
	reportRunPackagePattern = regexp.MustCompile(`^(?:\.|[A-Za-z0-9_][A-Za-z0-9_./-]{0,99})$`)
	reportWhyPattern        = regexp.MustCompile(`^[A-Za-z0-9 _.,/()'":;-]{1,200}$`)
	reportTestNamePattern   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_./-]{0,99}$`)
)

// reportHousePaths are the house's own paths, Loom's HousePathMarks (HousePaths.ts): a text holding any of them never
// reaches a public pull request's comment, so a run's package, test or why holding one is left out as a pattern miss
// is (the leak of Nov 28).
var reportHousePaths = []string{"/Users/", "/home/ahra", "/opt/loom"}

// reportShardsMost is the most shards Loom takes a run's shard to be of.
const reportShardsMost = 1000

// reportTakes says whether text fits pattern and holds no house path, as Loom takes a run's text.
func reportTakes(pattern *regexp.Regexp, text string) bool {
	return pattern.MatchString(text) && !holdsHousePath(text)
}

// holdsHousePath says whether text holds any of reportHousePaths, which no text of the report may hold.
func holdsHousePath(text string) bool {
	for _, mark := range reportHousePaths {
		if strings.Contains(text, mark) {
			return true
		}
	}
	return false
}

// reportWhyMost is the most characters of a why Loom takes.
const reportWhyMost = 200

// testRunKey keys a package run by its import path and its part's place among the tests' parts (testParts), as sayWhy
// and testRuns read them, so two parts of one name, two narrowed -race runs of one package, are two runs.
func testRunKey(importPath string, part int) string {
	return importPath + "\x00" + strconv.Itoa(part)
}

// readTestParts reads the tests step's parts from output, the tests' script's, by the steps its box said it ended
// (readBoxSteps, testPartsOfSteps).
func readTestParts(output []byte, testsSeconds float64, stepRan bool) *reportTestParts {
	return testPartsOfSteps(readBoxSteps(output), testsSeconds, stepRan)
}

// testPartsOfSteps is the tests step's parts from steps, the run's in order, on either road: `tests` the plain job,
// `sharded:<package>` each sharded package's, `beside` the stage's wall when the jobs ran at once, and in the -race
// half the -race jobs. testsSeconds is the step's own seconds, which box is read against, and stepRan whether the step
// said them. It is nil when no test job's step was said.
func testPartsOfSteps(steps []boxStep, testsSeconds float64, stepRan bool) *reportTestParts {
	parts := reportTestParts{}
	// The stage's wall, the slowest shard's and -race job's seconds, and the plain job's, each 0 until a step says it,
	// and the shards' and -race jobs' sums, which are theirs when the jobs ran one after another.
	stage, shards, race, plain := 0.0, 0.0, 0.0, 0.0
	sharded, raced, planned, staged := false, false, false, false
	shardsSum, raceSum := 0.0, 0.0
	for _, step := range steps {
		if step.beside {
			parts.Beside = true
		}
		seconds, name := step.seconds, step.name
		switch {
		case !step.race && name == "tests":
			plain, planned = seconds, true
		case !step.race && strings.HasPrefix(name, "sharded:"):
			shards, sharded = max(shards, seconds), true
			shardsSum += seconds
		case !step.race && name == "beside":
			stage, staged = seconds, true
		case step.race && (name == "race" || name == "race-runs" || strings.HasPrefix(name, "race-sharded:")):
			race, raced = max(race, seconds), true
			raceSum += seconds
		}
	}
	if !planned && !sharded && !raced {
		return nil
	}
	if planned {
		parts.Plain = &plain
	}
	if sharded {
		if !parts.Beside {
			shards = shardsSum
		}
		parts.Shards = &shards
	}
	if raced {
		if !parts.Beside {
			race = raceSum
		}
		parts.Race = &race
	}
	if !staged {
		// Run one after another, the stage is every job's seconds summed.
		stage = plain + shardsSum + raceSum
	}
	// Jobs run at once with no stage wall said leave the stage unknown, so box is left out rather than guessed.
	if stepRan && (staged || !parts.Beside) {
		box := math.Round(max(testsSeconds-stage, 0)*10) / 10
		parts.Box = &box
	}
	return &parts
}

// readTestRuns reads every package run of output, the tests' script's, that ran rather than replayed, part by part
// (testParts): its seconds from its package's pass or fail, its slowest top-level test, and why it ran from causes,
// sayWhy's by testRunKey. Each package is named by its path below module, `.` for the module's own, and one outside
// it keeps its import path. The slowest most are kept (reportTestRunsMost), slowest first, a tie in the stream's order;
// a row whose package Loom doesn't take is left out, and each left out is said through leftOut, a line apiece.
func readTestRuns(output []byte, module string, causes map[string]string, most int,
	leftOut func(string),
) []reportTestRun {
	// Ignored: the report reads runs only from output its counts read whole, through this same reader, so it never
	// fails here.
	parts, _ := testParts(output)
	return testRunsOf(parts, module, causes, most, leftOut)
}

// testRunsOf is readTestRuns of parts, the tests' go tests in order on either road (testParts, libraryTestParts).
func testRunsOf(parts []testPart, module string, causes map[string]string, most int,
	leftOut func(string),
) []reportTestRun {
	runs := []reportTestRun{}
	for partIndex, part := range parts {
		race := strings.HasPrefix(part.name, "-race")
		var shard *reportShard
		if _, after, isShard := strings.Cut(part.name, "shard "); isShard {
			index, of, _ := strings.Cut(after, " of ")
			// Ignored: testParts writes both as whole numbers, and a shard that doesn't read is said as none.
			shardIndex, _ := strconv.Atoi(index)
			// Ignored: as the index.
			shardOf, _ := strconv.Atoi(of)
			// A package run in one shard, `1 of 1`, is said as unsharded, since Loom takes a shard of 2 or more alone.
			if shardIndex >= 1 && shardOf >= 2 && shardIndex <= shardOf && shardOf <= reportShardsMost {
				shard = &reportShard{Index: shardIndex, Of: shardOf}
			}
		}
		ended, cached, order := map[string]float64{}, map[string]bool{}, []string{}
		slowest := map[string]reportSlowestTest{}
		scanner := bufio.NewScanner(bytes.NewReader(part.Stream))
		scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for scanner.Scan() {
			var event testEvent
			if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" {
				continue
			}
			if event.Action == "output" && event.Test == "" && replayedLine(event.Output) {
				cached[event.Package] = true
				continue
			}
			if event.Action != "pass" && event.Action != "fail" {
				continue
			}
			if event.Test == "" {
				if _, seen := ended[event.Package]; !seen {
					order = append(order, event.Package)
				}
				ended[event.Package] = event.Elapsed
				continue
			}
			if strings.Contains(event.Test, "/") {
				continue
			}
			if event.Elapsed > slowest[event.Package].Seconds || slowest[event.Package].Name == "" {
				slowest[event.Package] = reportSlowestTest{Name: event.Test, Seconds: event.Elapsed}
			}
		}
		for _, importPath := range order {
			if cached[importPath] {
				continue
			}
			named := belowModule(importPath, module)
			if !reportTakes(reportRunPackagePattern, named) {
				leftOut(fmt.Sprintf("test runs leave out %s %s: its name is no package Loom takes, %s, or holds a "+
					"house path", importPath, part.name, reportRunPackagePattern))
				continue
			}
			// Ignored: elapsed seconds are never negative, and reportTenths says only that.
			seconds, _ := reportTenths(ended[importPath])
			run := reportTestRun{Package: named, Seconds: seconds, Shard: shard, Race: race,
				Why: reportWhy(causes[testRunKey(importPath, partIndex)])}
			if test, found := slowest[importPath]; found && reportTakes(reportTestNamePattern, test.Name) {
				// Ignored: as the run's own seconds.
				test.Seconds, _ = reportTenths(test.Seconds)
				run.SlowestTest = &test
			}
			runs = append(runs, run)
		}
	}
	slices.SortStableFunc(runs, func(first reportTestRun, second reportTestRun) int {
		return cmp.Compare(second.Seconds, first.Seconds)
	})
	if len(runs) > most {
		leftOut(fmt.Sprintf("test runs leave out the %d fastest of %d: Loom takes the slowest %d", len(runs)-most,
			len(runs), most))
		runs = runs[:most]
	}
	return runs
}

// belowModule is importPath named by its path below module, `.` for the module itself, or importPath whole when it is
// outside it or module is empty.
func belowModule(importPath string, module string) string {
	if module == "" {
		return importPath
	}
	if importPath == module {
		return "."
	}
	if below, isBelow := strings.CutPrefix(importPath, module+"/"); isBelow {
		return below
	}
	return importPath
}

// reportWhy is cause as a run's why: cut at a word to fit reportWhyMost with `...` after it, and empty when it is
// empty or still holds a character Loom doesn't take, a link, which would render on a public comment, or a house
// path.
func reportWhy(cause string) string {
	why := strings.Join(strings.Fields(cause), " ")
	if len(why) > reportWhyMost {
		cut := why[:reportWhyMost-3]
		if space := strings.LastIndex(cut, " "); space > 0 {
			cut = cut[:space]
		}
		why = strings.TrimRight(cut, " ,;:") + "..."
	}
	if strings.Contains(why, "://") || !reportTakes(reportWhyPattern, why) {
		return ""
	}
	return why
}

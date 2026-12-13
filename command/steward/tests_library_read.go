package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"math"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/steward-go/source/gotest"
	"github.com/system-inc/steward-go/source/report"
)

// What the library's test run ran (gotest.TestsRan), read into the shape the account after the tests reads on either
// road (testsRun, testsAccount): each go test named as the script's output names it, its part and its step, from the
// job names and units the library hands back, never from a marker, so the report's step names and Loom's part words
// are the script road's own.

// libraryTestsRun is ran as a testsRun: its go tests in the library's order (libraryTestParts), each half's, whether a
// -race half ran, the steps their time went to (libraryBoxSteps), beside when the plan ran its parts at once and wall
// the whole run's, and environment, the plan's variables as the script's environment lines say them
// (testsEnvironmentSaid).
func libraryTestsRun(ran gotest.TestsRan, beside bool, wall time.Duration, environment map[string]string) testsRun {
	parts := libraryTestParts(ran)
	run := testsRun{parts: parts, plain: []testPart{}, race: []testPart{},
		steps: libraryBoxSteps(parts, beside, wall), environment: testsEnvironmentSaid(environment)}
	for _, part := range parts {
		if part.Race {
			run.race = append(run.race, part)
			continue
		}
		run.plain = append(run.plain, part)
	}
	run.raced = len(run.race) > 0
	return run
}

// libraryTestParts is each go test of ran, in the order ran.Runs holds them, so a part's place is its run's, which
// ExplainReruns' Rerun.Run and WriteUnits match by, named as testParts names the script's: its part, empty for the
// plain run, `shard <n> of <m>` for a shard, `-race` before either for a -race run; and its step, the script's job
// that would have printed it (libraryPartStep).
func libraryTestParts(ran gotest.TestsRan) []testPart {
	parts := make([]testPart, 0, len(ran.Runs))
	for index, run := range ran.Runs {
		unit := gotest.TestUnit{Run: -1}
		for _, held := range ran.Units {
			if held.Run == index {
				unit = held
				break
			}
		}
		name := ""
		if unit.Unit.Shard != nil {
			name = fmt.Sprintf("shard %d of %d", unit.Unit.Shard.Index, unit.Unit.Shard.Of)
		}
		if run.Race {
			name = strings.TrimSpace("-race " + name)
		}
		parts = append(parts, testPart{name: name, step: libraryPartStep(unit, run.Race), TestRun: run})
	}
	return parts
}

// libraryPartStep is the script's step for the go test that reported unit, a race one when race: a shard's is its
// sharded package's job, `sharded:<package>` or `race-sharded:<package>`; a test job's is its name up to its first
// space, `tests` for a gated package's, wholeTreeJobStep or wholeTreeRaceJobStep for the readers'; a -race run narrowed
// by its run's is `race-runs` and any other's `race`; and the plain run's `tests`. A go test that reported no unit has
// no step, as a script part no step line followed has none.
func libraryPartStep(unit gotest.TestUnit, race bool) string {
	if unit.Run < 0 {
		return ""
	}
	if unit.Unit.Shard != nil {
		if race {
			return "race-sharded:" + unit.Package
		}
		return "sharded:" + unit.Package
	}
	suffix := strings.TrimSpace(strings.TrimPrefix(unit.Unit.Name, unit.Package))
	switch {
	case suffix == "-race":
		return "race"
	case strings.HasPrefix(suffix, "-race "):
		return "race-runs"
	case suffix == "":
		return "tests"
	}
	step, _, _ := strings.Cut(suffix, " ")
	return step
}

// libraryBoxSteps is the steps of parts, each step once in the order it first ran, its seconds its go tests' walls
// (partWall) summed, a sharded package's shards' the slowest of them since they ran at once; each beside when the plan
// ran its parts at once, and then the stage's wall, wall, said as the step `beside`, as the script says it.
func libraryBoxSteps(parts []testPart, beside bool, wall time.Duration) []boxStep {
	steps := []boxStep{}
	places := map[string]int{}
	for _, part := range parts {
		if part.step == "" {
			continue
		}
		place, seen := places[part.step]
		if !seen {
			place = len(steps)
			places[part.step] = place
			steps = append(steps, boxStep{name: part.step, race: part.Race, beside: beside})
		}
		seconds := partWall(part.Stream).Seconds()
		if strings.Contains(part.step, "sharded:") {
			steps[place].seconds = max(steps[place].seconds, seconds)
			continue
		}
		steps[place].seconds += seconds
	}
	for index := range steps {
		steps[index].seconds = math.Round(steps[index].seconds)
	}
	if beside {
		steps = append(steps, boxStep{name: "beside", seconds: math.Round(wall.Seconds())})
	}
	return steps
}

// partWall is how long stream's go test ran, from its first event to its last, as go stamps them, 0 when it holds
// fewer than two. The script's steps time a job from its start, its compile among it, so a part's wall here leaves out
// what go did before its first event.
func partWall(stream []byte) time.Duration {
	var first time.Time
	var last time.Time
	scanner := bufio.NewScanner(bytes.NewReader(stream))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var event timedEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Time.IsZero() {
			continue
		}
		if first.IsZero() || event.Time.Before(first) {
			first = event.Time
		}
		if event.Time.After(last) {
			last = event.Time
		}
	}
	if first.IsZero() {
		return 0
	}
	return last.Sub(first)
}

// testsEnvironmentSaid is environment, the variables the plan's go tests start with, as boxEnvironmentMarker's lines
// say the script's, a line a variable in byte order: its name, then its value for a path (boxEnvironmentPaths), or
// `sha256 ` and the first 12 hex of its value's sha256 for any other, so no secret reaches a log and two jobs' lines
// name a variable whose value moved between them on either road.
func testsEnvironmentSaid(environment map[string]string) []string {
	paths := strings.Split(boxEnvironmentPaths, "|")
	lines := []string{}
	for _, name := range slices.Sorted(maps.Keys(environment)) {
		value := environment[name]
		if slices.Contains(paths, name) {
			lines = append(lines, name+" "+value)
			continue
		}
		sum := sha256.Sum256([]byte(value))
		lines = append(lines, name+" sha256 "+hex.EncodeToString(sum[:])[:12])
	}
	return lines
}

// libraryVerdict is the verdict of tests, ran as libraryTestsRun read it, as readBoxRun reads the script's: box's, of
// commit, on the platform steward runs on, the library's go tests running there in the job's copied tree. Each half's
// tests, their failures and output, skips, opt-in tests, race reports and timeouts are read from its go tests'
// streams (readTestJson), and its packages from ran's units, a sharded package's shards folded into one result, passed
// only when every shard passed, as the script folds them. The steps are the run's (libraryBoxSteps), and a red the
// library stopped at names what it stopped. It is no verdict, with why, as the script's run is none: either half's
// streams read only in part, as readBoxRun refuses the script's, so a failure past a line too long to read is never
// missed; ended by runError with nothing failing (a shard's gap or a refusal among it); no package passed; or races
// asked with no -race half after a plain half that passed.
func libraryVerdict(ran gotest.TestsRan, tests testsRun, runError error, box string, commit string,
	racesAsked bool) (boxVerdict, string) {
	verdict := libraryHalfVerdict(ran, tests.plain, tests.steps, false)
	verdict.box, verdict.commit = box, commit
	verdict.operatingSystem, verdict.architecture = runtime.GOOS, runtime.GOARCH
	if ran.Red != "" {
		verdict.stopped = []string{"the go tests after the first red, " + ran.Red}
	}
	unread := verdict.unread
	if tests.raced {
		race := libraryHalfVerdict(ran, tests.race, tests.steps, true)
		race.box = box
		verdict.race = &race
		unread = errors.Join(unread, race.unread)
	}
	raceFailed := verdict.race != nil && verdict.race.failed()
	switch {
	case unread != nil:
		return boxVerdict{}, fmt.Sprintf("%s's run through the library couldn't be read whole: %v", box, unread)
	case runError != nil && !verdict.failed() && !raceFailed:
		return boxVerdict{}, fmt.Sprintf("%s's run through the library ended with no test failing: %v", box,
			runError)
	case verdict.packagesPassed == 0 && !verdict.failed() && !raceFailed:
		return boxVerdict{}, box + "'s run passed no package"
	case racesAsked && !verdict.failed() && verdict.race == nil:
		return boxVerdict{}, box + "'s run said nothing of its -race run"
	case verdict.race != nil && verdict.race.packagesPassed == 0 && !raceFailed:
		return boxVerdict{}, box + "'s -race run passed no package"
	}
	return verdict, ""
}

// libraryHalfVerdict is the verdict of one half of ran, the -race one when race, whose go tests are parts and whose
// steps are among steps.
func libraryHalfVerdict(ran gotest.TestsRan, parts []testPart, steps []boxStep, race bool) boxVerdict {
	streams := [][]byte{}
	for _, part := range parts {
		streams = append(streams, part.Stream)
	}
	// The streams hold no shard listing, so readTestJson reads each shard's end as a package's: the packages are
	// counted from the units below in its place.
	verdict := readTestJson(bytes.Join(streams, nil))
	verdict.packagesPassed, verdict.packagesFailed, verdict.packagesReported = 0, nil, nil
	verdict.packageSeconds, verdict.shardCounts = map[string]float64{}, map[string]int{}
	for _, step := range steps {
		if step.race != race {
			continue
		}
		spent := time.Duration(step.seconds) * time.Second
		said := step.name + " " + spent.String()
		if step.beside {
			verdict.steps = append(verdict.steps, said+" "+boxStepBeside)
			continue
		}
		verdict.steps = append(verdict.steps, said)
		verdict.stepsWall += spent
	}
	// Each unit by its name, a sharded package's shards one name, in the order first read: its package, and whether any
	// of it failed or never passed.
	importPaths, failed, skipped, order := map[string]string{}, map[string]bool{}, map[string]bool{}, []string{}
	for _, held := range ran.Units {
		if held.Run < 0 || held.Run >= len(ran.Runs) || ran.Runs[held.Run].Race != race {
			continue
		}
		name := held.Unit.Name
		if _, seen := importPaths[name]; !seen {
			importPaths[name] = held.Package
			order = append(order, name)
		}
		failed[name] = failed[name] || held.Unit.Outcome == report.StepFailed
		skipped[name] = skipped[name] || held.Unit.Outcome == report.StepSkipped
		if held.Unit.Shard != nil {
			verdict.shardCounts[held.Package] = int(held.Unit.Shard.Of)
		}
		verdict.packageSeconds[held.Package] = max(verdict.packageSeconds[held.Package], held.Unit.Seconds)
	}
	for _, name := range order {
		switch {
		case failed[name]:
			verdict.packagesFailed = append(verdict.packagesFailed, importPaths[name])
		case skipped[name]:
			// A package with no test files, or one a red stopped before it said its end: neither passed.
			continue
		default:
			verdict.packagesPassed++
		}
		verdict.packagesReported = append(verdict.packagesReported, importPaths[name])
	}
	return verdict
}

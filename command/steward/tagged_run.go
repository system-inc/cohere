package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// A tagged package's tests run in a go test of their own (tagged_tests), beside the package's plain run, whose shards
// the verdict holds to the package's listing (sharded_run.go). Its JSON names the same package path as the shards', so
// the script prints a marker before it (taggedMarkerFunction) and the verdict reader files every event after the marker
// under that tagged job: held against the tests the job selected, never against the shards' listing, and never counted
// as a shard's test binary ending.

// boxTaggedMarker opens the line a box's run prints before a tagged job's JSON: `<mode> <directory> <tag>`, the mode
// `plain` or `race`, then the top-level tests the job's run selected as its tagged binary lists them, each separated by
// a space. It never opens with boxShardMarker, which would read it as a shard's.
const boxTaggedMarker = "steward-gate: tagged "

// taggedMarkerFunction is the script's function printing a tagged job's marker. Its arguments are the mode, the go
// test flags the job runs under (`-race` or none), the tag, the job's -run, its package and its directory. The names
// are what go test -list gives under the job's tag and run, so a run that selects every test (`.`) names them too.
const taggedMarkerFunction = `taggedMarker() {
  local mode="$1" flags="$2" tag="$3" run="$4" package="$5" directory="$6" selected
  selected=$(go test $countFlag $flags -tags "$tag" -list "$run" "$package" 2>&1 |
    grep -E '^(Test|Example|Fuzz)[^[:space:]]*$' | tr '\n' ' ' || true)
  echo "` + boxTaggedMarker + `$mode $directory $tag ${selected% }"
}
`

// taggedRun is what a box's run said of one tagged job: its mode, directory and tag, the tests its marker said it
// selected, how many times each top-level test ended in its JSON, and how many times its test binary ended.
type taggedRun struct {
	mode, directory, tag string
	selected             []string
	testEnds             map[string]int
	packageEnds          int
}

// readTaggedMarker reads the line after boxTaggedMarker into a tagged job, nil when it names no mode, directory and tag
// or a mode other than plain and race: its events then read as the stream's.
func readTaggedMarker(line string) *taggedRun {
	fields := strings.Fields(line)
	if len(fields) < 3 || (fields[0] != "plain" && fields[0] != "race") {
		return nil
	}
	return &taggedRun{mode: fields[0], directory: fields[1], tag: fields[2], selected: fields[3:],
		testEnds: map[string]int{}}
}

// step is the job's step name, as tagged_tests names it.
func (run *taggedRun) step() string {
	row := tagged_tests.Row{Directory: run.directory, Tag: run.tag}
	if run.mode == "race" {
		return tagged_tests.RaceJobStep(row)
	}
	return tagged_tests.JobStep(row)
}

// readEvent reads a JSON event said under the tagged job: a top-level test's pass, fail or skip as that test ending and
// the package's as the job's test binary ending, which it reports. A subtest stays with its parent.
func (run *taggedRun) readEvent(event testEvent) bool {
	if event.Action != "pass" && event.Action != "fail" && event.Action != "skip" {
		return false
	}
	if event.Test != "" {
		if !strings.Contains(event.Test, "/") {
			run.testEnds[event.Test]++
		}
		return false
	}
	run.packageEnds++
	return true
}

// coverageGaps is every way the job fails to run its selection exactly once, each naming a test or its job: a job that
// selected no test, a selected test that didn't end exactly once, a test that ended without being selected, and a test
// binary that didn't end exactly once, and a selected name the listing of a sharded package it runs in holds too, which
// would run in the shards and in this job, twice. The sharded packages are given by import path, with what each said.
func (run *taggedRun) coverageGaps(shardedPackages []string, shardedRuns map[string]*shardedRun) []string {
	gaps := []string{}
	step := run.step()
	if len(run.selected) == 0 {
		gaps = append(gaps, fmt.Sprintf("the tagged job %s selected no test", step))
	}
	if run.packageEnds != 1 {
		gaps = append(gaps, fmt.Sprintf("the tagged job %s ended its test binary %d times", step, run.packageEnds))
	}
	seen := map[string]bool{}
	for _, name := range run.selected {
		if seen[name] {
			gaps = append(gaps, fmt.Sprintf("%s (%s) is selected twice by the tagged job %s", name, run.directory,
				step))
			continue
		}
		seen[name] = true
		if ends := run.testEnds[name]; ends != 1 {
			gaps = append(gaps, fmt.Sprintf("%s (%s) ended %d times in the tagged job %s", name, run.directory, ends,
				step))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(run.testEnds)) {
		if !seen[name] {
			gaps = append(gaps, fmt.Sprintf("%s (%s) ended in the tagged job %s, which its selection doesn't hold",
				name, run.directory, step))
		}
	}
	for _, importPath := range shardedPackages {
		if importPath != run.directory && !strings.HasSuffix(importPath, "/"+run.directory) {
			continue
		}
		for _, name := range run.selected {
			if slices.Contains(shardedRuns[importPath].listed, name) {
				gaps = append(gaps, fmt.Sprintf("%s (%s) is in its shards' listing and in the selection of the "+
					"tagged job %s, so it would run twice", name, importPath, step))
			}
		}
	}
	return gaps
}

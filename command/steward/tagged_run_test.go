//go:build unix

package main

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/needs"
)

// taggedProbePackage is the sharded package the verdict tests run a tagged job beside, in the directory
// taggedProbeDirectory, whose tagged job's step is taggedProbeStep.
const (
	taggedProbePackage   = "example.com/module/internal/probe"
	taggedProbeDirectory = "internal/probe"
	taggedProbeStep      = "tagged:internal/probe:mytag"
)

// taggedProbeRun is the lines of a box's run of a package in two shards, TestOne and TestTwo in the first and TestThree
// in the second, then a tagged job selecting TestTagA and TestTagB, every test passing, and taggedLines the lines it
// replaces the tagged job's own with when given.
func taggedProbeRun(taggedLines ...string) string {
	event := func(action string, name string) string {
		return fmt.Sprintf(`{"Action":"%s","Package":"%s","Test":"%s"}`, action, taggedProbePackage, name)
	}
	end := func(action string) string {
		return fmt.Sprintf(`{"Action":"%s","Package":"%s","Elapsed":3}`, action, taggedProbePackage)
	}
	lines := []string{
		boxShardListingMarker + taggedProbePackage + " TestOne TestTwo TestThree",
		fmt.Sprintf("%s1 of 2 %s 4s TestOne TestTwo", boxShardMarker, taggedProbePackage),
		event("pass", "TestOne"), event("pass", "TestOne/a subtest"), event("pass", "TestTwo"), end("pass"),
		fmt.Sprintf("%s2 of 2 %s 5s TestThree", boxShardMarker, taggedProbePackage),
		event("pass", "TestThree"), end("pass"),
		boxStepMarker + "sharded:" + taggedProbePackage + " 5 beside",
	}
	if len(taggedLines) == 0 {
		lines = append(lines, boxTaggedMarker+"plain "+taggedProbeDirectory+" mytag TestTagA TestTagB",
			event("pass", "TestTagA"), event("pass", "TestTagA/a subtest"), event("pass", "TestTagB"), end("pass"))
	}
	lines = append(lines, taggedLines...)
	lines = append(lines, boxStepMarker+taggedProbeStep+" 2 beside")
	return boxMarker + "0123 on darwin/arm64\n" + strings.Join(lines, "\n") + "\n"
}

// A tagged job's tests are held against its own selection, as its marker says it, and never against the listing of the
// package's shards, and its test binary's end is never a shard's: the run reads as one package, passed once, with no
// gap. Each way the job fails to run its selection exactly once is a gap naming it.
func TestATaggedJobsTestsAreHeldToItsSelectionAndNotTheShardsListing(test *testing.T) {
	test.Parallel()
	event := func(action string, name string) string {
		return fmt.Sprintf(`{"Action":"%s","Package":"%s","Test":"%s"}`, action, taggedProbePackage, name)
	}
	end := func(action string) string {
		return fmt.Sprintf(`{"Action":"%s","Package":"%s","Elapsed":3}`, action, taggedProbePackage)
	}
	inJob := " in the tagged job " + taggedProbeStep
	marker := func(names string) string {
		return boxTaggedMarker + "plain " + taggedProbeDirectory + " mytag " + names
	}
	for _, row := range []struct {
		name  string
		lines []string
		// failedTests is the run's failing tests, and gaps its coverage gaps, in the order the verdict says them.
		failedTests []string
		gaps        []string
	}{
		{name: "every test of both runs once"},
		{name: "a tagged test missing", lines: []string{marker("TestTagA TestTagB"), event("pass", "TestTagA"),
			end("pass")}, gaps: []string{"TestTagB (internal/probe) ended 0 times" + inJob}},
		{name: "a tagged test ended twice", lines: []string{marker("TestTagA TestTagB"), event("pass", "TestTagA"),
			event("pass", "TestTagB"), event("pass", "TestTagA"), end("pass")},
			gaps: []string{"TestTagA (internal/probe) ended 2 times" + inJob}},
		{name: "a test that ended without being selected", lines: []string{marker("TestTagA"),
			event("pass", "TestTagA"), event("pass", "TestTagC"), end("pass")},
			gaps: []string{"TestTagC (internal/probe) ended" + inJob + ", which its selection doesn't hold"}},
		{name: "a name in both the listing and the selection", lines: []string{marker("TestTagA TestTwo"),
			event("pass", "TestTagA"), event("pass", "TestTwo"), end("pass")}, gaps: []string{
			"TestTwo (" + taggedProbePackage + ") is in its shards' listing and in the selection of the tagged job " +
				taggedProbeStep + ", so it would run twice"}},
		{name: "the tagged binary ending twice", lines: []string{marker("TestTagA"), event("pass", "TestTagA"),
			end("pass"), end("pass")},
			gaps: []string{"the tagged job " + taggedProbeStep + " ended its test binary 2 times"}},
		{name: "the tagged binary never ending", lines: []string{marker("TestTagA"), event("pass", "TestTagA")},
			gaps: []string{"the tagged job " + taggedProbeStep + " ended its test binary 0 times"}},
		{name: "a tagged job that selected no test", lines: []string{marker(""), end("pass")},
			gaps: []string{"the tagged job " + taggedProbeStep + " selected no test"}},
		// The package's one result stays right: a failing tagged test fails the package, which the red says first.
		{name: "a failing tagged test", lines: []string{marker("TestTagA"), event("fail", "TestTagA"), end("fail")},
			failedTests: []string{taggedProbePackage + " TestTagA"}},
	} {
		run := taggedProbeRun(row.lines...)
		verdict := readTestJson([]byte(run))
		verdict.box = "Sun2"
		if !slices.Equal(verdict.shardGaps, row.gaps) {
			test.Errorf("%s: the gaps read\n%q\nwant\n%q", row.name, verdict.shardGaps, row.gaps)
		}
		if !slices.Equal(verdict.failedTests, row.failedTests) {
			test.Errorf("%s: the failing tests read %v, want %v", row.name, verdict.failedTests, row.failedTests)
		}
		refusal := verdict.shardRefusal()
		switch {
		case len(row.failedTests) > 0:
			if refusal != "" || !slices.Equal(verdict.packagesFailed, []string{taggedProbePackage}) {
				test.Errorf("%s: read as refusal %q, packages %v failed", row.name, refusal, verdict.packagesFailed)
			}
		case len(row.gaps) > 0:
			if want := "Sun2's shards didn't run each listed test exactly once, so its verdict is none: " +
				strings.Join(row.gaps, "; "); refusal != want {
				test.Errorf("%s: the refusal reads\n%s\nwant\n%s", row.name, refusal, want)
			}
		default:
			if refusal != "" || verdict.packagesPassed != 1 ||
				!slices.Equal(verdict.packagesReported, []string{taggedProbePackage}) {
				test.Errorf("%s: read as refusal %q, %d passed, %v reported", row.name, refusal, verdict.packagesPassed,
					verdict.packagesReported)
			}
		}
	}
}

// A tagged job's marker is its own: it never opens with a shard's marker, and a tagged job under -race is said under
// -race, in its own step's name.
func TestATaggedJobsMarkerIsNeverAShardsAndNamesItsMode(test *testing.T) {
	test.Parallel()
	if strings.HasPrefix(boxTaggedMarker, boxShardMarker) || strings.HasPrefix(boxShardMarker, boxTaggedMarker) {
		test.Errorf("the tagged marker %q and the shard marker %q read as one another", boxTaggedMarker, boxShardMarker)
	}
	run := readTaggedMarker("race " + taggedProbeDirectory + " mytag TestTagA")
	if run == nil || run.step() != "race-"+taggedProbeStep || !slices.Equal(run.selected, []string{"TestTagA"}) {
		test.Errorf("a race marker read as %+v", run)
	}
	for _, line := range []string{"", "plain internal/probe", "sideways internal/probe mytag TestTagA"} {
		if readTaggedMarker(line) != nil {
			test.Errorf("the marker %q read, want none", line)
		}
	}
}

// taggedGo stands in for go for a gate that runs a sharded package beside its tagged jobs: go list names a directory's
// import path, a listing under a tag holds the names its -list regexp names and one without holds TestOne, TestTwo and
// TestThree, a run of some tests passes each, with a subtest, and its package, as a real test binary ends once, and a
// package named by directory is named by its import path.
const taggedGo = `#!/bin/bash
case "$1" in
env) [ "$2" = GOOS ] && echo darwin; [ "$2" = GOARCH ] && echo arm64; exit 0 ;;
mod) [ "$2" = verify ] && echo "all modules verified"; exit 0 ;;
list) for argument in "$@"; do case "$argument" in ./*) echo "example.com/module/${argument#./}" ;; esac; done; exit 0 ;;
esac
package=""; run=""; list=""; tags=""
shift
while [ "$#" -gt 0 ]; do
  case "$1" in
  -list) list="$2"; shift ;;
  -run) run="$2"; shift ;;
  -tags) tags="$2"; shift ;;
  -timeout) shift ;;
  -*) ;;
  ./...) package="example.com/module" ;;
  ./*) package="example.com/module/${1#./}" ;;
  *) package="$1" ;;
  esac
  shift
done
if [ -n "$list" ]; then
  if [ -n "$tags" ]; then printf '%s\n' $(printf '%s' "$list" | sed 's/^\^(//; s/)\$$//' | tr '|' ' ')
  else printf '%s\n' TestOne TestTwo TestThree; fi
  printf 'ok  \t%s\t0.1s\n' "$package"; exit 0
fi
if [ -n "$run" ]; then
  for name in $(printf '%s' "$run" | sed 's/^\^(//; s/)\$$//' | tr '|' ' '); do
    echo '{"Action":"pass","Package":"'"$package"'","Test":"'"$name"'/a subtest"}'
    echo '{"Action":"pass","Package":"'"$package"'","Test":"'"$name"'","Elapsed":0.1}'
  done
fi
echo '{"Action":"pass","Package":"'"$package"'","Elapsed":1}'
`

// The gate's own run of a sharded package with a tagged row reads as a clean verdict, in both modes: the tagged job
// prints its marker before its JSON, so the verdict reader holds its tests to the tests it selected and never counts
// its test binary's end as a shard's, and the tagged names stay out of the shards' listing.
func TestAShardedPackageWithATaggedRowReadsCleanThroughTheGate(test *testing.T) {
	test.Parallel()
	needs.Tool(test, "bash", "the gate is a bash script")
	needs.Tool(test, "sha256sum", "the gate digests the toolchain with it, as the boxes do")
	hold := func(_ string, bash *exec.Cmd) {
		replaced := strings.Replace(bash.Args[2], boxShardTableLine, "shardTable='"+taggedProbePackage+" 2'", 1)
		replaced = strings.Replace(replaced, "shift 5\n",
			"shift 5\ntaggedJobs='"+taggedProbeDirectory+" mytag ^(TestTagA|TestTagB)$ ^(TestTagA|TestTagB)$'\n", 1)
		bash.Args[2] = replaced
		bash.Args = append(bash.Args, taggedProbePackage)
	}
	commit, output, gateError := gateRunWithGo(test, taggedGo, "./"+taggedProbeDirectory, hold)
	if gateError != nil {
		test.Fatalf("the gate failed: %v\n%s", gateError, output)
	}
	for _, want := range []string{boxTaggedMarker + "plain " + taggedProbeDirectory + " mytag TestTagA TestTagB\n",
		boxTaggedMarker + "race " + taggedProbeDirectory + " mytag TestTagA TestTagB\n"} {
		if !strings.Contains(string(output), want) {
			test.Errorf("the gate said no %q:\n%s", want, output)
		}
	}
	verdict, unavailable := readBoxRun(output, gateError, "the box", commit, []string{"./" + taggedProbeDirectory})
	if unavailable != "" {
		test.Fatalf("the run read as no verdict: %s\n%s", unavailable, output)
	}
	if refusal := verdict.shardRefusal(); refusal != "" {
		test.Errorf("the run's shards read as a refusal: %s", refusal)
	}
	var exited *exec.ExitError
	if errors.As(gateError, &exited) {
		test.Errorf("the gate exited %d", exited.ExitCode())
	}
	for half, read := range map[string]*boxVerdict{"plain": &verdict, "race": verdict.race} {
		if read == nil || len(read.taggedRuns) != 1 || len(read.shardGaps) != 0 {
			test.Errorf("the %s half read %+v, want one tagged job and no gap", half, read)
		}
	}
}

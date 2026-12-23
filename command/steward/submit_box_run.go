package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/go_language/project"
)

// What a box runs for submit (submit_box.go), at the root of a tree of the merge, with no history: the module sums and
// go vet, cohere and the documentation check, one after another, and every test beside them. Each covers the whole
// merge, not what the change touches: the box holds the merge alone, and on its cores the whole takes minutes. They
// are the integrate job's own checks, through its own functions.
//
// Each check's verdict is a line opened by submitBoxMarker, which submit reads into the pull request's body, and so is
// each thing the box can't check, by name, so nothing it leaves out is left out silently.

// submitOnBoxFlag, first after submit, runs the checks on the tree in the working directory rather than asking for
// them, and submitOpenGatesFlag has the tests run with each tree test's gate open.
const (
	submitOnBoxFlag     = "--on-box"
	submitOpenGatesFlag = "--open-gates"
)

// submitBoxMarker opens each line of a box's run that submit reads.
const submitBoxMarker = "submit-box: "

// submitBoxNoVerdict is the exit of a run that judged nothing, since the box or the ask was wrong: never a red.
const submitBoxNoVerdict = 3

// submitBoxTestsMost is how long one test binary may run on a box.
const submitBoxTestsMost = "30m"

// submitBoxPassed is the last line of a run whose every check passed on merge.
func submitBoxPassed(merge string) string {
	return submitBoxMarker + "every check passed on " + merge
}

// submitBoxLeft is a test a box can't run, by its package and name, and why: the integrate job runs it.
type submitBoxLeft struct {
	directory string
	test      string
	why       string
}

// submitBoxLeftTests are the tests left out on a box.
var submitBoxLeftTests = []submitBoxLeft{
	{"internal/release/notices", "TestTheCommittedNoticesAreCurrent",
		"it reads the license of modules no build needs, which a box's module store doesn't hold"},
}

// submitOnBox runs every check on the working directory's tree, which must be the merge arguments names, and returns
// 0 when all pass, 1 when one fails and submitBoxNoVerdict when the tree isn't that merge.
func submitOnBox(arguments []string) int {
	if len(arguments) == 0 || len(arguments) > 2 || len(arguments) == 2 && arguments[1] != submitOpenGatesFlag {
		return submitBoxRefused("submit " + submitOnBoxFlag + " takes the merge and " + submitOpenGatesFlag)
	}
	merge := arguments[0]
	tree, directoryError := os.Getwd()
	if directoryError != nil {
		return submitBoxRefused(directoryError.Error())
	}
	held, headError := gitOutput(tree, "rev-parse", "HEAD")
	if headError != nil || held != merge {
		return submitBoxRefused(fmt.Sprintf("the tree is of %s and not of the merge %s (%v)", held, merge, headError))
	}
	covered, coveredError := submitBoxWorkspace(tree)
	if coveredError != nil {
		return submitBoxRefused(coveredError.Error())
	}
	environment := preflightOnlyGoEnvironment(os.Environ())
	testing := startSubmitBoxTests(tree, covered, environment, len(arguments) == 2)
	failed := false
	for _, check := range []submitCheck{
		{"the module sums and go vet of every package", func() (int, string) {
			return submitBoxVet(tree, merge, covered, environment)
		}},
		{"cohere on the whole merge", func() (int, string) {
			return submitBoxCohere(tree, environment)
		}},
		{"the documentation", func() (int, string) {
			code, _ := checkDocumentation(tree, func() []string { return environment }, nil)
			return code, ""
		}},
		{"every test, and what each reads", testing.end},
	} {
		started := time.Now()
		code, note := check.run()
		streams.Show(streams.Errors)
		verdict := "passed in " + submitSeconds(time.Since(started))
		if code != 0 {
			failed = true
			verdict = "failed, in its words above"
		}
		if note != "" {
			verdict += ", " + note
		}
		fmt.Fprintf(streams.Output, "%s%s: %s\n", submitBoxMarker, check.said, verdict)
		streams.Show(streams.Output)
	}
	if failed {
		return 1
	}
	for _, left := range submitBoxLeftTests {
		fmt.Fprintf(streams.Output, "%sleft to the integrate job: %s in %s, since %s\n", submitBoxMarker, left.test,
			left.directory, left.why)
	}
	fmt.Fprintln(streams.Output, submitBoxPassed(merge))
	return 0
}

// submitBoxRefused says why nothing was judged.
func submitBoxRefused(why string) int {
	fmt.Fprintf(streams.Output, "%sno verdict: %s\n", submitBoxMarker, why)
	return submitBoxNoVerdict
}

// submitBoxWorkspace is every module of tree's workspace outside a submodule.
func submitBoxWorkspace(tree string) (project.Workspace, error) {
	listing, listError := readTreeListing(tree, "HEAD")
	if listError != nil {
		return project.Workspace{}, listError
	}
	submodules := []string{}
	for entryPath, mode := range listing.modes {
		if mode == git_tree.ModeGitlink {
			submodules = append(submodules, entryPath)
		}
	}
	return preflightOnlyOwnedWorkspace(tree, submodules)
}

// submitBoxVet holds the module sums to what the build needs of them (preflightOnlySums) and vets every package.
func submitBoxVet(tree string, merge string, covered project.Workspace, environment []string) (int, string) {
	bounded, cancel := context.WithTimeout(context.Background(), preflightOnlyVetBound)
	defer cancel()
	_, unchecked, refusal, sumsError := preflightOnlySums(bounded, tree, preflightOnlyMerged{merge: merge}, tree,
		environment)
	if code := preflightOnlyRefused(refusal, sumsError); code != 0 {
		return code, ""
	}
	note := ""
	if unchecked != "" {
		note = "unchecked there: " + unchecked
	}
	return goVet(bounded, tree, covered.Patterns(), environment, nil), note
}

// submitBoxCohere builds cohere from tree and runs it over all of it, held to no finding, no type error and a passed
// verdict, but for the projects no engine on this machine reads (withoutMissingEngines). It names those and each gap:
// a Linux box has some a Mac doesn't, such as the standard library's cgo, and the integrate job judges them.
func submitBoxCohere(tree string, environment []string) (int, string) {
	directory, temporaryDirectoryError := os.MkdirTemp("", "steward-submit-")
	if temporaryDirectoryError != nil {
		fmt.Fprintf(streams.Errors, "steward: making a place to build cohere: %v\n", temporaryDirectoryError)
		return 1, ""
	}
	// Ignored: a temporary directory left behind costs a binary's worth of a disk the job's end clears.
	defer func() { _ = os.RemoveAll(directory) }()
	binary := filepath.Join(directory, "cohere")
	building := exec.Command("go", "build", "-o", binary, cohereSource)
	building.Dir, building.Env = tree, environment
	building.Stdout, building.Stderr = streams.Errors, streams.Errors
	if buildError := building.Run(); buildError != nil {
		fmt.Fprintf(streams.Errors, "steward: cohere did not build at the merge: %v\n", buildError)
		return 1, ""
	}
	var output bytes.Buffer
	checking := exec.Command(binary, gateCohereArguments...)
	checking.Dir, checking.Env = tree, withCohereSource(environment, tree)
	checking.Stdout, checking.Stderr = &output, streams.Errors
	// Ignored: a run exits 1 for a project this machine has no engine for, so the records decide, and a run that left
	// none is refused below.
	_ = checking.Run()
	judged, left := withoutMissingEngines(output.Bytes())
	problems := cohereProblemsJudging(judged, false)
	if len(problems) > 0 {
		fmt.Fprintf(streams.Errors, "steward: cohere on the merge did not read 0:\n  %s\n",
			strings.Join(problems, "\n  "))
		return 1, ""
	}
	notes := []string{}
	if len(left) > 0 {
		notes = append(notes, "no engine there for "+strings.Join(left, ", "))
	}
	if gaps := submitBoxGaps(judged); len(gaps) > 0 {
		notes = append(notes, "gaps there of "+strings.Join(gaps, ", "))
	}
	if len(notes) == 0 {
		return 0, ""
	}
	return 0, strings.Join(notes, " and ") + ", left to the integrate job"
}

// submitBoxGaps is the name of each gap output's summaries hold, once each, in order.
func submitBoxGaps(output []byte) []string {
	names := []string{}
	for line := range bytes.Lines(output) {
		var record cohereRecord
		if json.Unmarshal(line, &record) != nil || record.Kind != "summary" {
			continue
		}
		for _, gap := range namedGaps(record.Gaps) {
			if name, _, _ := strings.Cut(gap, "="); !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// withoutMissingEngines is a run's records without the summaries of projects whose engine doesn't run on this machine
// (gaps.engineUnavailable), and those projects' names. Such a summary's error opens with the gap's own reason, and one
// that says anything else against its project is kept.
func withoutMissingEngines(output []byte) ([]byte, []string) {
	kept := []byte{}
	left := []string{}
	for line := range bytes.Lines(output) {
		var record cohereRecord
		var unavailable struct{ Reason string }
		if json.Unmarshal(line, &record) == nil && record.Kind == "summary" && record.Findings == 0 &&
			record.TypeErrors == 0 && json.Unmarshal(record.Gaps["engineUnavailable"], &unavailable) == nil &&
			unavailable.Reason != "" && (record.Error == "" || strings.HasPrefix(record.Error, unavailable.Reason)) {
			left = append(left, record.Label)
			continue
		}
		kept = append(kept, line...)
	}
	return kept, left
}

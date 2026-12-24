package main

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/testing/tagged_tests"
)

// submit's Mac: beside the box (submit_box.go), one job on a house Mac runs the tests of the packages a change touches
// (#b5kq158). The box is Intel Linux, and every landing runs on an arm64 Mac in a sandbox, so a test that names a
// system and not its processor, or clones a folder, passes on the box and is red 7 to 40 minutes into a landing, on the
// one Mac that merges: #1771 and #1772, both on Dec 24. What the Mac runs is submit_mac_run.go.
//
// A Mac is asked right after the box, at the same merge, and written down beside it. Its red refuses as the box's does,
// at once, even while the box still runs. It never holds a pull request: there are few of them, so one still in line
// once the box is green, or that ended with no verdict, is said in the output and the pull request's body, and the pull
// request opens. One that has started is waited for, since its ceiling bounds it and its ending wakes the author.

// submitMacPlace is where a Mac's job runs. Loom keeps the Macs that merge for that alone, so none of them is asked.
// The ceiling is short, since an author waits for a job that has started.
var submitMacPlace = submitLoomPlace{kind: "mac-proof", more: []string{"--ceiling", "20m"}}

// submitMacModules is the set of modules installed on our Macs.
const submitMacModules = "/opt/loom-tools/gomod-cohere"

// submitMacOpening is the shell a Mac's job opens with: the pinned Go and node the integrate job's tests run on, the
// installed modules, and a Go cache of the job's own. The temporary folder is named by its real path, since macOS's is
// reached through a link. steward is built and then run, as submitBoxOpening says why.
const submitMacOpening = `export PATH="` + macBoxGoroot + `/bin:` + macBoxNode + `/bin:` + sharedBoxSystemPath +
	`" GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off GOFLAGS= GOMODCACHE=` + submitMacModules + ` ` + heldTokenVariable +
	`=` + heldTokenValue + `; scratch="$(cd "${TMPDIR:-/tmp}" && pwd -P)/submit" && mkdir -p "$scratch" && ` +
	`export TMPDIR="$scratch" GOCACHE="$scratch/gocache" && go version && [ -d "$GOMODCACHE" ] || { echo "` +
	submitBoxMarker + `the Mac lacks what a proof opens with"; exit 3; }; go build -buildvcs=false ` +
	`-o "$TMPDIR/steward" ./command/steward || exit 1; "$TMPDIR/steward" submit ` + submitOnMacFlag

// submitMacRecord is the Mac's half of a head's record: the job, the packages it was asked to test, and why there is no
// job when there is none. A record from before a Mac was asked has none of them.
type submitMacRecord struct {
	Job      string   `json:"job,omitempty"`
	Packages []string `json:"packages,omitempty"`
	Why      string   `json:"why,omitempty"`
}

// submitMacAnswer is how a Mac's job stands. submitBoxAsked is one still in line, and submitBoxUnavailable one that
// gave no verdict, or none at all, why saying which.
type submitMacAnswer struct {
	submitMacRecord
	state submitBoxState
	said  []string
	why   string
}

// submitMacPackages are the folders of the packages whose tests a Mac runs for changed, at worktree's head, sorted: a
// Go file's own, and for any other file the nearest folder above it that holds Go, since a package's tests read its
// fixtures and what it embeds. The root's package is asked for by its own Go files alone, or a changelog would ask for
// it. A folder the change deleted, one whose tests no Mac compiles, and one in no module of ours are left out.
func submitMacPackages(worktree string, changed []string) ([]string, error) {
	listing, listError := readTreeListing(worktree, "HEAD")
	if listError != nil {
		return nil, listError
	}
	// goFiles are the Go files of each folder but a fixture's, which go reads no package from.
	goFiles := map[string][]string{}
	for file := range listing.modes {
		if strings.HasSuffix(file, ".go") && !slices.Contains(strings.Split(file, "/"), "testdata") {
			goFiles[path.Dir(file)] = append(goFiles[path.Dir(file)], file)
		}
	}
	folders := []string{}
	for _, file := range changed {
		// Everything below a testdata folder is the package's above it.
		outer, _, isFixture := strings.Cut("/"+file, "/testdata/")
		folder := path.Dir(file)
		if isFixture {
			folder = path.Clean("." + outer)
		}
		if isFixture || !strings.HasSuffix(file, ".go") {
			for folder != "." && goFiles[folder] == nil {
				folder = path.Dir(folder)
			}
			if folder == "." {
				continue
			}
		}
		if goFiles[folder] != nil && !slices.Contains(folders, folder) {
			folders = append(folders, folder)
		}
	}
	covered, coveredError := submitBoxWorkspace(worktree)
	if coveredError != nil {
		return nil, coveredError
	}
	ours := map[string]bool{}
	for _, module := range covered.Modules {
		ours[module.Directory] = true
	}
	packages := []string{}
	for _, folder := range folders {
		module := folder
		for module != "." && listing.objects[path.Join(module, "go.mod")] == "" {
			module = path.Dir(module)
		}
		tests := slices.DeleteFunc(goFiles[folder], func(file string) bool {
			return !strings.HasSuffix(file, "_test.go")
		})
		system, architecture, _ := strings.Cut(macBoxPlatform, "/")
		unbuilt, unbuiltError := tagged_tests.Unbuilt(worktree, tests, tagged_tests.Rows, system, architecture)
		if unbuiltError != nil {
			return nil, unbuiltError
		}
		if ours[module] && len(unbuilt) < len(tests) {
			packages = append(packages, folder)
		}
	}
	slices.Sort(packages)
	return packages, nil
}

// submitMacAsk asks a Mac to test packages of merged for task, and returns what is written down of it.
func submitMacAsk(loom submitLoom, merged preflightOnlyMerged, task string, packages []string) submitMacRecord {
	if len(packages) == 0 {
		return submitMacRecord{Why: "the change touches no package with tests a Mac runs"}
	}
	job, askError := loom.ask(submitMacPlace, submitMacOpening+" "+merged.merge+" "+strings.Join(packages, " "), task,
		merged.merge, "submit's tests on a Mac of "+shortCommit(merged.head)+" merged with main at "+
			shortCommit(merged.onto))
	if askError != nil {
		return submitMacRecord{Packages: packages, Why: "Loom didn't take the job: " + askError.Error()}
	}
	return submitMacRecord{Job: job, Packages: packages}
}

// submitMacRead reads how the Mac's job of record stands.
func submitMacRead(loom submitLoom, record submitBoxRecord) (submitMacAnswer, error) {
	answer := submitMacAnswer{submitMacRecord: record.Mac, state: submitBoxUnavailable, why: record.Mac.Why}
	if record.Mac.Job == "" {
		if answer.why == "" {
			answer.why = "none was asked for this head"
		}
		return answer, nil
	}
	job, readError := loom.read(record.Mac.Job)
	if readError != nil {
		return answer, fmt.Errorf("%s was asked for this head, and reading it failed: %w", record.Mac.Job, readError)
	}
	switch job.State {
	case "Queued":
		answer.state, answer.why = submitBoxAsked, record.Mac.Job+" is still in line for one"
		return answer, nil
	case "Ended":
	default:
		answer.state = submitBoxRunning
		return answer, nil
	}
	// steward's own exits are 0, 1 and submitBoxNoVerdict. Any other is a job stopped from outside, at its ceiling say,
	// which Loom gives an exit too, and which says nothing against the change.
	if job.Outcome != "Exit" || job.Exit == nil || *job.Exit > 1 && *job.Exit != submitBoxNoVerdict {
		answer.why = record.Mac.Job + " ended with no verdict"
		if job.OutcomeWhy != "" {
			answer.why += ": " + job.OutcomeWhy
		}
		return answer, nil
	}
	state, said, readError := submitLoomVerdict(loom, record.Mac.Job, *job.Exit, record.Merge)
	answer.state, answer.said = state, said
	if state == submitBoxUnavailable {
		answer.why = record.Mac.Job + " couldn't run them: " + strings.Join(said, " ")
	}
	return answer, readError
}

// submitMacAsked says what record asked of a Mac, or why it asked nothing.
func submitMacAsked(record submitMacRecord) string {
	if record.Job == "" {
		return "No Mac runs a test of it: " + record.Why
	}
	return record.Job + " runs the tests of " + strings.Join(record.Packages, ", ") + " on a Mac"
}

// submitMacLines are what the pull request says of the Mac: each thing it said on a green, and otherwise that no Mac
// ran the tests, by their packages' names.
func submitMacLines(answer submitMacAnswer) []string {
	if answer.state == submitBoxGreen {
		lines := []string{}
		for _, said := range answer.said {
			lines = append(lines, "on a Mac, by "+answer.Job+", "+said)
		}
		return lines
	}
	if len(answer.Packages) == 0 {
		return []string{"no Mac ran a test of this: " + answer.why}
	}
	return []string{"**no Mac ran the tests of " + strings.Join(answer.Packages, ", ") + "**, which the integrate " +
		"job runs on one: " + answer.why}
}

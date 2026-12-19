package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/tagged_tests"
	"github.com/system-inc/steward-go/source/gotest"
)

// plantedTaggedTree is a module root holding the driver's directory with the test files given, for a test of how
// steward turns the tagged table into jobs without reading the repository.
func plantedTaggedTree(test *testing.T, files map[string]string) string {
	test.Helper()
	root := test.TempDir()
	directory := filepath.Join(root, "internal", "driver")
	if makeError := os.MkdirAll(directory, 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	for name, source := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(source), 0o644); writeError != nil {
			test.Fatal(writeError)
		}
	}
	return root
}

// plantedTestFile is a _test.go source built with the constraint (none when empty) holding the Test functions named.
func plantedTestFile(constraint string, names ...string) string {
	source := ""
	if constraint != "" {
		source = "//go:build " + constraint + "\n\n"
	}
	source += "package driver\n\nimport \"testing\"\n"
	for _, name := range names {
		source += "\nfunc " + name + "(t *testing.T) {}\n"
	}
	return source
}

// The library road holds the driver's tagged jobs: a plain one and a -race one, each with the tag in its `GOFLAGS`
// and the run the table gives that job, the -race one run under -race, unsharded, and named as the script's steps are.
func TestTheLibraryPlanHoldsTheTaggedJobs(test *testing.T) {
	test.Parallel()
	tree := plantedTaggedTree(test, map[string]string{
		"rules_test.go": plantedTestFile("cohere_rules", "TestARule", "TestAnotherRule"),
		"plain_test.go": plantedTestFile("", "TestPlain"),
	})
	const importPath = "example.com/module/internal/driver"
	const goFlags = "-mod=mod -p=2"
	_, jobs, jobsError := testsPlanJobs(testsPlanInputs{
		packages:        []string{importPath},
		races:           []string{"./internal/driver"},
		raceImportPaths: map[string]string{"./internal/driver": importPath},
		tree:            tree,
	}, goFlags)
	if jobsError != nil {
		test.Fatal(jobsError)
	}
	driver := tagged_tests.Rows[0]
	for _, want := range []struct {
		name string
		race bool
	}{{tagged_tests.JobStep(driver), false}, {tagged_tests.RaceJobStep(driver), true}} {
		index := slices.IndexFunc(jobs, func(job gotest.TestJob) bool { return job.Name == want.name })
		if index < 0 {
			test.Errorf("the plan holds no job named %s: %v", want.name, jobs)
			continue
		}
		job := jobs[index]
		run, runError := tagged_tests.Run(tree, driver, want.race)
		if runError != nil {
			test.Fatal(runError)
		}
		if job.Variables["GOFLAGS"] != goFlags+" -tags=cohere_rules" ||
			len(job.Flags) != 0 ||
			job.Run != run ||
			job.Race != want.race ||
			!job.Unsharded ||
			!slices.Equal(job.Packages, []string{importPath}) {
			test.Errorf(
				"%s is %+v, want GOFLAGS carrying the tag, the run %q, race %t, unsharded, on %s",
				want.name,
				job,
				run,
				want.race,
				importPath,
			)
		}
	}
}

// A row whose tag selects no test is refused in words naming the row on both roads, the script's line and the library's
// jobs, never dropped: a job that selects nothing passes.
func TestARowWhoseTagSelectsNoTestIsRefusedOnBothRoads(test *testing.T) {
	test.Parallel()
	tree := plantedTaggedTree(test, map[string]string{"plain_test.go": plantedTestFile("", "TestPlain")})
	_, lineError := taggedJobsLine(tree)
	_, jobsError := taggedPlanJobs(testsPlanInputs{
		packages: []string{"example.com/module/internal/driver"},
		tree:     tree,
	}, "")
	for road, refusal := range map[string]error{"the script's line": lineError, "the library's jobs": jobsError} {
		if refusal == nil ||
			!strings.Contains(refusal.Error(), "internal/driver") ||
			!strings.Contains(refusal.Error(), "cohere_rules") ||
			!strings.Contains(refusal.Error(), "selects no test") {
			test.Errorf("%s: %v, want a refusal naming the row internal/driver and its tag", road, refusal)
		}
	}
}

// Each row's race flag says whether the package's -race entry runs it whole, which is what the gate's scripts need to
// start the row's -race job: they skip a race token with a run, so a row beside a narrowed entry would never run its
// tagged -race job, and a row marked Race with no whole entry would say a job that never starts.
func TestEveryTaggedRowsRaceJobMatchesTheRaceList(test *testing.T) {
	test.Parallel()
	for _, row := range tagged_tests.Rows {
		whole, narrowed := false, false
		for _, entry := range raceGated {
			if entry.directory == row.Directory {
				whole, narrowed = entry.keptRun() == "", entry.keptRun() != ""
			}
		}
		if narrowed {
			test.Errorf("%s has a tagged row and a -race entry that names a run or a kept list, which the gate's "+
				"scripts skip a token of for its job: the row's -race job would never start", row.Directory)
		}
		if row.Race != whole {
			test.Errorf("%s: the row says Race %t, and the whole-package -race entry is %t", row.Directory, row.Race,
				whole)
		}
	}
}

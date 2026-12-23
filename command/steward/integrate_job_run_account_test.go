//go:build unix

package main

import (
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/testing/own_go_cache"
	"github.com/system-inc/steward-go/source/report"
)

// The account the Square rows (#ged8ew1), parsed from a fixture run's log: every step's start, and its seconds and the
// job's total under the marker, which Loom's job page builds its timeline from (JobSteps.ts), the runner's declared Go
// cache's layer before and after with the entries it gained, read from the entry count and said so, the packages that
// ran and replayed `(cached)` for the plain run and the -race run, and the free space and integrate path size before
// and after, each disk line with its own seconds.
func TestAnIntegrateJobsAccountLinesParse(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.reply("tests.cached", "example.com/fixture/alpha")
	layer := test.TempDir()
	writeFixtureFile(test, filepath.Join(layer, "kept-entry"), "entry\n")
	fixture.reply("tests.grows", filepath.Join(layer, "new-entry"))
	ran := fixture.integrateJob(fixture.merged(), append(own_go_cache.Environment(nil, layer),
		"GOCACHEPROG=loom-job-runner gocacheprog shared layer")...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	said := map[string]string{}
	marked := map[string]string{}
	for _, line := range strings.Split(ran.errors, "\n") {
		for opening, lines := range map[string]map[string]string{integrateJobAccount: said,
			integrateJobMarker: marked} {
			if rest, found := strings.CutPrefix(line, opening); found {
				fields := strings.Fields(rest)
				if len(fields) >= 2 {
					lines[fields[0]+" "+fields[1]] = rest
				}
			}
		}
	}
	for _, step := range []string{"preflight", "copy", "build", "measure", "tests", "vet", "linux-types", "rule-cpu",
		"isolation", "documentation", "self-check", "swift-tests"} {
		if said["start "+step] != "start "+step {
			test.Errorf("the account's %s step starts %q", step, said["start "+step])
		}
	}
	seconds := regexp.MustCompile(`^step [a-z-]+ [0-9]+\.[0-9]s$`)
	for _, step := range []string{"preflight", "copy", "build", "measure", "tests", "vet", "linux-types", "rule-cpu",
		"isolation", "documentation", "self-check", "swift-tests", "total"} {
		if !seconds.MatchString(marked["step "+step]) {
			test.Errorf("the marker's %s step reads %q", step, marked["step "+step])
		}
	}
	for _, ended := range fixture.readReport(ran).Objects {
		if step, isStep := ended.Object.(report.StepEnded); isStep && (step.Outcome != report.StepPassed ||
			step.Seconds < 0) {
			test.Errorf("the report's %s step ended %s in %v seconds", step.Name, step.Outcome, step.Seconds)
		}
	}
	for key, want := range map[string]*regexp.Regexp{
		"build cache": regexp.MustCompile(`^build cache gained 1 entries: compiled against cached is read from the ` +
			`entry count`),
		"packages tests":  regexp.MustCompile(`^packages tests 2 ran, 1 replayed \(cached\)$`),
		"packages -race":  regexp.MustCompile(`^packages -race (none run|[0-9]+ ran, 0 replayed \(cached\))$`),
		"disk before":     regexp.MustCompile(`^disk before integrate path [0-9]+ KiB, .* \(du -sk, [0-9.]+s\)$`),
		"disk after":      regexp.MustCompile(`^disk after integrate path [0-9]+ KiB, .* \(du -sk, [0-9.]+s\)$`),
		"measure skipped": nil,
	} {
		if want == nil {
			if said[key] != "" {
				test.Errorf("a measured job says %q", said[key])
			}
			continue
		}
		if !want.MatchString(said[key]) {
			test.Errorf("the account's %q line reads %q, want %s", key, said[key], want)
		}
	}
	for _, want := range []*regexp.Regexp{
		regexp.MustCompile(`(?m)^` + integrateJobAccount +
			`build cache before [0-9]+ KiB, 1 entries \(du -sk and a count, `),
		regexp.MustCompile(`(?m)^` + integrateJobAccount +
			`build cache after [0-9]+ KiB, 2 entries \(du -sk and a count, `),
		regexp.MustCompile(`(?m)^` + integrateJobAccount + `disk before free [0-9]+ KiB \(df -k, [0-9.]+s\)$`),
		regexp.MustCompile(`(?m)^` + integrateJobAccount + `disk after free [0-9]+ KiB \(df -k, [0-9.]+s\)$`),
	} {
		if !want.MatchString(ran.errors) {
			test.Errorf("the account doesn't match %s:\n%s", want, ran.errors)
		}
	}
}

// On the runner's declared Go cache (#e94a6r4), with no kept one, the account says it was the runner's, its layer and
// its program, and the layer's size before and after with the entries it gained, never the empty per-job sentence:
// J-k20kexn's fill ran on the runner's cache and its account said the cache was empty and removed. A runner that also
// names the layer as its shared cache, which no runner should, still has its tests run on the program's layer by the
// gate script, so the account says that too, never the shared cache (the Go Square's should on #ntrewm3).
func TestAnIntegrateJobsAccountNamesTheRunnersCache(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	layer := test.TempDir()
	writeFixtureFile(test, filepath.Join(layer, "kept-entry"), "entry\n")
	fixture.reply("tests.grows", filepath.Join(layer, "new-entry"))
	program := "loom-job-runner gocacheprog shared layer"
	ran := fixture.integrateJob(fixture.merged(), append(own_go_cache.Environment(nil, layer),
		"GOCACHEPROG="+program, runnerSharedCacheVariable+"="+layer)...)
	if ran.exit != 0 {
		test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
	}
	for _, want := range []string{
		integrateJobAccount + "build cache the runner's declared Go cache, its layer " + layer + " and its program " +
			program + "\n",
		integrateJobAccount + "build cache gained 1 entries",
	} {
		if !strings.Contains(ran.errors, want) {
			test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
		}
	}
	if strings.Contains(ran.errors, "an empty per-job cache") {
		test.Errorf("the account on the runner's cache says the empty per-job one:\n%s", ran.errors)
	}
	if strings.Contains(ran.errors, "the runner's shared Go cache") {
		test.Errorf("the account on the program's layer says the shared cache:\n%s", ran.errors)
	}
}

// The account's test environment lines are the run's boxEnvironmentMarker lines without the marker, in order, and no
// other line of the run, a test's own output among them (#ntrewm3).
func TestTheTestEnvironmentIsTheRunsEnvironmentLines(test *testing.T) {
	test.Parallel()
	output := []byte(boxMarker + "abc on darwin/arm64\n" +
		boxEnvironmentMarker + "HOME /var/lib/loomjob/integrate/home\n" +
		`{"Action":"output","Output":"` + boxEnvironmentMarker + `PLANTED sha256 000000000000\n"}` + "\n" +
		boxEnvironmentMarker + "LOOM_JOB_ID sha256 4f2a9c81d0e3\n")
	want := []string{"HOME /var/lib/loomjob/integrate/home", "LOOM_JOB_ID sha256 4f2a9c81d0e3"}
	if got := testEnvironment(output); !slices.Equal(got, want) {
		test.Errorf("the test environment reads %q, want %q", got, want)
	}
}

// On the one Go cache the runner shares across every integrate job (#ntrewm3), `GOCACHE` with no program and the same
// path in runnerSharedCacheVariable, the account names it and says its size as the runner's trim at the start read it,
// found, after the trim and the entries removed, and never walks the folder itself, so no before and after line. A
// walk the runner stopped at its bound sets none of the three, and the account says the size wasn't read.
func TestAnIntegrateJobsAccountNamesTheSharedCache(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name     string
		figures  []string
		wantSize string
		// verdictCache serves the folder through the runner's verdict-cache program (#dbtrzt6), which the account
		// names on a line of its own.
		verdictCache bool
	}{
		{"its size read", []string{runnerSharedCacheBytesBeforeVariable + "=549755813888",
			runnerSharedCacheBytesVariable + "=412316860416", runnerSharedCacheRemovedVariable + "=81234"},
			"549755813888 bytes found, 412316860416 bytes after the runner's trim, 81234 entries removed", false},
		{"its walk stopped at its bound", nil,
			"not read: the runner's trim set " + runnerSharedCacheBytesBeforeVariable + `=""`, false},
		{"through the verdict-cache program", nil,
			"not read: the runner's trim set " + runnerSharedCacheBytesBeforeVariable + `=""`, true},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			shared := test.TempDir()
			writeFixtureFile(test, filepath.Join(shared, "kept-entry"), "entry\n")
			environment := append(own_go_cache.Environment(nil, shared), runnerSharedCacheVariable+"="+shared)
			program := "/usr/local/sbin/loom-job-runner verdict-cache - --owned " + shared + " /notes"
			if row.verdictCache {
				environment = append(environment, "GOCACHEPROG="+program)
			}
			ran := fixture.integrateJob(fixture.merged(), append(environment, row.figures...)...)
			if ran.exit != 0 {
				test.Fatalf("the integrate job exited %d:\n%s", ran.exit, ran.errors)
			}
			for _, want := range []string{
				integrateJobAccount + "build cache the runner's shared Go cache, " + shared + ", read and written in " +
					"place by every integrate job\n",
				integrateJobAccount + "build cache at start " + row.wantSize,
				"the runner's shared Go cache",
			} {
				if !strings.Contains(ran.errors, want) {
					test.Errorf("the account doesn't say %q:\n%s", want, ran.errors)
				}
			}
			for _, refused := range []string{"an empty per-job cache", "build cache before ", "build cache gained "} {
				if strings.Contains(ran.errors, refused) {
					test.Errorf("the account on the shared cache says %q:\n%s", refused, ran.errors)
				}
			}
			programSaid := integrateJobAccount + "build cache program the runner's verdict-cache program, " + program
			if said := strings.Contains(ran.errors, programSaid); said != row.verdictCache {
				test.Errorf("the account says %q %v, want %v:\n%s", programSaid, said, row.verdictCache, ran.errors)
			}
		})
	}
}

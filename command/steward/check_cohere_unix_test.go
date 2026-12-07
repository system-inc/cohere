//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/release/dispatch"
	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// Unix alone: the stand-in cohere is a shell script, and capturedErrors is declared in a unix-only file.

// checkCohere refuses with exit 1 when the records of the cohere it runs hold a finding, saying the tree did not read 0
// and naming the finding, so the integrate job's last check fails the landing rather than reading the problems and
// passing. cohereProblems alone reads the records; this holds the check to what it does with them.
// Not parallel: it sets gateCohereVariable with test.Setenv, and the check writes the package-wide streams.
func TestCheckCohereRefusesARunWhoseRecordsHoldAFinding(test *testing.T) {
	cohere := filepath.Join(test.TempDir(), "cohere")
	if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\n"+
		"printf '%s\\n' '{\"kind\":\"finding\",\"path\":\"/repo/a.go\",\"line\":3,\"column\":7,"+
		"\"rule\":\"cohere-go/consistency-no-long-line\",\"message\":\"This line is 121 columns\"}'\n"+
		"printf '%s\\n' '{\"kind\":\"summary\",\"label\":\".\",\"verdict\":\"fail\",\"findings\":1,"+
		"\"typeErrors\":0,\"gaps\":{}}'\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(gateCohereVariable, cohere)
	environment := func() []string { return []string{} }
	code, checked := 0, false
	said := capturedErrors(func() {
		code, checked, _ = checkCohere(test.TempDir(), gateCohereArguments, environment, environment, nil)
	})
	if code != 1 || !checked {
		test.Errorf("a run with a finding ended exit %d, checked %t, want exit 1 and checked:\n%s", code, checked, said)
	}
	for _, want := range []string{"cohere on the tree being landed did not read 0, so nothing landed",
		"/repo/a.go:3:7 cohere-go/consistency-no-long-line This line is 121 columns"} {
		if !strings.Contains(said, want) {
			test.Errorf("the refusal lacks %q:\n%s", want, said)
		}
	}
}

// checkCohere says each project's account of its run on a run that passes, so a self-check that spent its time says
// where (#gert6s0). cohereAccount alone makes the lines; this holds the check to printing them. The summary is the
// Swift project's of cohere's own tree on its first run in a fresh worktree, trimmed to the fields the account reads.
// Not parallel: it sets gateCohereVariable with test.Setenv, and the check writes the package-wide streams.
func TestCheckCohereSaysEachProjectsAccount(test *testing.T) {
	cohere := filepath.Join(test.TempDir(), "cohere")
	if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\n"+
		"printf '%s\\n' '{\"kind\":\"summary\",\"schemaVersion\":1,\"label\":\"swift_language\","+
		"\"language\":\"Swift\",\"verdict\":\"pass\",\"seconds\":35.276590209,"+
		"\"cache\":{\"replayed\":false,\"filesReplayed\":0,\"off\":false,"+
		"\"missReason\":\"no run is on record for these arguments\"},\"typeErrors\":0,\"findings\":0,"+
		"\"filesInScope\":279,\"checked\":279,\"cached\":0,\"gaps\":{}}'\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(gateCohereVariable, cohere)
	environment := func() []string { return []string{} }
	code, checked := 0, false
	said := capturedErrors(func() {
		code, checked, _ = checkCohere(test.TempDir(), gateCohereArguments, environment, environment, nil)
	})
	if code != 0 || !checked {
		test.Errorf("a clean run ended exit %d, checked %t, want exit 0 and checked:\n%s", code, checked, said)
	}
	want := "steward: self-check swift_language 279 checked, 0 cached, 0 findings, 35.3s; not replayed whole: " +
		"no run is on record for these arguments\n"
	if !strings.Contains(said, want) {
		test.Errorf("the self-check lacks %q:\n%s", want, said)
	}
}

// checkCohere times the build of cohere and cohere's own run apart, for the report's build and selfCheck's wall, and
// hands back the records its cohere printed: its go, a stand-in first on the path, builds a cohere that prints a clean
// summary. The build and the run each take half a second, and the two together are no more than checkCohere took, so
// a build counted inside the wall as well, a share of Verify said twice, is red (the Go Square's should on #377). A
// stand-in cohere, built by nothing, leaves the build untimed.
// Not parallel: it sets the path and gateCohereVariable with test.Setenv, and the check writes the package-wide
// streams.
func TestCheckCohereTimesItsBuildApartFromItsRun(test *testing.T) {
	tools := test.TempDir()
	built := filepath.Join(test.TempDir(), "cohere")
	if writeError := executable_testing.WriteFile(built, []byte("#!/bin/sh\nsleep 0.5\necho '"+
		`{"kind":"summary","label":".","language":"Go","verdict":"pass","seconds":0.2,"findings":0,"typeErrors":0,`+
		`"gaps":{}}'`+"\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	// go builds by copying that cohere to where it was asked to write one, past the share's -p (goShareArguments).
	if writeError := executable_testing.WriteFile(filepath.Join(tools, "go"), []byte("#!/bin/sh\n"+
		"[ \"$1\" = build ] || exit 1\nshift\ncase \"$1\" in -p=*) shift ;; esac\n"+
		"[ \"$1\" = -o ] || exit 1\nsleep 0.5\ncp "+shellQuoted(built)+" \"$2\"\n"),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv("PATH", tools+string(filepath.ListSeparator)+os.Getenv("PATH"))
	test.Setenv(gateCohereVariable, "")
	worktree := test.TempDir()
	if makeError := os.MkdirAll(filepath.Join(worktree, cohereSource), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	environment := func() []string { return os.Environ() }
	code, checked, ran := 0, false, cohereRan{}
	started := time.Now()
	said := capturedErrors(func() {
		code, checked, ran = checkCohere(worktree, gateCohereArguments, environment, environment, nil)
	})
	took := time.Since(started)
	if code != 0 || !checked || ran.build == nil || ran.wall == nil ||
		!strings.Contains(string(ran.records), `"seconds":0.2`) {
		test.Errorf("a built cohere's clean run ended exit %d, checked %t, build %v, wall %v, records %q:\n%s", code,
			checked, ran.build, ran.wall, ran.records, said)
	} else if *ran.build < 500*time.Millisecond || *ran.wall < 500*time.Millisecond || *ran.build+*ran.wall > took {
		test.Errorf("the build took %v and the run %v, of a check that took %v: want each half a second or more, and "+
			"the two no more than the check, each timed apart", *ran.build, *ran.wall, took)
	}
	test.Setenv(gateCohereVariable, filepath.Join(worktree, "nothing"))
	capturedErrors(func() { _, _, ran = checkCohere(worktree, gateCohereArguments, environment, environment, nil) })
	if ran.build != nil {
		test.Errorf("a stand-in cohere's run timed a build of %v, want none", *ran.build)
	}
}

// The self-check's cohere is built into a temporary folder, outside the tree it judges, and a development cohere finds
// the sources its Swift run builds from only beside its binary or where COHERE_SOURCE names them (#9hhrwed). So the
// check names the tree: the stand-in reads the variable as cohere does, failing as cohere's Swift run fails without
// it, and passing only when it names this tree's absolute root. An inherited value naming another tree is replaced.
// Not parallel: it sets gateCohereVariable with test.Setenv, and the check writes the package-wide streams.
func TestTheSelfChecksCohereIsToldTheTreeItBuildsFrom(test *testing.T) {
	worktree, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	cohere := filepath.Join(test.TempDir(), "cohere")
	if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\n"+
		"if [ \"$COHERE_SOURCE\" = \""+worktree+"\" ]; then\n"+
		"  printf '%s\\n' '{\"kind\":\"summary\",\"label\":\"swift_language\",\"verdict\":\"pass\",\"findings\":0,"+
		"\"typeErrors\":0,\"gaps\":{}}'\n"+
		"else\n"+
		"  printf '%s\\n' '{\"kind\":\"summary\",\"label\":\"swift_language\",\"verdict\":\"fail\",\"findings\":0,"+
		"\"typeErrors\":0,\"gaps\":{},\"error\":\"cohere-swift is built from a cohere checkout: no cohere checkout "+
		"holds this cohere\"}'\n"+
		"  exit 1\n"+
		"fi\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(gateCohereVariable, cohere)
	for _, inherited := range [][]string{{}, {"COHERE_SOURCE=/somewhere/else"}} {
		environment := func() []string { return inherited }
		code, checked := 0, false
		said := capturedErrors(func() {
			code, checked, _ = checkCohere(worktree, gateCohereArguments, environment, environment, nil)
		})
		if code != 0 || !checked {
			test.Errorf("with %q inherited, the self-check ended exit %d, checked %t, want exit 0, the tree named:\n%s",
				inherited, code, checked, said)
		}
	}
}

// submit's cohere is built into a temporary folder too, outside the tree it judges, so it is told the tree as the
// self-check's is (TestTheSelfChecksCohereIsToldTheTreeItBuildsFrom): the stand-in passes only when `COHERE_SOURCE`
// names this tree's absolute root, whether the variable was unset or named another tree. The change touches a Go file,
// so cohere really runs, and it reads 0 with no note of anything left to the job. A held token stands in for the pool,
// so the run takes no token and inherits the test's own environment.
// Not parallel: it sets gateCohereVariable, the held token and `COHERE_SOURCE` with test.Setenv, and the check writes
// the package-wide streams.
func TestSubmitsCohereIsToldTheTreeItBuildsFrom(test *testing.T) {
	worktree, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	writeFixtureFile(test, filepath.Join(worktree, "alpha", "alpha.go"), "package alpha\n")
	cohere := filepath.Join(test.TempDir(), "cohere")
	if writeError := executable_testing.WriteFile(cohere, []byte("#!/bin/sh\n"+
		"if [ \"$COHERE_SOURCE\" = \""+worktree+"\" ]; then\n"+
		"  printf '%s\\n' '{\"kind\":\"summary\",\"label\":\"swift_language\",\"verdict\":\"pass\",\"findings\":0,"+
		"\"typeErrors\":0,\"gaps\":{}}'\n"+
		"else\n"+
		"  printf '%s\\n' '{\"kind\":\"summary\",\"label\":\"swift_language\",\"verdict\":\"fail\",\"findings\":0,"+
		"\"typeErrors\":0,\"gaps\":{},\"error\":\"cohere-swift is built from a cohere checkout: no cohere checkout "+
		"holds this cohere\"}'\n"+
		"  exit 1\n"+
		"fi\n"), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	test.Setenv(gateCohereVariable, cohere)
	test.Setenv(heldTokenVariable, heldTokenValue)
	for _, inherited := range []string{"", "/somewhere/else"} {
		test.Setenv(dispatch.SourceVariable, inherited)
		if inherited == "" {
			if unsetError := os.Unsetenv(dispatch.SourceVariable); unsetError != nil {
				test.Fatal(unsetError)
			}
		}
		code, note := 0, ""
		said := capturedErrors(func() {
			code, note = submitCohere(worktree, "0123456789abcdef", []string{"alpha/alpha.go"})
		})
		if code != 0 || note != "" ||
			!strings.Contains(said, "steward: cohere on what the change touches (alpha) reads 0") {
			test.Errorf("with %q inherited, submit's cohere ended exit %d, note %q, want exit 0 reading 0, the tree "+
				"named:\n%s", inherited, code, note, said)
		}
	}
}

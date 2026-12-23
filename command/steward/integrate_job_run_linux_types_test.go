//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// The tests of the types for Linux in an integrate job (#pjrsrja): they start as go vet does, run beside the checks
// before the tests, are collected just before the tests, and are stopped by a check that refuses.

// linuxTypesStandIn stands in for go ahead of the fixture's own, whose path replaces besideShellOwn: go vet waits for
// the type-check for Linux to have run go, every call of which opens with -C and writes `linux.started`, and writes
// `vet.saw-linux` when it came. With `linux.hangs` that go beats a line into `linux.beats` ten times a second and never
// answers, its first beat written before `linux.started`, so whatever follows vet finds it running. Both give up in the
// end, so a job that is wrong ends: vet after a minute, and the go after two, writing `linux.waited-out`, past which
// none hangs. Every other call is the fixture's go's.
const linuxTypesStandIn = `#!/bin/sh
replies="$INTEGRATE_JOB_REPLIES"
if [ "$1" = -C ]; then
  if [ -e "$replies/linux.hangs" ] && [ ! -e "$replies/linux.waited-out" ]; then
    beats=0
    while [ "$beats" -lt 1200 ]; do
      echo beat >> "$replies/linux.beats"
      touch "$replies/linux.started"
      sleep 0.1
      beats=$((beats + 1))
    done
    touch "$replies/linux.waited-out"
  fi
  touch "$replies/linux.started"
fi
case " $* " in *" vet "*)
  waited=0
  while [ ! -e "$replies/linux.started" ] && [ "$waited" -lt 1200 ]; do sleep 0.05; waited=$((waited + 1)); done
  [ ! -e "$replies/linux.started" ] || touch "$replies/vet.saw-linux" ;;
esac
exec besideShellOwn "$@"
`

// withLinuxTypesStandIn puts linuxTypesStandIn ahead of the fixture's go.
func (fixture *integrateJobFixture) withLinuxTypesStandIn() {
	fixture.test.Helper()
	goStandIn := filepath.Join(filepath.Dir(fixture.log), "go")
	own := goStandIn + ".fixture"
	if renameError := os.Rename(goStandIn, own); renameError != nil {
		fixture.test.Fatal(renameError)
	}
	if writeError := executable_testing.WriteFile(goStandIn, []byte(strings.Replace(linuxTypesStandIn,
		besideShellOwn, shellQuoted(own), 1)), 0o755); writeError != nil {
		fixture.test.Fatal(writeError)
	}
}

// The types for Linux start as go vet does and are collected just before the tests (#pjrsrja): vet, which waits for
// them, sees them run, their step comes after the self-check's and before the tests', and it says they ran beside.
func TestTheLinuxTypesRunBesideTheChecksAndAreCollectedBeforeTheTests(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	fixture.withLinuxTypesStandIn()
	ran := fixture.integrateJob(fixture.merged())
	if ran.exit != 0 || ran.integrated == "" {
		test.Fatalf("the integrate job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
	}
	if !fixture.replied("vet.saw-linux") {
		test.Errorf("go vet ran to its end before the types for Linux started:\n%s", ran.errors)
	}
	previous := -1
	for _, said := range []string{"start self-check", "start linux-types", "linux-types ran beside from ",
		"start tests"} {
		place := strings.Index(ran.errors, integrateJobAccount+said)
		if place <= previous {
			test.Fatalf("the job's account doesn't say %q after what came before it, at %d after %d:\n%s", said, place,
				previous, ran.errors)
		}
		previous = place
	}
}

// Types for Linux that refuse end the job at their own step, before any test runs.
func TestRedLinuxTypesEndTheJobBeforeAnyTest(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	ran := fixture.integrateJob(fixture.merged(), "INTEGRATE_JOB_GO_FAILS= -pgo=off ")
	if ran.exit != 1 || ran.integrated != "" || !fixture.stepPassed(ran, "SelfCheck") ||
		!fixture.stepFailed(ran, "LinuxTypes") || !fixture.stepSkipped(ran, "Tests") {
		test.Fatalf("the integrate job exited %d, want 1 with SelfCheck Passed, LinuxTypes Failed and Tests "+
			"Skipped:\n%s", ran.exit, ran.errors)
	}
	if fixture.replied("tests.script") {
		test.Errorf("the tests ran after the types for Linux refused:\n%s", ran.errors)
	}
	if want := "steward: the packages couldn't be loaded for linux/amd64, so nothing says they compile on " +
		"Linux: "; !strings.Contains(ran.errors, want) {
		test.Errorf("the job doesn't say %q:\n%s", want, ran.errors)
	}
}

// A check that refuses while the types for Linux run stops them: with the go they run hanging, a red vet and a red
// self-check each end the job without waiting it out, that go stopped with it, and the job says so, its failed step the
// check's that refused.
func TestARedCheckStopsTheLinuxTypesBesideIt(test *testing.T) {
	test.Parallel()
	for _, row := range []struct{ name, step, red string }{
		{"vet", "Vet", "INTEGRATE_JOB_GO_FAILS= vet "},
		{"self-check", "SelfCheck", `INTEGRATE_JOB_COHERE_FINDING={"kind":"finding","path":"command/long.go",` +
			`"line":3,"column":121,"rule":"max-line-length","message":"a line over 120 columns"}`},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			fixture.withLinuxTypesStandIn()
			fixture.reply("linux.hangs", "")
			ran := fixture.integrateJob(fixture.merged(), row.red)
			beats := len(readMaybeMissing(test, filepath.Join(fixture.replies, "linux.beats")))
			if ran.exit != 1 || !fixture.stepFailed(ran, row.step) || !fixture.stepSkipped(ran, "LinuxTypes") {
				test.Fatalf("the integrate job exited %d, want 1 with %s Failed and LinuxTypes Skipped:\n%s", ran.exit,
					row.step, ran.errors)
			}
			if beats == 0 || fixture.replied("linux.waited-out") {
				test.Errorf("the go beat %d bytes, waited out %t, want it running and stopped before its end:\n%s",
					beats, fixture.replied("linux.waited-out"), ran.errors)
			}
			// Half a second is five beats of a go still running.
			time.Sleep(500 * time.Millisecond)
			if after := len(readMaybeMissing(test, filepath.Join(fixture.replies, "linux.beats"))); after != beats {
				test.Errorf("the go the types for Linux ran beat on after the job ended, %d bytes to %d", beats, after)
			}
			for _, want := range []string{"linux-types stopped after its own ",
				"linux-types unread: steward: the types for Linux were stopped before they were read\n"} {
				if !strings.Contains(ran.errors, integrateJobAccount+want) {
					test.Errorf("the job doesn't say %q:\n%s", want, ran.errors)
				}
			}
		})
	}
}

// A landing that touches nothing the types for Linux read replays their last pass, saying so in its step and in what
// it says it gated, and one that touches a Go file runs them.
func TestALandingOfNoGoFileReplaysTheLinuxTypes(test *testing.T) {
	test.Parallel()
	fixture := newIntegrateJobFixture(test)
	fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
	environment := keptSettings(filepath.Join(test.TempDir(), "kept"))
	worktree := fixture.worktree("a")
	for _, row := range []struct {
		name, path, contents string
		replayed             bool
	}{
		{"the first", "notes.md", "notes\n", false},
		{"a document", "notes.md", "other notes\n", true},
		{"a Go file", "alpha/alpha.go", "package alpha\n", false},
	} {
		fixture.commitOn(worktree, map[string]string{row.path: row.contents}, "base: "+row.name)
		ran := fixture.integrateJob(fixture.merged(), environment...)
		if ran.exit != 0 {
			test.Fatalf("%s: the integrate job exited %d:\n%s", row.name, ran.exit, ran.errors)
		}
		if said := strings.Contains(ran.errors, integrateJobAccount+"skipped linux-types: replayed"); said !=
			row.replayed {
			test.Errorf("%s: the types for Linux replayed %t, want %t:\n%s", row.name, said, row.replayed, ran.errors)
		}
		if said := strings.Contains(fixture.integrationOf(ran).Message, "under -tags rename_differential, replayed "+
			"from a pass at key "); said != row.replayed {
			test.Errorf("%s: the landing says the types were replayed %t, want %t", row.name, said, row.replayed)
		}
		fixture.landedMain()
	}
}

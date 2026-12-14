//go:build unix

package main

import (
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/system-inc/steward-go/source/report"
	"github.com/system-inc/steward-go/source/steward"
)

// The tests of an integrate job taking the whole box its runner gave it (boxIsTheRuns, takeWholeBox, #p12dz8s): a
// Land and a Fill take no pool token and never wait on a full pool, and a proof still takes one, waiting its turn.

// A job takes the whole box by the event verify read once (takeStewardInputs), from STEWARD_EVENT or the run its
// command line names: a Land and a Fill take it whole, whichever name said them, and a proof never does, on a Land or
// an Ask.
func TestTheRunsEventDecidesWhetherItTakesTheWholeBox(test *testing.T) {
	test.Parallel()
	merge := strings.Repeat("a", 40)
	land, fill, ask := report.RunEventLand, report.RunEventFill, report.RunEventAsk
	task := fixtureTask
	for _, row := range []struct {
		name      string
		arguments string
		inputs    stewardInputs
		whole     bool
	}{
		{name: "--merge", arguments: "--merge " + merge + " --task " + task, whole: true},
		{name: "a Land", inputs: stewardInputs{event: &land, candidate: &merge, task: &task}, whole: true},
		{name: "--fill", arguments: "--fill --task " + task, whole: true},
		{name: "a Fill", inputs: stewardInputs{event: &fill, task: &task}, whole: true},
		{name: "--proof", arguments: "--proof " + merge + " --task " + task},
		{name: "a proof on a Land", arguments: "--proof " + merge + " --task " + task,
			inputs: stewardInputs{event: &land}},
		{name: "a proof on an Ask", arguments: "--proof " + merge + " --task " + task,
			inputs: stewardInputs{event: &ask}},
	} {
		options, parseError := parseIntegrateJobOptions(strings.Fields(row.arguments), row.inputs)
		if parseError != nil {
			test.Fatalf("%s: %v", row.name, parseError)
		}
		if whole := (&integrateJobRun{options: options}).boxIsTheRuns(); whole != row.whole {
			test.Errorf("%s, the event %q, takes the whole box: %t, want %t", row.name, options.Event, whole,
				row.whole)
		}
	}
}

// Work given the whole box takes no token from a pool its tokens all hold, and waits on no one: its commands run on
// every token's width, -p and `GOMAXPROCS` widened over the pool's two tokens, -p on each go command's line, with
// -trimpath and the held token a token's run hands them. Giving it back frees nothing, the pool's holders as they
// were. A quiet window still refuses it, with the quiet window's 75.
//
// Not parallel: it sets the pool's home and shape in the process's own environment, which takeWholeBox reads, and it
// says what it does on the package-wide stream.
func TestWorkGivenTheWholeBoxTakesNoToken(test *testing.T) {
	test.Setenv(homeVariable, test.TempDir())
	test.Setenv(heldTokenVariable, "")
	test.Setenv(tokensVariable, "2")
	test.Setenv(packagesVariable, "2")
	test.Setenv(threadsVariable, "2")
	directory, poolDirectoryError := poolDirectory()
	if poolDirectoryError != nil {
		test.Fatal(poolDirectoryError)
	}
	for range 2 {
		held, takeSlotError := takeSlot(directory, 2, "a test's run, filling the pool")
		if takeSlotError != nil || held == nil {
			test.Fatalf("the test couldn't fill the pool (%v)", takeSlotError)
		}
		test.Cleanup(held.release)
	}
	before := holders(directory, 2)
	// Taken at all with every token held, since a run that waited for one would wait here for good.
	token, code := takeWholeBox("a test's Land")
	if token == nil || code != 0 {
		test.Fatalf("the whole box wasn't taken: %d", code)
	}
	if line := waiters(directory); len(line) > 0 {
		test.Errorf("taking the whole box left someone in line: %q", line)
	}
	share := token.share("go vet")
	for _, want := range []string{"GOMAXPROCS=2", heldTokenVariable + "=" + heldTokenValue, coresVariable + "=8"} {
		if !slices.Contains(share, want) {
			test.Errorf("the whole box's share lacks %s: %q", want, share)
		}
	}
	if flags := environmentValue(share, "GOFLAGS"); strings.Contains(flags, "-p") ||
		!strings.Contains(flags, trimpathFlag) {
		test.Errorf("the whole box's share has GOFLAGS %q, want %s and no -p", flags, trimpathFlag)
	}
	if got := strings.Join(goShareArguments(share, []string{"vet", "./..."}), " "); got != "vet -p=4 ./..." {
		test.Errorf("go vet in the whole box's share runs as %q, want it held to -p=4", got)
	}
	token.release(0)
	if after := holders(directory, 2); !slices.Equal(after, before) {
		test.Errorf("the pool's holders were %q and are %q after the whole box was given back", before, after)
	}
	writeFixtureFile(test, quietPath(directory), time.Now().Add(time.Hour).Format(time.RFC3339)+
		"\na test's quiet window\n")
	if refused, refusedCode := takeWholeBox("a test's Fill"); refused != nil || refusedCode != quietRefusedExitCode {
		test.Errorf("a quiet window let the whole box be taken (%v, %d), want refused with %d", refused != nil,
			refusedCode, quietRefusedExitCode)
	}
}

// fillingThePool holds the fixture's pool's one token for the test, its jobs handed a pool of one, and gives it back
// the moment a job joins the line for it, so a job that waits on the pool goes on and says it waited rather than
// waiting forever. The returned function stops the watch, gives the token back if no one did, and says whether a job
// waited.
func (fixture *integrateJobFixture) fillingThePool() func() bool {
	fixture.test.Helper()
	pool := fixture.pool()
	if makeError := os.MkdirAll(pool, 0o755); makeError != nil {
		fixture.test.Fatal(makeError)
	}
	held, takeSlotError := takeSlot(pool, 1, "a test filling the pool")
	if takeSlotError != nil || held == nil {
		fixture.test.Fatalf("the test couldn't fill the pool (%v)", takeSlotError)
	}
	fixture.environment = append(fixture.environment, tokensVariable+"=1")
	var release sync.Once
	waited := false
	stop := make(chan struct{})
	watched := make(chan struct{})
	go func() {
		defer close(watched)
		for {
			if len(waiters(pool)) > 0 {
				waited = true
				release.Do(held.release)
				return
			}
			select {
			case <-stop:
				return
			case <-time.After(20 * time.Millisecond):
			}
		}
	}()
	return func() bool {
		close(stop)
		<-watched
		release.Do(held.release)
		return waited
	}
}

// A Land and a Fill run on the whole box their runner gave them: with every token of the box's pool held, each passes
// without joining the line or waiting, saying it takes no pool token. A proof shares the pool, as a run on a shared
// Mac does, even on a Land: it joins the line, says it waits for a token, and passes once the token is given back.
func TestALandAndAFillNeverWaitOnAFullPool(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name  string
		whole bool
		run   func(fixture *integrateJobFixture) integrateJobRan
	}{
		{name: "a Land", whole: true, run: func(fixture *integrateJobFixture) integrateJobRan {
			fixture.reply("measure.run", shacklerSays([]int64{9900, 9700, 9800}))
			return fixture.integrateJob(fixture.merged())
		}},
		{name: "a Fill", whole: true, run: func(fixture *integrateJobFixture) integrateJobRan {
			fixture.landedMain()
			return fixture.fill()
		}},
		// On a Land, as Loom's runner may name a proof's event, which still leaves it sharing the pool.
		{name: "a proof", run: func(fixture *integrateJobFixture) integrateJobRan {
			merge := fixture.merged()
			candidate := fixture.git(fixture.worktree("a"), "rev-parse", "HEAD")
			return fixture.runJob([]string{"--proof", merge, "--task", fixtureTask},
				integrateJobCommitVariable+"="+candidate, steward.VariableEvent+"="+string(report.RunEventLand))
		}},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			fixture := newIntegrateJobFixture(test)
			stopFilling := fixture.fillingThePool()
			ran := row.run(fixture)
			waited := stopFilling()
			if ran.exit != 0 {
				test.Fatalf("the job exited %d, its last line %q:\n%s", ran.exit, ran.lastLine, ran.errors)
			}
			saidWaiting := strings.Contains(ran.errors, "steward: waiting for a token")
			saidWhole := strings.Contains(ran.errors, " takes no pool token, its runner having given it the box")
			if waited == row.whole || saidWaiting == row.whole || saidWhole != row.whole {
				test.Errorf("the job joined the line %t, said it waited %t and said it took the whole box %t, want "+
					"the whole box %t:\n%s", waited, saidWaiting, saidWhole, row.whole, ran.errors)
			}
			fixture.checkTokenGivenBack()
		})
	}
}

package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"runtime/debug"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
)

// The checks that run beside the job's other steps (#51pncv9). The documentation and the Swift package's tests read
// nothing the Go tests write, and on Shackler, their keys missed, the Swift tests took 236 to 312 s and the
// documentation about 100 s after the tests, while the tests mostly replayed and left the box's cores idle. So each
// starts on a goroutine of its own once the box is taken (startBesideChecks), runs beside the checks before the tests
// and the tests themselves, and its own step, still where it was, waits for it and says what it said, in order, on the
// step's streams (collectBeside). The goroutine writes only into a record of its own, never a stream of the package's
// or a field of the job: a bufio.Writer is safe from one goroutine alone, and each step swaps streams.Errors for a
// stream of its own (keepingErrors). A step that refuses before they are collected interrupts the Swift tests
// (stopBeside), and the job waits for both before it ends (awaitBeside), so nothing of the job runs after its steps.
// The documentation is never interrupted: its go run ignores an interrupt once the generator runs, so stopping it
// would kill the go alone and leave the generator and its go test running past the job, which is worse than the wait.

// besideCheckNames are the checks that run beside the job's steps, in the order their steps collect them.
var besideCheckNames = []string{"documentation", "swift-tests"}

// besideRun is one check running beside the job's steps.
type besideRun struct {
	// begun is when its goroutine started, done is closed once the goroutine returned, and stop interrupts the command
	// it runs, nil for a check that is never interrupted, the documentation, which runs to its own end.
	begun time.Time
	done  chan struct{}
	stop  context.CancelFunc
	// output is what it printed and said, kept for the report (checkOutputs), and said is every line it said, in
	// order, for its step to say.
	output *checkOutput
	said   *besideSaid
	// code is its exit code, checked what the account says of it, empty when it checked nothing, ranHere whether it
	// ran here rather than replayed or found nothing to check, and own its own seconds, each written by its goroutine
	// before done is closed and read only after.
	code    int
	checked string
	ranHere bool
	own     time.Duration
	// stoppedSince is why its result goes unread, `the tests step refused`, empty while it is still to be collected,
	// and endedFirst whether it had already ended then; both are the main goroutine's alone.
	stoppedSince string
	endedFirst   bool
}

// startBesideChecks starts each check of besideCheckNames the run doesn't skip (checkSkipped) beside the steps, on the
// box the first check's step just took: a fill and a proof start neither.
func (job *integrateJobRun) startBesideChecks() {
	for _, name := range besideCheckNames {
		if job.checkSkipped(name) == "" {
			job.startBeside(name, job.token.share)
		}
	}
}

// startBeside starts the check named name, one of besideCheckNames, on a goroutine of its own, and returns it: the
// replay store's run of it, replayed when its key matches a pass (integrateJobReplay), else the check, as check ran it
// in its step. Everything it reads of the job is read here, on the main goroutine, before it starts, and the
// documentation's environment is asked of share here too, since a pool token's share rebalances what the run borrowed
// and says so on streams.Errors (tokenRun.step). Its lines are kept in its record alone, and teed into its output, as
// a check's errorStream is in its step (keepingJobErrors).
func (job *integrateJobRun) startBeside(name string, share func(string) []string) *besideRun {
	run := &besideRun{begun: time.Now(), done: make(chan struct{}), output: &checkOutput{}, said: &besideSaid{}}
	printed := io.MultiWriter(run.said, run.output)
	errorStream := bufio.NewWriter(printed)
	// The account's lines go where say puts them in a step: on the errorStream, or, for a job given an account of its
	// own, on that, the errorStream shown first so each part keeps its place.
	accountApart := job.account != nil
	say := func(line string) {
		if !accountApart {
			fmt.Fprintf(errorStream, "%s%s\n", integrateJobAccount, line)
			return
		}
		streams.Show(errorStream)
		run.said.addAccount(integrateJobAccount + line + "\n")
	}
	store := integrateJobReplay{directory: job.replayDirectory(), by: job.merge, say: say}
	tree := job.tree
	var work func() (int, string, bool)
	switch name {
	case "documentation":
		environment := gateEnvironment(share("the documentation check"))
		work = func() (int, string, bool) {
			// Set only when the check itself ran: a replay never calls it, and a tree with no generator checked
			// nothing.
			ran := false
			code, said := store.run(errorStream, "documentation", documentationKey, tree, func() (int, string) {
				documentationCode, checked := checkDocumentationSaying(tree,
					func() []string { return environment }, run.output,
					checkSaying{errorStream: errorStream, output: printed, errors: printed})
				ran = checked
				return documentationCode, map[bool]string{true: "the documentation"}[checked]
			})
			return code, said, ran
		}
	case "swift-tests":
		stopping, stop := context.WithCancel(context.Background())
		run.stop = stop
		key, scratch := swiftTestsKey(job.testsSwiftPath()), job.swiftTestsScratch()
		work = func() (int, string, bool) {
			// Set only when swift test itself ran: a replay never calls it, and a tree with no Swift package tested
			// nothing.
			ran := false
			code, said := store.run(errorStream, "swift-tests", key, tree, func() (int, string) {
				swiftCode, swiftSaid, checked := swiftTests(stopping, tree, scratch, errorStream, say)
				ran = checked
				return swiftCode, swiftSaid
			})
			return code, said, ran
		}
	default:
		// Invariant: startBesideChecks and collectBeside start only besideCheckNames, and each is a case above.
		panic("steward: no check named " + name + " runs beside the steps")
	}
	if job.beside == nil {
		job.beside = map[string]*besideRun{}
	}
	job.beside[name] = run
	go func() {
		defer close(run.done)
		// A panic here would end the whole job with no report, as the library's catch is on the main goroutine, so it
		// is a red of the check's own.
		defer func() {
			if panicked := recover(); panicked != nil {
				fmt.Fprintf(errorStream, "steward: the %s check panicked beside the steps: %v\n%s", name, panicked,
					debug.Stack())
				run.code, run.checked, run.ranHere = 1, "", false
			}
			streams.Show(errorStream)
			run.own = time.Since(run.begun)
		}()
		run.code, run.checked, run.ranHere = work()
	}()
	return run
}

// collectBeside is the step of the check named name, one of besideCheckNames: it waits for the run startBeside started,
// or, when none was, starts it now and waits for the whole of it, says on the step's streams every line it said, in
// order, and one line of when it began, its own seconds and how long its step waited, then keeps what check keeps of
// a check (checkEnded), the documentation's own seconds in its part. The step's seconds are the wait, which is what
// the check added to the job.
func (job *integrateJobRun) collectBeside(name string, share func(string) []string) (string, int) {
	run := job.beside[name]
	if run == nil {
		run = job.startBeside(name, share)
	}
	waitStarted := time.Now()
	<-run.done
	waited := time.Since(waitStarted)
	if run.stop != nil {
		run.stop()
	}
	delete(job.beside, name)
	job.sayBesideLines(run)
	if run.stoppedSince != "" {
		// Unread already, so another step refused and set the failed step: this one never sets it.
		job.sayBesideUnread(name, run)
		return "", 1
	}
	job.say("%s ran beside from %s into the job, its own %s, its step waited %s", name,
		integrateJobSeconds(run.begun.Sub(job.started)), integrateJobSeconds(run.own),
		integrateJobSeconds(waited))
	if name == "documentation" && run.ranHere {
		job.verify.Documentation = reportSeconds(run.own)
	}
	return job.checkEnded(name, run.output, run.code, run.checked)
}

// sayBesideLines says every line run said, in order, on the job's errorStream and on its account.
func (job *integrateJobRun) sayBesideLines(run *besideRun) {
	for _, part := range run.said.taken() {
		if part.account {
			job.sayOpening("", "%s", bytes.TrimSuffix(part.text, []byte("\n")))
			continue
		}
		fmt.Fprintf(job.errorStream, "%s", part.text)
	}
	streams.Show(job.errorStream)
}

// stopBeside leaves the result of every check still beside the steps unread, since refused, the step that refused,
// `the tests step refused`, and interrupts the Swift tests, so the job never waits out a run whose verdict can no
// longer matter. The documentation runs on to its own end (besideRun.stop), and one that had already ended is left as
// it was.
func (job *integrateJobRun) stopBeside(refused string) {
	for _, name := range besideCheckNames {
		run := job.beside[name]
		if run == nil || run.stoppedSince != "" {
			continue
		}
		select {
		case <-run.done:
			run.endedFirst = true
		default:
		}
		run.stoppedSince = refused
		if run.stop != nil {
			run.stop()
		}
	}
}

// awaitBeside stops every check still beside the steps (stopBeside), one no step refused before since the job ended
// before its step, waits for each, the documentation to its own end, and says how each ended (sayBesideUnread), which
// is never a red of its own and sets no failed step: the step that refused set it already.
func (job *integrateJobRun) awaitBeside() {
	job.stopBeside("the job ended before its step")
	for _, name := range besideCheckNames {
		run := job.beside[name]
		if run == nil {
			continue
		}
		<-run.done
		delete(job.beside, name)
		job.sayBesideUnread(name, run)
	}
}

// sayBesideUnread says how the check named name, whose result goes unread, ended: on its own, when it had ended before
// the step refused or is never interrupted, or stopped.
func (job *integrateJobRun) sayBesideUnread(name string, run *besideRun) {
	if run.endedFirst || run.stop == nil {
		job.say("%s ended beside after its own %s, and its result goes unread, since %s", name,
			integrateJobSeconds(run.own), run.stoppedSince)
		return
	}
	job.say("%s stopped after its own %s, since %s", name, integrateJobSeconds(run.own), run.stoppedSince)
}

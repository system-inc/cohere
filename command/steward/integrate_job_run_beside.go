package main

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/testing/go_types"
)

// The checks that run beside the job's other steps (#51pncv9). The documentation reads nothing the Go tests write, and
// on Shackler, its key missed, it took about 100 s after the tests, while the tests mostly replayed and left the box's
// cores idle. So it starts on a goroutine of its own as the tests step starts (startBesideChecks), runs beside the
// tests, and its own step, still where it was, waits for it and says what it said, in order, on the step's streams
// (collectBeside). It starts no sooner, so a check before the tests that refuses ends the job in seconds with nothing
// beside it to wait for or stop (#1j7qd09). The Swift package's tests are collected the same way but start at their own
// step, after the Go tests, and run there whole: on J-q8kt0sg, the first landing where they ran beside the Go tests,
// the Go tests went red twice in internal/go_language/load, an order test failing under the CPU the Swift tests took
// and load's -race tests stat'ing `$HOME/go`, which the whole tree guard refused, two reds that came only with Swift
// beside. The goroutine writes only into a record of its own, never a stream of the package's or a field of the job: a
// bufio.Writer is safe from one goroutine alone, and each step swaps streams.Errors for a stream of its own
// (keepingErrors). A step that refuses before a check is collected leaves it unread and interrupts the Swift tests were
// they beside (stopBeside), which is kept so they can go beside again, and the job waits for each before it ends
// (awaitBeside), so nothing of the job runs after its steps, and says what each said, marked unread (sayBesideUnread).
// The documentation is never interrupted: its go run ignores an interrupt once the generator runs, so stopping it would
// kill the go alone and leave the generator and its go test running past the job, which is worse than the wait.
//
// The types for Linux (linux_types.go) run beside the checks before the tests, from the moment go vet starts, since
// they read the tree alone and in line they added their whole wall to every landing. Their step, the last before the
// tests, waits for them, so a red there still ends the job before any test. They are stopped as soon as a check before
// them refuses: the go they run is killed and no package is begun after, so the job never waits them out.

// besideCheckNames are the checks run on a goroutine of their own and collected at their steps (collectBeside), in the
// order their steps collect them.
var besideCheckNames = []string{"linux-types", "documentation", swiftTestsStep}

// besideFirstCheckNames are the checks of besideCheckNames that start beside the checks before the tests, as the first
// of those starts (checkStep).
var besideFirstCheckNames = []string{"linux-types"}

// besideStartedNames are the checks of besideCheckNames that start beside the tests as the tests step starts
// (startBesideChecks): the documentation alone, since the Go tests went red beside the Swift tests (J-q8kt0sg),
// so collectBeside starts the Swift tests at their own step and waits for them there.
var besideStartedNames = []string{"documentation"}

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

// startBesideChecks starts each check of names the run doesn't skip (checkSkipped) beside the steps that follow, each
// in share: besideFirstCheckNames as the first check starts, and besideStartedNames as the tests step does, on the box
// the checks before them took. A fill and a proof start none.
func (job *integrateJobRun) startBesideChecks(names []string, share func(string) []string) {
	for _, name := range names {
		if job.checkSkipped(name) == "" {
			job.startBeside(name, share)
		}
	}
}

// readyBeside readies the check named name, one of besideCheckNames, and returns its record, the stream it says its
// lines on, and its work, for startBeside to run: the replay store's run of it, replayed when its key matches a pass
// (integrateJobReplay), else the check, as check ran it in its step, which returns its exit code, what the account says
// of it and whether it ran here. Everything the work reads of the job is read here, on the main goroutine, before it
// starts, and the documentation's environment is asked of share here too, since a pool token's share rebalances what
// the run borrowed and says so on streams.Errors (tokenRun.step). The documentation's go processes count their cache
// gets in a notes folder of their own (verdictCountsApart), removed once it ends, so the tests' counts are the tests'
// alone. Its lines are kept in its record alone, and teed into its output, as a check's errorStream is in its step
// (keepingJobErrors). The Swift tests' road for their passes is the job's from here on (stepPasses), read again only
// once their step collected them.
func (job *integrateJobRun) readyBeside(name string, share func(string) []string) (*besideRun, *bufio.Writer,
	func() (int, string, bool)) {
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
	case "linux-types":
		stopping, stop := context.WithCancel(context.Background())
		run.stop = stop
		environment := gateEnvironment(share("the types for Linux"))
		key := linuxTypesKey(func() (string, error) { return go_types.Toolchain(stopping, tree, environment) })
		work = func() (int, string, bool) {
			// Set only when the packages were read: a replay never reads them.
			ran := false
			code, said := store.run(errorStream, "linux-types", key, tree, func() (int, string) {
				ran = true
				covered, coveredError := readGatedWorkspace(tree)
				if coveredError != nil {
					fmt.Fprintf(errorStream, "steward: reading the modules to type-check: %v\n", coveredError)
					return 1, ""
				}
				checked, refusedError := checkLinuxTypes(stopping, tree, covered, environment)
				if refusedError != nil {
					fmt.Fprintf(errorStream, "steward: %v\n", refusedError)
					return 1, ""
				}
				return 0, checked
			})
			return code, said, ran
		}
	case "documentation":
		environment, notes, notesError := verdictCountsApart(gateEnvironment(share("the documentation check")),
			job.scratch)
		if notesError != nil {
			// Said, not refused: the counts the tests' verdicts line says then hold the documentation's gets too.
			fmt.Fprintf(errorStream, "steward: the documentation's go processes count their cache gets among the "+
				"tests', since a notes folder of their own couldn't be made: %v\n", notesError)
		}
		work = func() (int, string, bool) {
			if notes != "" {
				defer func() {
					if removeError := os.RemoveAll(notes); removeError != nil {
						fmt.Fprintf(errorStream, "steward: removing the documentation's notes folder: %v\n",
							removeError)
					}
				}()
			}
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
	case swiftTestsStep:
		stopping, stop := context.WithCancel(context.Background())
		run.stop = stop
		store.travels = &stepPassRoad{program: job.verdictProgram, waits: job.readers.verdictWaits,
			box: integrateJobBox(), now: time.Now, say: say, stays: swiftTestsPassStays}
		job.stepPasses = append(job.stepPasses, store.travels)
		key, scratch := swiftTestsKey(job.testsSwiftPath(), job.xcodegenInstalled()), job.swiftTestsScratch()
		work = func() (int, string, bool) {
			// Set only when swift test itself ran: a replay never calls it, and a tree with no Swift package tested
			// nothing.
			ran := false
			code, said := store.run(errorStream, swiftTestsStep, key, tree, func() (int, string) {
				swiftCode, swiftSaid, checked := swiftTests(stopping, tree, scratch, job.xcodegenInstalled(),
					errorStream, say)
				ran = checked
				return swiftCode, swiftSaid
			})
			return code, said, ran
		}
	default:
		// Invariant: startBesideChecks and collectBeside start only besideCheckNames, and each is a case above.
		panic("steward: no check named " + name + " runs beside the steps")
	}
	return run, errorStream, work
}

// startBeside starts the check named name, one of besideCheckNames, on a goroutine of its own, as readyBeside readied
// it, and returns it.
func (job *integrateJobRun) startBeside(name string, share func(string) []string) *besideRun {
	run, errorStream, work := job.readyBeside(name, share)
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
// or, when none was, as for the Swift tests (besideStartedNames), starts it now and waits for the whole of it, says on
// the step's streams every line it said, in order, and one line of when it began, its own seconds and, for one that
// ran beside, how long its step waited, then keeps what check keeps of a check (checkEnded), the documentation's own
// seconds in its part. The step's seconds are the wait, which is what the check added to the job. One whose result
// goes unread already is said as awaitBeside says it.
func (job *integrateJobRun) collectBeside(name string, share func(string) []string) (string, int) {
	run := job.beside[name]
	ranBeside := run != nil
	if !ranBeside {
		run = job.startBeside(name, share)
	}
	waitStarted := time.Now()
	<-run.done
	waited := time.Since(waitStarted)
	if run.stop != nil {
		run.stop()
	}
	delete(job.beside, name)
	if run.stoppedSince != "" {
		// Unread already, so another step refused and set the failed step: this one never sets it.
		job.sayBesideUnread(name, run)
		return "", 1
	}
	job.sayBesideLines(name, run)
	if ranBeside {
		job.say("%s ran beside from %s into the job, its own %s, its step waited %s", name,
			integrateJobSeconds(run.begun.Sub(job.started)), integrateJobSeconds(run.own),
			integrateJobSeconds(waited))
	} else {
		job.say("%s ran in its step from %s into the job, its own %s", name,
			integrateJobSeconds(run.begun.Sub(job.started)), integrateJobSeconds(run.own))
	}
	if name == "documentation" && run.ranHere {
		job.verify.Documentation = reportSeconds(run.own)
	}
	return job.checkEnded(name, run.output, run.code, run.checked)
}

// putStepPasses hands the runner's verdict-cache program the pass of each step whose run this job made, once every
// check has passed, so a job that refuses leaves the other Macs nothing.
func (job *integrateJobRun) putStepPasses() {
	for _, passes := range job.stepPasses {
		passes.put(func(line string) { job.say("%s", line) })
	}
}

// sayBesideLines says every line run, the check named name, said, in order, on the job's errorStream and on its
// account, after saying how much of its start was dropped, when it said more than is kept (besideSaid).
func (job *integrateJobRun) sayBesideLines(name string, run *besideRun) {
	job.sayBesideDropped(name, run)
	for _, part := range run.said.taken() {
		if part.account {
			job.sayOpening("", "%s", bytes.TrimSuffix(part.text, []byte("\n")))
			continue
		}
		fmt.Fprintf(job.errorStream, "%s", part.text)
	}
	streams.Show(job.errorStream)
}

// stopBeside leaves the result of every check still beside the steps unread, since refused, the step that refused, `the
// tests step refused`, and stops the types for Linux, and interrupts the Swift tests were they beside, so the job never
// waits out a run whose verdict can no longer matter. The Swift tests start at their own step today
// (besideStartedNames), so none is beside to interrupt. The documentation runs on to its own end (besideRun.stop), and
// one that had already ended is left as it was.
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
// the step refused or is never interrupted, or stopped. Then every line it said, each on the account marked
// `<name> unread: `, and its exit code, so a drift or a panic it said still reaches the log, and none of it reads as
// the job's red or as a line of the step it would have been said in.
func (job *integrateJobRun) sayBesideUnread(name string, run *besideRun) {
	if run.endedFirst || run.stop == nil {
		job.say("%s ended beside after its own %s, and its result goes unread, since %s", name,
			integrateJobSeconds(run.own), run.stoppedSince)
	} else {
		job.say("%s stopped after its own %s, since %s", name, integrateJobSeconds(run.own), run.stoppedSince)
	}
	job.sayBesideDropped(name, run)
	said := []byte{}
	for _, part := range run.said.taken() {
		said = append(said, part.text...)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(string(said), "\n"), "\n") {
		if line != "" {
			job.say("%s unread: %s", name, line)
		}
	}
	job.say("%s unread: exit code %d", name, run.code)
}

// sayBesideDropped says how many of the first bytes run, the check named name, said were dropped, when it said more
// than besideSaid keeps, and nothing when it dropped none.
func (job *integrateJobRun) sayBesideDropped(name string, run *besideRun) {
	if dropped := run.said.dropped(); dropped > 0 {
		job.say("%s said more beside the steps than is kept, so its first %d bytes were dropped and its last %d "+
			"follow", name, dropped, checkOutputMost)
	}
}

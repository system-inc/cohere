package go_language

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/go_language/check"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/go_language/load"
	"github.com/system-inc/cohere/internal/go_language/rules"
)

// preludeWatch keeps the prelude's steps in the order they were told, closes each step's channel (first) at its first
// telling, and hands each of runFix's steps, and the load's return, to onStep, which may hold the goroutine that told
// it there: runFix's, or the pipeline's before it abandons the pass beside the load.
type preludeWatch struct {
	lock   sync.Mutex
	steps  []preludeStep
	firsts map[preludeStep]chan struct{}
	onStep func(step preludeStep)
}

// first is closed once step has been told.
func (watch *preludeWatch) first(step preludeStep) <-chan struct{} {
	watch.lock.Lock()
	defer watch.lock.Unlock()
	return watch.firstLocked(step)
}

// firstLocked is first, under the watch's lock.
func (watch *preludeWatch) firstLocked(step preludeStep) chan struct{} {
	if watch.firsts == nil {
		watch.firsts = map[preludeStep]chan struct{}{}
	}
	if _, made := watch.firsts[step]; !made {
		watch.firsts[step] = make(chan struct{})
	}
	return watch.firsts[step]
}

func (watch *preludeWatch) told(step preludeStep) {
	watch.lock.Lock()
	if !slices.Contains(watch.steps, step) {
		close(watch.firstLocked(step))
	}
	watch.steps = append(watch.steps, step)
	watch.lock.Unlock()
	// Outside the lock, since onStep may wait for a step another goroutine tells under it.
	if (step == preludeFixBegan || step == preludeFixReturned || step == preludeLoadReturned) && watch.onStep != nil {
		watch.onStep(step)
	}
}

// toldSteps is every step told, in order.
func (watch *preludeWatch) toldSteps() []preludeStep {
	watch.lock.Lock()
	defer watch.lock.Unlock()
	return slices.Clone(watch.steps)
}

// runWatchingPrelude runs cohere-go over a copy of fixture, under `--no-cache` so the lint pass runs beside the load,
// with extra after its root, telling watch of each step of the prelude.
func runWatchingPrelude(test *testing.T, fixture string, extra []string, watch *preludeWatch) {
	test.Helper()
	watchedPipeline(test, fixture, extra, watch, io.Discard).run()
}

// watchedPipeline is the pipeline runWatchingPrelude runs, writing its stream to standardOutput.
func watchedPipeline(
	test *testing.T, fixture string, extra []string, watch *preludeWatch, standardOutput io.Writer,
) *pipeline {
	test.Helper()
	return watchedPipelineAt(test, copyFixture(test, filepath.Join("testdata", fixture)), extra, watch, standardOutput)
}

// watchedPipelineAt is watchedPipeline over root, a copy the test has made and may have added to.
func watchedPipelineAt(
	test *testing.T, root string, extra []string, watch *preludeWatch, standardOutput io.Writer,
) *pipeline {
	test.Helper()
	request, parseError := parseInvocation(append(
		[]string{"--contract", fmt.Sprint(contract.Version), "--root", root, "--no-cache"}, extra...))
	if parseError != nil {
		test.Fatal(parseError)
	}
	registered := rules.All()
	ruleSettings, settingsError := loadSettings(request, registered)
	if settingsError != nil {
		test.Fatal(settingsError)
	}
	if optionsError := configureRules(ruleSettings, registered); optionsError != nil {
		test.Fatal(optionsError)
	}
	described, describeError := describeProject(request)
	if describeError != nil {
		test.Fatal(describeError)
	}
	// What the description started beside its reads ends before the test and its directory do.
	test.Cleanup(described.awaitStarted)
	pipeline := newPipeline(request, described, ruleSettings, registered, standardOutput, io.Discard, nil)
	isolatePipeline(test, pipeline)
	pipeline.watchPrelude = watch.told
	return pipeline
}

// Under `--no-fix` the first load begins before gofmt's check returns: told when runFix has returned, the watch holds
// runFix's goroutine until the load has begun, which a load started only after runFix never could, so that run waits
// out the 10s and fails.
func TestTheFirstLoadBeginsBesideGofmtsCheckUnderNoFix(test *testing.T) {
	test.Parallel()
	watch := &preludeWatch{}
	watch.onStep = func(step preludeStep) {
		if step != preludeFixReturned {
			return
		}
		select {
		case <-watch.first(preludeLoadBegan):
		case <-time.After(10 * time.Second):
			test.Error("runFix returned and no load began within 10s, so the load waited for gofmt's check")
		}
	}
	runWatchingPrelude(test, "unformatted", []string{"--no-fix"}, watch)
	if steps := watch.toldSteps(); !slices.Contains(steps, preludeLoadBegan) {
		test.Fatalf("the run told %v, want a load", steps)
	}
}

// A run that writes loads only after gofmt has written, since the load must read what gofmt wrote: told as runFix
// starts, the watch holds runFix's goroutine 2s for a load to begin, which only a load started beside runFix could, and
// then the load begins after runFix has returned.
func TestTheFirstLoadWaitsForGofmtInARunThatWrites(test *testing.T) {
	test.Parallel()
	watch := &preludeWatch{}
	watch.onStep = func(step preludeStep) {
		if step != preludeFixBegan {
			return
		}
		select {
		case <-watch.first(preludeLoadBegan):
			test.Error("a load began before runFix, in a run whose load must read what gofmt writes")
		case <-time.After(2 * time.Second):
		}
	}
	runWatchingPrelude(test, "unformatted", nil, watch)
	steps := watch.toldSteps()
	want := []preludeStep{preludeFixBegan, preludeFixReturned, preludeLoadBegan}
	if len(steps) < len(want) || !slices.Equal(steps[:len(want)], want) {
		test.Fatalf("the run told %v, want %v first", steps, want)
	}
}

// Under `--no-fix` a load with a type error stops the lint pass beside it as soon as it returns, as a load after gofmt
// does, not once gofmt's check has returned too: told when runFix has returned, the watch holds runFix's goroutine
// until the pass is abandoned, which a pass left to runLint, after the join, never could be, so that run waits out the
// 10s and fails. A pass left running for as long as gofmt outlasts the load starts packages main never lints.
func TestALoadWithATypeErrorStopsTheLintBesideItBeforeGofmtReturns(test *testing.T) {
	test.Parallel()
	watch := &preludeWatch{}
	watch.onStep = func(step preludeStep) {
		if step != preludeFixReturned {
			return
		}
		select {
		case <-watch.first(preludeLintAbandoned):
		case <-time.After(10 * time.Second):
			test.Error("runFix returned and the lint pass beside a load with a type error was not abandoned within 10s")
		}
	}
	runWatchingPrelude(test, "unformatted-type-error", []string{"--no-fix"}, watch)
	if steps := watch.toldSteps(); !slices.Contains(steps, preludeLintAbandoned) {
		test.Fatalf("the run told %v, want the lint pass abandoned", steps)
	}
}

// gofmtPanic is what runFix panics with in TestAPanicInGofmtsCheckBesideTheLoadEndsTheRun.
type gofmtPanic struct{}

// Under `--no-fix` a panic in gofmt's check, on its goroutine beside the load, ends the run with that same panic on
// the pipeline's goroutine, as a check run there would, once the load has returned and before any record of the
// load's: the types record and the fixture's type error never reach the stream. A held panic the join let go would
// read as a run that went on to its summary.
func TestAPanicInGofmtsCheckBesideTheLoadEndsTheRun(test *testing.T) {
	test.Parallel()
	watch := &preludeWatch{}
	watch.onStep = func(step preludeStep) {
		if step == preludeFixBegan {
			panic(gofmtPanic{})
		}
	}
	var standardOutput bytes.Buffer
	pipeline := watchedPipeline(test, "unformatted-type-error", []string{"--no-fix"}, watch, &standardOutput)
	recovered := func() (recovered any) {
		defer func() { recovered = recover() }()
		pipeline.run()
		return nil
	}()
	if _, isGofmts := recovered.(gofmtPanic); !isGofmts {
		test.Fatalf("the run ended with %v, want gofmt's check's panic", recovered)
	}
	if !slices.Contains(watch.toldSteps(), preludeLoadBegan) {
		test.Fatalf("the run told %v, want the load to have run beside gofmt's check", watch.toldSteps())
	}
	stream := standardOutput.String()
	if types := recordsOfKind(test, stream, "types"); len(types) > 0 {
		test.Errorf("the stream holds the load's types record after gofmt's check panicked:\n%s", stream)
	}
	for _, finding := range recordsOfKind(test, stream, "finding") {
		if finding.Source == string(contract.SourceCompiler) {
			test.Errorf("the stream holds the load's type error after gofmt's check panicked:\n%s", stream)
		}
	}
}

// Only a check loads beside gofmt: a run that writes, and the editor's save, which formats its buffer into the bytes
// the load reads, load after it, a save even if it were asked under `--no-fix`, which the command line refuses.
func TestOnlyACheckLoadsBesideGofmt(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name    string
		request invocation
		beside  bool
	}{
		{name: "a check", request: invocation{switches: map[string]bool{"no-fix": true}}, beside: true},
		{name: "a run that writes", request: invocation{switches: map[string]bool{}}, beside: false},
		{
			name:    "a save",
			request: invocation{switches: map[string]bool{"fix": true}, stdinPath: "/project/saved.go"},
			beside:  false,
		},
		{
			name:    "a save under --no-fix",
			request: invocation{switches: map[string]bool{"no-fix": true}, stdinPath: "/project/saved.go"},
			beside:  false,
		},
	}
	for _, each := range cases {
		pipeline := &pipeline{request: each.request}
		if beside := pipeline.loadsBesideFix(); beside != each.beside {
			test.Errorf("%s loads beside gofmt %t, want %t", each.name, beside, each.beside)
		}
	}
}

// A load that meets a diagnostic stops the lint pass beside it from starting anything more then, not when the load
// returns (#krm9dza). The refused test function is met as the first package is checked, long before the late
// package's 20,000 statements are. Told the load has returned, the watch holds the pipeline's goroutine, before it
// abandons the pass, until the pass has returned, so only the load's diagnosis can have stopped it: the pass returns
// stopped (check.ErrorAbandoned), not finished. A pass told to stop only when the load returns waits for the late
// package to be final, runs its rules to their end and returns finished, and one that started its rules on the late
// package ran them to their end: about 22 minutes under `-race` at 200,000 statements. Which of the load and the pass
// returns first is the scheduler's, so the hold waits on the pass's return, never on the order. A run that starts no
// pass beside its load has none to return, so the hold asks for one first: the test then fails saying so, rather than
// waiting out go test's timeout.
func TestTheLintBesideTheLoadStopsAtTheLoadsFirstDiagnostic(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "overlap-test-function"))
	if prepareError := lateFold(20000)(root); prepareError != nil {
		test.Fatal(prepareError)
	}
	watch := &preludeWatch{}
	var pipeline *pipeline
	var passError error
	startedNoPass := false
	watch.onStep = func(step preludeStep) {
		if step != preludeLoadReturned {
			return
		}
		if pipeline.speculation == nil {
			startedNoPass = true
			return
		}
		// The pass is never abandoned before this returns, and everything else it may wait for is final once the load
		// has returned, so it returns on its own.
		<-watch.first(preludeLintReturned)
		passError = pipeline.speculation.pass.checkError
	}
	pipeline = watchedPipelineAt(test, root, []string{"--no-fix"}, watch, io.Discard)
	pipeline.run()
	if startedNoPass {
		test.Fatalf("the load returned and the run had started no lint pass beside it, so nothing here shows when one "+
			"stops: the run told %v", watch.toldSteps())
	}
	if !errors.Is(passError, check.ErrorAbandoned) {
		test.Errorf("the lint pass beside the load returned %v before the run abandoned it, want it stopped on the "+
			"load's diagnosis (%v)", passError, check.ErrorAbandoned)
	}
	steps := watch.toldSteps()
	if stopped := slices.Index(steps, preludeLintStoppedOnDiagnosis); stopped < 0 || stopped+1 >= len(steps) ||
		steps[stopped+1] != preludeLintAbandoned {
		test.Errorf("the run told %v, want the pass stopped on the load's diagnosis just before it was abandoned",
			steps)
	}
}

// A pass beside the load stopped on a diagnosis the load then never returns is never read, and nothing lints the load
// again: the lint phase is not reached, saying why, and the run writes no finding and no lint record, so neither a
// partial pass's findings nor the crashes of rules run over packages the stopped pass let go of reach the stream
// (#krm9dza). The load closes Diagnosed only for what its Diagnostics hold, so this can't happen by that argument; a
// stand-in closes it at the load's start over a clean tree with a finding. However far the pass got before it
// stopped, the run's records are the same.
func TestALintPassStoppedOnADiagnosisTheLoadNeverReturnsIsNotRead(test *testing.T) {
	test.Parallel()
	root := copyFixture(test, filepath.Join("testdata", "vet-finding"))
	watch := &preludeWatch{}
	var standardOutput bytes.Buffer
	pipeline := watchedPipelineAt(test, root, []string{"--no-fix"}, watch, &standardOutput)
	diagnosed := make(chan struct{})
	close(diagnosed)
	pipeline.diagnosedOf = func(*load.Overlap) <-chan struct{} { return diagnosed }
	exitCode := pipeline.run()
	stream := standardOutput.String()
	// The run fell short, so it is no verdict of clean: it exits as one with findings, its summary says it is not
	// complete, and the driver records no run that fell short for replay (contractRunUnrecordable).
	var summary contract.SummaryRecord
	for line := range strings.Lines(stream) {
		if strings.HasPrefix(line, `{"kind":"summary"`) {
			if decodeError := json.Unmarshal([]byte(line), &summary); decodeError != nil {
				test.Fatal(decodeError)
			}
		}
	}
	if exitCode != exitFindings || summary.Complete || summary.ExitCode != exitFindings {
		test.Errorf("the run exited %d with a summary of complete %t and exit %d, want it to fall short, exit %d",
			exitCode, summary.Complete, summary.ExitCode, exitFindings)
	}
	if steps := watch.toldSteps(); !slices.Contains(steps, preludeLintStoppedOnDiagnosis) {
		test.Errorf("the run told %v, want the pass beside the load stopped on the stand-in's diagnosis", steps)
	}
	if findings := recordsOfKind(test, stream, "finding"); len(findings) > 0 {
		test.Errorf("want no finding from a pass stopped on a diagnosis, got %+v", findings)
	}
	if lintRecords := recordsOfKind(test, stream, "lint"); len(lintRecords) > 0 {
		test.Errorf("want no lint record from a pass stopped on a diagnosis, got %+v", lintRecords)
	}
	var lintPhase streamRecord
	for _, phase := range recordsOfKind(test, stream, "phase") {
		if phase.Name == string(contract.PhaseLint) {
			lintPhase = phase
		}
	}
	if lintPhase.Outcome != string(contract.OutcomeNotReached) ||
		!strings.Contains(lintPhase.Detail, errorStoppedOnDiagnosis.Error()) {
		test.Errorf("want the lint phase not reached for the stopped pass, got %+v", lintPhase)
	}
}

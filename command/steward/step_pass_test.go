//go:build unix

package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	release "github.com/system-inc/cohere/internal/release/packaging"
)

// stepPassInputs is what the tests' key is made of, and stepPassRunSaid what the run at it said.
var stepPassInputs = []string{"swift_language 1111", "toolchain swift 6.2", "xcodegen 2222"}

const stepPassRunSaid = "swift test of swift_language, 1414 tests in 120 suites, 1 of them skipped: alone()"

// stepPassEnded is when the first Mac's run ended.
var stepPassEnded = time.Date(2026, 12, 25, 3, 0, 0, 0, time.UTC)

// keyOfInputs is the key inputs make, as swiftTestsKeyWith makes one.
func keyOfInputs(inputs []string) string {
	hash := sha256.Sum256([]byte(strings.Join(inputs, "\n")))
	return hex.EncodeToString(hash[:])
}

// stepPassBody is the body of the Swift tests' pass at inputs' key, whose run for merge 11111111 on box ended at ended,
// spelled out here rather than through stepPass.body, so a change to either reads red.
func stepPassBody(inputs []string, box string, ended string) string {
	return "cohere-step-pass 1 swift-tests " + keyOfInputs(inputs) + "\n" + stepPassRunSaid +
		"\nrecorded by 11111111\nran on " + box + ", ended " + ended + "\n" + strings.Join(inputs, "\n") + "\n"
}

// stepPassActionOf is the action ID the pass at inputs' key travels under, spelled out here as stepPassBody is.
func stepPassActionOf(inputs []string) [sha256.Size]byte {
	return sha256.Sum256([]byte("cohere-step-pass\x00swift-tests\x00" + keyOfInputs(inputs)))
}

// passingMac is one merging Mac as the Swift tests' step sees it: its own replay store and clock, and the
// verdict-cache program both Macs reach.
type passingMac struct {
	test    *testing.T
	box     string
	kept    string
	program string
	now     time.Time
	waits   verdictCacheWaits
	stays   func(inputs []string) string
	// account is what its last job said of the step, and ran how many times its tests ran over every job.
	account bytes.Buffer
	ran     int
}

// job runs the step at inputs on mac, its tests ending with code, for merge 11111111, and returns its exit code, what
// the landing says of it and its road, whose pass the caller puts or doesn't.
func (mac *passingMac) job(inputs []string, code int) (int, string, *stepPassRoad) {
	mac.test.Helper()
	mac.account.Reset()
	say := func(line string) { mac.account.WriteString(line + "\n") }
	road := &stepPassRoad{program: mac.program, waits: mac.waits, box: mac.box,
		now: func() time.Time { return mac.now }, say: say, stays: mac.stays}
	store := integrateJobReplay{directory: mac.kept, by: strings.Repeat("1", 40), say: say, travels: road}
	ended, said := store.run(bufio.NewWriter(&bytes.Buffer{}), swiftTestsStep,
		func(string) (string, []string, error) { return keyOfInputs(inputs), inputs, nil }, "",
		func() (int, string) {
			mac.ran++
			if code != 0 {
				return code, ""
			}
			return 0, stepPassRunSaid
		})
	return ended, said, road
}

// says holds the account of mac's last job to each of wants.
func (mac *passingMac) says(wants ...string) {
	mac.test.Helper()
	for _, want := range wants {
		if !strings.Contains(mac.account.String(), want) {
			mac.test.Errorf("%s doesn't say %q:\n%s", mac.box, want, mac.account.String())
		}
	}
}

// A pass one Mac's run made is put once its job has passed, and the other, whose store holds nothing, takes it in place
// of its own run, saying the Mac, the commit, when it ended and what the run said (#fm9c50d). It files nothing and puts
// nothing of it, so the pass's day stays its run's, and once the day is over that Mac runs the tests itself. A Swift
// file changed or another toolchain is another key, and runs.
func TestAStepsPassTravelsToTheOtherMacForADay(test *testing.T) {
	test.Parallel()
	program, bodies := standInVerdictCache(test, standInBehaves)
	shackler := &passingMac{test: test, box: "Shackler", kept: test.TempDir(), program: program, now: stepPassEnded}
	sun := &passingMac{test: test, box: "Sun1", kept: test.TempDir(), program: program,
		now: stepPassEnded.Add(stepPassLife)}
	key := keyOfInputs(stepPassInputs)
	code, said, road := shackler.job(stepPassInputs, 0)
	if code != 0 || said != stepPassRunSaid || shackler.ran != 1 {
		test.Fatalf("Shackler's job ended %d saying %q after %d runs, want its own one", code, said, shackler.ran)
	}
	shackler.says("swift-tests has no pass from another Mac at key "+key[:12], "swift-tests runs: no pass at key")
	if put := keptBodies(test, bodies); len(put) != 0 {
		test.Fatalf("a job that hasn't passed yet put %q", put)
	}
	road.put(road.say)
	action := stepPassActionOf(stepPassInputs)
	want := map[string]string{hex.EncodeToString(action[:]): stepPassBody(stepPassInputs, "Shackler",
		"2026-12-25T03:00:00Z")}
	if put := keptBodies(test, bodies); !maps.Equal(put, want) {
		test.Fatalf("Shackler put\n%q\nwant\n%q", put, want)
	}

	madeBy := "Shackler's run for 11111111, ended 2026-12-25T03:00:00Z"
	code, said, road = sun.job(stepPassInputs, 0)
	if wantSaid := stepPassRunSaid + ", passed on another Mac at key " + key[:12] + ": " + madeBy; code != 0 ||
		said != wantSaid || sun.ran != 0 {
		test.Errorf("Sun1's job ended %d saying %q after %d runs, want %q and none", code, said, sun.ran, wantSaid)
	}
	sun.says("skipped swift-tests: passed on another Mac, key " + key[:12] + ", " + madeBy)
	// Asked of the road and its account as well as of the program, where the same pass put again is the same bytes.
	if road.put(road.say); road.passed != nil || strings.Contains(sun.account.String(), "was put") ||
		!maps.Equal(keptBodies(test, bodies), want) {
		test.Errorf("Sun1 left the pass %+v to put, or put the one it used:\n%s\n%q", road.passed,
			sun.account.String(), keptBodies(test, bodies))
	}
	if entries, readError := os.ReadDir(sun.kept); readError != nil || len(entries) != 0 {
		test.Errorf("Sun1 filed the pass it used as its own: %v (%v)", entries, readError)
	}

	for name, inputs := range map[string][]string{
		"a changed Swift file": {"swift_language 3333", "toolchain swift 6.2", "xcodegen 2222"},
		"another toolchain":    {"swift_language 1111", "toolchain swift 6.3", "xcodegen 2222"},
	} {
		before := sun.ran
		if sun.job(inputs, 0); sun.ran != before+1 {
			test.Errorf("%s didn't run the tests:\n%s", name, sun.account.String())
		}
	}

	sun.now = sun.now.Add(time.Second)
	before := sun.ran
	if _, said, _ = sun.job(stepPassInputs, 0); said != stepPassRunSaid || sun.ran != before+1 {
		test.Errorf("a day and a second after the pass's run, Sun1 said %q, want a run of its own", said)
	}
	sun.says("swift-tests's pass from another Mac isn't used, since it ended 24h0m0s ago")
	// Its own pass has no such day.
	sun.now = sun.now.Add(30 * stepPassLife)
	before = sun.ran
	if _, _, road = sun.job(stepPassInputs, 0); sun.ran != before || road.passed != nil {
		test.Errorf("Sun1 ran at a key it had passed itself, or kept a pass of a replay to put:\n%s",
			sun.account.String())
	}
	sun.says("skipped swift-tests: replayed, key " + key[:12])
}

// A Mac that has seen the step red at a key runs it there itself, however fresh another Mac's pass is, and once it goes
// green the pass stays on that Mac, so the other runs the key too (#fm9c50d).
func TestAKeyRedOnAMacTakesAndLeavesNoPass(test *testing.T) {
	test.Parallel()
	program, bodies := standInVerdictCache(test, standInBehaves)
	sun := &passingMac{test: test, box: "Sun1", kept: test.TempDir(), program: program, now: stepPassEnded}
	if code, _, road := sun.job(stepPassInputs, 1); code != 1 || road.passed != nil {
		test.Fatalf("Sun1's red run ended %d and left the pass %+v, want 1 and none", code, road.passed)
	}
	seedBody(test, bodies, stepPassActionOf(stepPassInputs), stepPassBody(stepPassInputs, "Shackler",
		"2026-12-25T03:00:00Z"))
	code, said, road := sun.job(stepPassInputs, 0)
	if code != 0 || said != stepPassRunSaid || sun.ran != 2 {
		test.Errorf("at a key red here, Sun1 ended %d saying %q after %d runs, want its own second", code, said,
			sun.ran)
	}
	sun.says("swift-tests was red here at key "+keyOfInputs(stepPassInputs)[:12]+", so no other Mac's pass stands "+
		"for it", "red here before, so its pass stays on this Mac")
	if road.passed != nil {
		test.Errorf("a key red here before left the pass %+v to put", road.passed)
	}
}

// A body that isn't the pass asked for, or is of a run ended ahead of this Mac's clock, is said and not used, and the
// tests run (#fm9c50d): a first line naming another step or key, a line that isn't a pass's own form, one a terminal
// would obey, and inputs that don't digest to the key, as when Loom or anyone put a pass under a key it wasn't made of.
func TestAStepPassNotTheOneAskedForIsNotUsed(test *testing.T) {
	test.Parallel()
	honest := stepPassBody(stepPassInputs, "Shackler", "2026-12-25T03:00:00Z")
	key := keyOfInputs(stepPassInputs)
	for _, row := range []struct {
		name, was, now, why string
	}{
		{"another step", "1 swift-tests ", "1 documentation ", "its first line is"},
		{"another key", key, strings.Repeat("e", 64), "its first line is"},
		{"saying nothing", stepPassRunSaid, "", "is no printed line"},
		{"saying what a terminal obeys", "swift test of", "\x1b[31mswift test of", "is no printed line"},
		{"saying too much", stepPassRunSaid, strings.Repeat("a", stepPassSaidMost+1), "is no printed line"},
		{"no commit as its recorder", "recorded by 11111111", "recorded by main", "naming no commit"},
		{"no Mac", "ran on Shackler, ", "ran on , ", "not where and when it ran"},
		{"no time", "2026-12-25T03:00:00Z", "yesterday", "doesn't read"},
		{"ended ahead of the clock", "2026-12-25T03:00:00Z", "2026-12-25T03:00:01Z", "ahead of this Mac's clock"},
		{"other inputs", "toolchain swift 6.2", "toolchain swift 6.3", "not its key"},
		{"no inputs", "\n" + strings.Join(stepPassInputs, "\n"), "", "it holds no inputs"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			body := strings.Replace(honest, row.was, row.now, 1)
			if body == honest {
				test.Fatalf("the row left the body as it was:\n%s", body)
			}
			program, bodies := standInVerdictCache(test, standInBehaves)
			seedBody(test, bodies, stepPassActionOf(stepPassInputs), body)
			sun := &passingMac{test: test, box: "Sun1", kept: test.TempDir(), program: program, now: stepPassEnded}
			if _, said, _ := sun.job(stepPassInputs, 0); said != stepPassRunSaid || sun.ran != 1 {
				test.Errorf("Sun1 said %q after %d runs, want its own one", said, sun.ran)
			}
			sun.says("isn't used, since", row.why)
		})
	}
}

// A cache that is down or misbehaves never holds the job nor stands for a run (#fm9c50d): the tests run, the account
// says what was wrong, and the run is kept here. With no program nothing is asked or said.
func TestAStepRunsWhenThePassesDontAnswer(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		mode, why string
		session   time.Duration
	}{
		{mode: standInWrongId, why: "it answered request 8, waiting for 1"},
		{mode: standInWrongDigest, why: "doesn't digest to its output ID"},
		{mode: standInSlow, why: "the session's 200ms ran out", session: 200 * time.Millisecond},
		{mode: "not there", why: "didn't start"},
		{mode: "none"},
	} {
		test.Run(row.mode, func(test *testing.T) {
			test.Parallel()
			program, bodies := standInVerdictCache(test, row.mode)
			seedBody(test, bodies, stepPassActionOf(stepPassInputs), stepPassBody(stepPassInputs, "Shackler",
				"2026-12-25T03:00:00Z"))
			switch row.mode {
			case "not there":
				program = filepath.Join(test.TempDir(), "nowhere")
			case "none":
				program = ""
			}
			sun := &passingMac{test: test, box: "Sun1", kept: test.TempDir(), program: program, now: stepPassEnded,
				waits: verdictCacheWaits{session: row.session, stop: time.Second}}
			_, said, road := sun.job(stepPassInputs, 0)
			if said != stepPassRunSaid || sun.ran != 1 {
				test.Errorf("Sun1 said %q after %d runs, want its own one", said, sun.ran)
			}
			sun.says(row.why)
			if row.mode == "none" && strings.Contains(sun.account.String(), "another Mac") {
				test.Errorf("a job with no program speaks of the other Macs:\n%s", sun.account.String())
			}
			road.put(road.say)
			if sun.job(stepPassInputs, 0); sun.ran != 1 {
				test.Errorf("the run wasn't kept here, so the next job ran again:\n%s", sun.account.String())
			}
		})
	}
}

// A pass no Mac could read back is never put, and the account says why (#fm9c50d): here a box named in words, as where
// neither Loom nor the machine names one.
func TestAStepPassThatWouldntReadIsNotPut(test *testing.T) {
	test.Parallel()
	program, bodies := standInVerdictCache(test, standInBehaves)
	nameless := &passingMac{test: test, box: "this machine", kept: test.TempDir(), program: program,
		now: stepPassEnded}
	_, _, road := nameless.job(stepPassInputs, 0)
	road.put(road.say)
	nameless.says("swift-tests's pass wasn't put to the runner's verdict-cache program, since its fourth line is")
	if put := keptBodies(test, bodies); len(put) != 0 {
		test.Errorf("a pass that doesn't read back was put: %q", put)
	}
}

// swiftStepOn runs the job's own Swift step over tree on box, its kept folder and program its own and its xcodegen
// installed at xcodegen, and returns the job and what the step said. It runs the step's work here, as readyBeside
// readied it, rather than on startBeside's goroutine, which the -race list holds to tests that run it more than one
// wide.
func swiftStepOn(
	test *testing.T,
	tree string,
	box string,
	program string,
	xcodegen string,
) (*integrateJobRun, *bytes.Buffer) {
	test.Helper()
	test.Setenv(integrateJobBoxVariable, box)
	account := &bytes.Buffer{}
	job := &integrateJobRun{tree: tree, merge: strings.Repeat("1", 40), scratch: resolvedTemporary(test),
		steward: resolvedTemporary(test), verdictProgram: program, xcodegen: xcodegen,
		errorStream: bufio.NewWriter(account)}
	job.readers = job.newWholeTreeStage()
	run, errorStream, work := job.readyBeside(swiftTestsStep, nil)
	code, said, _ := work()
	if flushError := errorStream.Flush(); flushError != nil {
		test.Fatal(flushError)
	}
	for _, part := range run.said.taken() {
		account.Write(part.text)
	}
	if code != 0 || !strings.Contains(said, "1240 tests in 110 suites") {
		test.Fatalf("the Swift step on %s ended %d saying %q:\n%s", box, code, said, account.String())
	}
	return job, account
}

// The job's own Swift step is what sends and takes the pass (#fm9c50d): Shackler's runs swift test and, once the job
// keeps its passes, puts one, and Sun1's, over the same tree with a store of its own, never starts swift.
//
// Not parallel: the step reads its box, its swift and its tools from the process's environment.
func TestTheJobsSwiftStepSendsAndTakesThePass(test *testing.T) {
	replies, stand := test.TempDir(), test.TempDir()
	linkThisTestBinary(test, filepath.Join(stand, "swift"))
	writeFixtureFile(test, filepath.Join(replies, "swift.reply"), swiftTestsPassing)
	test.Setenv("PATH", stand+string(os.PathListSeparator)+os.Getenv("PATH"))
	test.Setenv("INTEGRATE_JOB_REPLIES", replies)
	test.Setenv(swiftStandInVariable, string(swiftStandInTests))
	test.Setenv(swiftPathVariable, standInSwiftTools(test, true))
	test.Setenv(release.SwiftResolvedVariable, "")
	tree := maps.Clone(swiftTestsReadsTree)
	tree[swiftTestsManifest] = "// swift-tools-version:6.2\n"
	root, _ := committedTree(test, tree)
	calls := func() int {
		test.Helper()
		called, readError := os.ReadFile(filepath.Join(replies, "swift.calls"))
		if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
			test.Fatal(readError)
		}
		return strings.Count(string(called), "\n")
	}
	program, bodies := standInVerdictCache(test, standInBehaves)
	installed := filepath.Join(test.TempDir(), "xcodegen", "bin")
	writeFixtureFile(test, filepath.Join(installed, "xcodegen"), "xcodegen\n")
	shackler, _ := swiftStepOn(test, root, "Shackler", program, installed)
	if calls() != 1 || len(keptBodies(test, bodies)) != 0 {
		test.Fatalf("Shackler's step ran swift %d times and put %q before the job passed", calls(),
			keptBodies(test, bodies))
	}
	shackler.putStepPasses()
	if put := slices.Collect(maps.Values(keptBodies(test, bodies))); len(put) != 1 ||
		!strings.HasPrefix(put[0], "cohere-step-pass 1 swift-tests ") {
		test.Fatalf("Shackler's job put %q, want its Swift pass", put)
	}
	sun, account := swiftStepOn(test, root, "Sun1", program, installed)
	if calls() != 1 {
		test.Errorf("Sun1's step ran swift too:\n%s", account.String())
	}
	if want := integrateJobAccount + "skipped swift-tests: passed on another Mac, key "; !strings.Contains(
		account.String(), want) || !strings.Contains(account.String(), "Shackler's run for 11111111, ended ") {
		test.Errorf("Sun1's account doesn't say %q and whose run:\n%s", want, account.String())
	}
	if sun.putStepPasses(); len(keptBodies(test, bodies)) != 1 {
		test.Errorf("Sun1's job put a pass of its own: %q", keptBodies(test, bodies))
	}
	// Two Macs with nothing installed there share a key and no pass: each runs its own.
	absent := filepath.Join(test.TempDir(), "absent")
	for ran, box := range []string{"Shackler", "Sun1"} {
		job, account := swiftStepOn(test, root, box, program, absent)
		job.putStepPasses()
		if calls() != ran+2 || len(keptBodies(test, bodies)) != 1 || !strings.Contains(account.String(),
			"takes no other Mac's pass at key ") {
			test.Errorf("%s, with no xcodegen installed, ran swift %d times and the program keeps %d passes, want %d "+
				"and 1:\n%s", box, calls(), len(keptBodies(test, bodies)), ran+2, account.String())
		}
	}
}

// Only a key that holds xcodegen's whole install gives a pass that may travel (#fm9c50d).
func TestASwiftPassTravelsOnlyWithXcodegensWholeInstall(test *testing.T) {
	test.Parallel()
	digest := strings.Repeat("2f", 32)
	for xcodegen, travels := range map[string]bool{
		"xcodegen " + digest:                       true,
		"xcodegen on the job's path " + digest:     false,
		"xcodegen none":                            false,
		"xcodegen ":                                false,
		"swift_language/xcodegen " + digest:        false,
		"xcodegen " + digest + " and presets gone": false,
	} {
		inputs := []string{"swift_language 1111", "toolchain swift 6.2", xcodegen}
		if why := swiftTestsPassStays(inputs); (why == "") != travels {
			test.Errorf("a key holding %q travels %t (%s), want %t", xcodegen, why == "", why, travels)
		}
	}
	installed := filepath.Join(test.TempDir(), "xcodegen", "bin")
	writeFixtureFile(test, filepath.Join(installed, "xcodegen"), "xcodegen\n")
	found, foundError := swiftTestsXcodegenFound(installed)
	if foundError != nil {
		test.Fatal(foundError)
	}
	if why := swiftTestsPassStays([]string{"xcodegen " + found}); why != "" {
		test.Errorf("a whole install keyed as %q gives a pass that stays: %s", found, why)
	}
}

// A pass whose key says it stays is asked of no other Mac, however fresh one is, and left for none, and the run is
// kept here as ever.
func TestAPassThatStaysIsNeitherTakenNorGiven(test *testing.T) {
	test.Parallel()
	program, bodies := standInVerdictCache(test, standInBehaves)
	seedBody(test, bodies, stepPassActionOf(stepPassInputs), stepPassBody(stepPassInputs, "Shackler",
		"2026-12-25T03:00:00Z"))
	before := keptBodies(test, bodies)
	sun := &passingMac{test: test, box: "Sun1", kept: test.TempDir(), program: program, now: stepPassEnded,
		stays: func([]string) string { return "its presets may differ" }}
	_, said, road := sun.job(stepPassInputs, 0)
	if said != stepPassRunSaid || sun.ran != 1 || road.passed != nil {
		test.Errorf("Sun1 said %q after %d runs and left the pass %+v, want its own run and none", said, sun.ran,
			road.passed)
	}
	sun.says("swift-tests takes no other Mac's pass at key " + keyOfInputs(stepPassInputs)[:12] + " and gives none, " +
		"since its presets may differ")
	if road.put(road.say); !maps.Equal(keptBodies(test, bodies), before) {
		test.Errorf("Sun1 put a pass that stays: %q", keptBodies(test, bodies))
	}
	if sun.job(stepPassInputs, 0); sun.ran != 1 {
		test.Errorf("Sun1 ran again at a key it had passed itself:\n%s", sun.account.String())
	}
}

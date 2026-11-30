//go:build unix

package main

import (
	"encoding/base64"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
)

// performanceFixture is `cohere-dev measure` run in a worktree that holds no repository: git answers from a recorded
// git on the child's PATH (recordedGitOnPath), only what measure asks of it, and ahra is stood in for by measureAhra,
// Shackler answering from replies.
type performanceFixture struct {
	test        *testing.T
	wrapper     string
	worktree    string
	replies     string
	environment []string
}

// performanceFixtureCommit is the commit the fixture's worktree is at, as its recorded git answers, and
// performanceFixtureParent its first parent.
const (
	performanceFixtureCommit = "2222222222222222222222222222222222222222"
	performanceFixtureParent = "3333333333333333333333333333333333333333"
)

// measureAhra stands in for ahra, answering from the replies directory it names: `<box>.held` makes the box's claim
// read held, in its words, `<box>.run` is what her gap prints, with `COMMIT` the commit the remote names, and
// `<box>.exit` its exit. It writes each call it took to `calls`, one line each, and the box's remote command whole to
// `<box>.remote`. A gap's arguments are `loom gap --box <box> --within <bound> -- ssh <box> <remote>`, so its remote is
// the tenth, and a claim's read is `loom gap --box <box>` alone.
const measureAhra = `#!/bin/sh
replies="$MEASURE_REPLIES"
printf '%s\n' "$*" >> "$replies/calls"
case "$2" in
push)
  echo "Zach's feed cohere.git holds it"; exit 0 ;;
gap)
  box="$4"
  if [ "$#" -eq 4 ]; then
    if [ -s "$replies/$box.held" ]; then cat "$replies/$box.held"; exit 1; fi
    echo "gap $box open"; exit 0
  fi
  printf '%s' "${10}" > "$replies/$box.remote"
  commit=$(printf '%s' "${10}" | sed 's/.* bash -s -- \([0-9a-f]*\) .*/\1/')
  sed "s/COMMIT/$commit/g" "$replies/$box.run"
  exit "$(cat "$replies/$box.exit" 2>/dev/null || echo 0)" ;;
esac
echo "the stand-in has no answer for: $*"; exit 2
`

func newPerformanceFixture(test *testing.T) *performanceFixture {
	test.Helper()
	worktree, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	fixture := &performanceFixture{test: test, wrapper: cohereDevBinary(test), worktree: worktree,
		replies: test.TempDir()}
	bin := test.TempDir()
	recordedGitOnPath(test, bin, map[string]gitAnswer{
		gitCallKey(worktree, "rev-parse", "--show-toplevel"):           {output: worktree},
		gitCallKey(worktree, "rev-parse", "--verify", "HEAD^{commit}"): {output: performanceFixtureCommit},
		gitCallKey(worktree, "rev-parse", "--verify", "--quiet", performanceFixtureCommit+"^1"): {
			output: performanceFixtureParent,
		},
	})
	ahra := filepath.Join(test.TempDir(), "ahra")
	if writeError := executable_testing.WriteFile(ahra, []byte(measureAhra), 0o755); writeError != nil {
		test.Fatal(writeError)
	}
	fixture.environment = append(
		outsideThePool(os.Environ()),
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"),
		homeVariable+"="+privatePool(test),
		tokensVariable+"=2",
		loomStandInVariable+"="+ahra,
		"MEASURE_REPLIES="+fixture.replies,
	)
	return fixture
}

// measuring runs `cohere-dev measure` in the fixture's worktree with environment added, and returns the commit it
// measures, everything it said, every call the stand-in ahra took and how it ended.
func (fixture *performanceFixture) measuring(environment ...string) (string, string, string, error) {
	fixture.test.Helper()
	measure := exec.Command(fixture.wrapper, "measure")
	measure.Dir, measure.Env = fixture.worktree, append(fixture.environment, environment...)
	output, measureError := measure.CombinedOutput()
	return performanceFixtureCommit, string(output),
		string(readMaybeMissing(fixture.test, filepath.Join(fixture.replies, "calls"))), measureError
}

// performanceCleanSummary is what a stand-in for cohere on the tree prints: a clean run, so the gate passes.
const performanceCleanSummary = `{"kind":"summary","schemaVersion":1,"label":".","verdict":"pass","findings":0,` +
	`"typeErrors":0,"gaps":{"programFiles":0,"crashedFiles":0,"formattingNotChecked":false,"crashes":[]}}`

// performanceMainBinary is the digest of the binary main's record before the landing measured, another program's.
const performanceMainBinary = "0f1e2d3c4b5a69788796a5b4c3d2e1f00f1e2d3c4b5a69788796a5b4c3d2e1f0"

// noBaselineNote is the note of a measurement handed no baseline.
const noBaselineNote = "no baseline was handed (COHERE_PERFORMANCE_BASELINE unset), so nothing is compared"

// performanceFixtureBinary is the digest the stand-in Shackler says her binary has.
const performanceFixtureBinary = "5f0c3a9e1d2b4c6a8e0f1a3b5c7d9e1f2a4b6c8d0e2f4a6b8c0d2e4f6a8b0c2d"

// shacklerSays is everything the stand-in Shackler prints for a measurement, `COMMIT` the commit the remote names:
// a gap's own quiet line among the script's, where her modules came from, which the reading passes over, her machine,
// the cold rounds at the root with walls coldWalls, deeafbf4's, which find 7 things there and exit 1, as an older tree
// may, and the warm and timeline rows, each with its fills.
// Each run's user is four times its wall and its system time a tenth of it, and each walks 120 files at the root and
// 95 at deeafbf4, its summary counting the findings it printed.
func shacklerSays(coldWalls []int64) string {
	var said strings.Builder
	say := func(format string, arguments ...any) {
		fmt.Fprintf(&said, performanceMarker+format+"\n", arguments...)
	}
	// own and walls are the runs' CPU and wall, for the samples the stand-in says of her CPU across them.
	own, walls := int64(0), int64(0)
	run := func(mode string, tree string, round string, wall int64, exit int, findings int) {
		own, walls = own+4*wall+wall/10, walls+wall
		filesWalked := 120
		if tree == performanceReferenceTree {
			filesWalked = 95
		}
		say("run %s %s %s %d %d %d %d %d %d %d", mode, tree, round, wall, 4*wall, wall/10, exit, findings,
			filesWalked, findings)
	}
	said.WriteString("quiet: load 0.89 0.89 1.28\n")
	say("phase mirror 312")
	say("phase lay 4108")
	say("phase toolchain 2950")
	say("modules the box's laid set at /opt/loom-tools/gomod-cohere, offline")
	say("phase modules 640")
	say("phase build 11870")
	say("tested COMMIT on darwin/arm64")
	say("binary %s", performanceFixtureBinary)
	say("machine 12 Apple M2 Max")
	say("go go1.27.1")
	say("load before 0.89 0.91 1.28")
	say("top before 175 _windowserver 15.0 WindowServer")
	run("cold", "root", "fill", 15000, 0, 0)
	run("cold", "root", "fill", 10100, 0, 0)
	for round, wall := range coldWalls {
		run("cold", "root", fmt.Sprint(round+1), wall, 0, 0)
	}
	say("phase cold-root 54800")
	run("cold", performanceReferenceTree, "fill", 4600, 1, 7)
	run("cold", performanceReferenceTree, "fill", 4300, 1, 7)
	run("cold", performanceReferenceTree, "1", 4200, 1, 7)
	run("cold", performanceReferenceTree, "2", 4000, 1, 7)
	say("phase cold-deeafbf4 17100")
	run("warm", "root", "fill", 9000, 0, 0)
	for round := 1; round <= performanceWarmRounds; round++ {
		run("warm", "root", fmt.Sprint(round), 800, 0, 0)
	}
	say("phase warm-root 9800")
	run("timeline", "root", "1", 9900, 0, 0)
	say("phase timeline-root 9900")
	say(`timeline {"kind":"timeline","stamps":[{"label":"main.begin","wallMicroseconds":12,` +
		`"userMicroseconds":0,"systemMicroseconds":0},{"label":"host.listing.end","wallMicroseconds":812345,` +
		`"userMicroseconds":0,"systemMicroseconds":0},{"build":"windows/amd64","label":"builds.end",` +
		`"wallMicroseconds":1000,"userMicroseconds":0,"systemMicroseconds":0},{"label":"handover.end",` +
		`"wallMicroseconds":5100499,"userMicroseconds":0,"systemMicroseconds":0},{"label":"builds.end",` +
		`"wallMicroseconds":6200500,"userMicroseconds":0,"systemMicroseconds":0},{"label":"run.end",` +
		`"wallMicroseconds":9700000,"userMicroseconds":0,"systemMicroseconds":0}]}`)
	say("%s", quietCpu(own, walls))
	say("load after 1.10 0.95 1.27")
	return said.String()
}

// quietCpu is the cpu line of a box of 12 cores nothing else ran on while the runs ran, whose CPU own and wall walls
// in milliseconds, but half a core of others: samples of 2 seconds across the runs, each idle share the whole
// percent iostat would say.
func quietCpu(own int64, walls int64) string {
	return cpuLine(12, own, walls, 0.5)
}

// cpuLine is the cpu line of a box of cores whose runs used own milliseconds of CPU over walls, while other processes
// used others of her cores.
func cpuLine(cores int, own int64, walls int64, others float64) string {
	samples := int(walls/2000) + 1
	window := float64(samples) * 2
	busy := float64(own)/1000 + others*window
	idle := math.Round(100 - 100*busy/(float64(cores)*window))
	return "cpu every 2" + strings.Repeat(fmt.Sprintf(" %.0f", idle), samples)
}

// performanceSpreadOf is a spread from its median, least and most.
func performanceSpreadOf(median int64, least int64, most int64) performanceSpread {
	return performanceSpread{Median: median, Minimum: least, Maximum: most}
}

// previousPerformance is main's last landed record before the landing, measured at commit on the machine named, its
// cold root row's wall and user given and every other row the stand-in's own, so only that row can move.
func previousPerformance(test *testing.T, commit string, machine string, wall performanceSpread,
	user performanceSpread) performanceFile {
	test.Helper()
	measurement, problem := readPerformance([]byte(strings.ReplaceAll(shacklerSays([]int64{9700, 9800, 9900}),
		"COMMIT", commit)), commit, nil)
	if problem != "" {
		test.Fatal(problem)
	}
	file := performanceFileOf(measurement, commit, "", time.Unix(0, 0))
	file.Machine.Name = machine
	if machine != performanceBox {
		file.Machine.Cpu, file.Machine.Cores = "Apple M1", 8
	}
	file.Checks.Cold.Root.Wall, file.Checks.Cold.Root.User = wall, user
	// main's binary was another program than the one being landed, as a landing that changes cohere builds.
	file.Tools.Binary = performanceMainBinary
	file.Note = noBaselineNote
	return file
}

// copiedRecord is record with checks of its own, so a test changing them leaves record's as they were.
func copiedRecord(record performanceFile) performanceFile {
	checks := *record.Checks
	record.Checks = &checks
	return record
}

// baselineSetting is performanceBaselineVariable holding record, as Loom hands it: its JSON in base64.
func baselineSetting(test *testing.T, record performanceFile) string {
	test.Helper()
	contents, renderError := renderPerformance(record)
	if renderError != nil {
		test.Fatal(renderError)
	}
	return performanceBaselineVariable + "=" + base64.StdEncoding.EncodeToString(contents)
}

// sameBinaryPerformance is a previous record with its binary the one the stand-in Shackler says she built, as main's
// record reads before a landing that changed nothing cohere compiles.
func sameBinaryPerformance(record performanceFile) performanceFile {
	record.Tools.Binary = performanceFixtureBinary
	return record
}

// uncountedPerformance is a previous record as main's records read before each row recorded what it checked.
func uncountedPerformance(test *testing.T, record performanceFile) performanceFile {
	test.Helper()
	uncounted := copiedRecord(record)
	uncounted.Checks.Cold.Root.Checked, uncounted.Checks.Cold.Deeafbf4.Checked = nil, nil
	uncounted.Checks.Warm.Root.Checked = nil
	rendered, renderError := renderPerformance(uncounted)
	if renderError != nil {
		test.Fatal(renderError)
	}
	if strings.Contains(string(rendered), `"checked"`) {
		test.Fatalf("a record with no checked counts still records some:\n%s", rendered)
	}
	return uncounted
}

// checkMeasuredRecord checks that record is the stand-in Shackler's measurement of commit, whose first parent is
// parent: its numbers as medians with their ranges, her load before and after, what others used of her during it,
// that she was held quiet, the build, the timeline's areas and what each row checked.
func checkMeasuredRecord(test *testing.T, record performanceFile, commit string, parent string) {
	test.Helper()
	if record.Checks == nil {
		test.Fatalf("the record holds no checks: %+v", record)
	}
	cold, warm := record.Checks.Cold, record.Checks.Warm
	// The stand-in's samples say half a core of others, read to the whole percent iostat says, so within a fifth.
	if others := record.Machine.OthersCores; others == nil || *others < 0.3 || *others > 0.7 {
		test.Errorf("the record's others are %v, want about half a core", others)
	}
	machine := record.Machine
	machine.OthersCores = nil
	for _, check := range []struct {
		what      string
		got, want any
	}{
		{"commit", record.Commit, commit},
		{"parent", record.Parent, parent},
		{"measured", record.Measured, true},
		{"skipped", record.Skipped, ""},
		{"cold root wall", cold.Root.Wall, performanceSpreadOf(9800, 9700, 9900)},
		{"cold root user", cold.Root.User, performanceSpreadOf(39200, 38800, 39600)},
		{"cold root sys", cold.Root.System, performanceSpreadOf(980, 970, 990)},
		{"cold deeafbf4 wall", cold.Deeafbf4.Wall, performanceSpreadOf(4100, 4000, 4200)},
		{"warm root wall", warm.Root.Wall, performanceSpreadOf(800, 800, 800)},
		{"cold root checked", cold.Root.Checked, &performanceChecked{Files: 120, Findings: 0}},
		{"cold deeafbf4 checked", cold.Deeafbf4.Checked, &performanceChecked{Files: 95, Findings: 7}},
		{"warm root checked", warm.Root.Checked, &performanceChecked{Files: 120, Findings: 0}},
		{"rounds", record.Checks.Rounds, performanceRounds{Cold: performanceColdRounds,
			Deeafbf4: performanceReferenceRounds, Warm: performanceWarmRounds}},
		{"timeline", record.Checks.Timeline.Root,
			performanceTimeline{Listing: 812, Handover: 5100, Builds: 6201, Run: 9700}},
		{"machine", fmt.Sprint(machine), fmt.Sprint(performanceMachine{Name: "Shackler",
			Cpu: "Apple M2 Max", Cores: 12, LoadBefore: []float64{0.89, 0.91, 1.28},
			LoadAfter: []float64{1.1, 0.95, 1.27}, HeldQuiet: true})},
		{"tools", record.Tools, performanceTools{Cohere: shortCommit(commit) +
			" CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w', darwin/arm64, on a cache " +
			"the box kept", Go: "go1.27.1", Binary: performanceFixtureBinary}},
		{"schema", record.Schema, 3},
	} {
		if fmt.Sprint(check.got) != fmt.Sprint(check.want) {
			test.Errorf("the record's %s is %+v, want %+v", check.what, check.got, check.want)
		}
	}
}

// performancePreviousCommit is the commit a previous record names, as main's last landed record.
const performancePreviousCommit = "1111111111111111111111111111111111111111"

// plantRecordFile commits a Performance.jsonc to the fixture's main before a landing, as main held one until
// #6v8r4nn, and returns its blob: nothing a landing does writes or removes it any more, so the tree that lands carries
// it unchanged.
func plantRecordFile(fixture *repositoryFixture) string {
	fixture.test.Helper()
	writeFixtureFile(fixture.test, filepath.Join(fixture.repository, "Performance.jsonc"), "{\"schema\": 3}\n")
	fixture.git(fixture.repository, "add", "Performance.jsonc")
	fixture.git(fixture.repository, "commit", "-q", "-m", "main's record as it was kept")
	return fixture.git(fixture.repository, "rev-parse", "main:Performance.jsonc")
}

// A measurement (#6wnsnq2): the push puts the commit in Loom's feed, Shackler's gap runs the script on it, and its note
// reads against the baseline performanceBaselineVariable holds: none says none was handed, overlapping ranges read
// level, disjoint ones moved, another machine is a line of its own, never compared, and a record with no checked counts
// says so and compares its times. The record says the note, and what each phase cost is said beside it.
func TestAMeasurementOnShacklerSaysItsNote(test *testing.T) {
	test.Parallel()
	level := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	moved := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(12000, 11900, 12100), performanceSpreadOf(48000, 47600, 48400))
	sameBinary, uncounted := sameBinaryPerformance(moved), uncountedPerformance(test, level)
	otherMachine := previousPerformance(test, performancePreviousCommit, "Marin",
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	for _, testCase := range []struct {
		name     string
		previous *performanceFile
		note     string
	}{
		{name: "no baseline", note: noBaselineNote},
		{
			name:     "overlapping ranges read level",
			previous: &level,
			note: "against 11111111: cold root wall level (9800 ms, was 9850), user level (39200 ms, was 39000); " +
				"cold deeafbf4 wall level (4100 ms, was 4100), user level (16400 ms, was 16400); " +
				"warm root wall level (800 ms, was 800), user level (3200 ms, was 3200)",
		},
		{
			name:     "disjoint ranges read moved",
			previous: &moved,
			note: "against 11111111: cold root wall faster by 2200 ms, 18%, ranges apart (9800 ms, was 12000), " +
				"user faster by 8800 ms, 18%, ranges apart (39200 ms, was 48000); cold deeafbf4 wall level",
		},
		{
			name:     "the same binary reads as the box's drift",
			previous: &sameBinary,
			note: "against 11111111, the same binary (sha256 5f0c3a9e1d2b), so no change to cohere and any " +
				"difference is the box's: cold root wall drifted down by 2200 ms, 18%, the box's ranges apart " +
				"(9800 ms, was 12000), user drifted down by 8800 ms, 18%, the box's ranges apart (39200 ms, was " +
				"48000); cold deeafbf4 wall level",
		},
		{
			name:     "another machine reads as its own line",
			previous: &otherMachine,
			note: "measured on Shackler (Apple M2 Max, 12 cores), and main's at 11111111 on Marin (Apple M1, " +
				"8 cores): another machine, so not compared",
		},
		{
			name:     "a record with no checked counts says so and compares",
			previous: &uncounted,
			note: "against 11111111: main's record holds no checked counts; cold root wall level (9800 ms, was " +
				"9850), user level (39200 ms, was 39000); cold deeafbf4 wall level",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fixture := newPerformanceFixture(test)
			environment := []string{}
			if testCase.previous != nil {
				environment = append(environment, baselineSetting(test, *testCase.previous))
			}
			writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"),
				shacklerSays([]int64{9900, 9700, 9800}))
			commit, output, calls, measureError := fixture.measuring(environment...)
			if measureError != nil {
				test.Fatalf("the measurement failed (%v):\n%s", measureError, output)
			}
			remote, readError := os.ReadFile(filepath.Join(fixture.replies, performanceBox+".remote"))
			if readError != nil {
				test.Fatal(readError)
			}
			found := regexp.MustCompile(`^echo ([A-Za-z0-9+/=]+) \| base64 -d \| bash -s -- (.*)$`).
				FindSubmatch(remote)
			if found == nil {
				test.Fatalf("the gap's remote is not the encoded script and its arguments:\n%s", remote)
			}
			if !strings.Contains(output, testCase.note) {
				test.Errorf("the record does not say the note %q:\n%s", testCase.note, output)
			}
			// The commit's first parent is git's answer, so the record names the one it was handed.
			if !strings.Contains(output, `"parent": "`+performanceFixtureParent+`"`) {
				test.Errorf("the record does not name the parent %s:\n%s", performanceFixtureParent, output)
			}
			if !strings.Contains(output, "Shackler measured "+shortCommit(commit)+" in ") ||
				!strings.Contains(output, ": mirror 0.3s, lay 4.1s, toolchain 3.0s, modules 0.6s, build 11.9s, "+
					"cold-root 54.8s, cold-deeafbf4 17.1s, warm-root 9.8s, timeline-root 9.9s") {
				test.Errorf("the measurement does not say what each phase cost:\n%s", output)
			}
			for _, want := range []string{
				"loom push --feed " + commit + " --repository cohere",
				"loom gap --box Shackler",
				"loom gap --box Shackler --within 30m -- ssh Shackler " + string(remote),
			} {
				if !slices.Contains(strings.Split(calls, "\n"), want) {
					test.Errorf("ahra was not asked %q:\n%s", want, calls)
				}
			}
			script, decodeError := base64.StdEncoding.DecodeString(string(found[1]))
			if decodeError != nil {
				test.Fatal(decodeError)
			}
			if string(script) != performanceScript || string(found[2]) != fmt.Sprintf("%s %s %d %d %d %d",
				commit, performanceReference, performanceFills, performanceColdRounds,
				performanceReferenceRounds, performanceWarmRounds) {
				test.Errorf("the gap ran another script, or handed it %q", found[2])
			}
		})
	}
}

// A measurement's fixture never reads the baseline of the process that runs the tests (#6v8r4nn): the integrate job
// that runs them is handed main's real record in performanceBaselineVariable, and outsideThePool strips it, so a
// measurement handed none says none was handed.
// Not parallel: it sets the variable in this process with test.Setenv, which the fixture's environment starts from.
func TestAMeasurementNeverReadsTheTestsOwnBaseline(test *testing.T) {
	test.Setenv(performanceBaselineVariable, strings.TrimPrefix(baselineSetting(test, previousPerformance(test,
		performancePreviousCommit, performanceBox, performanceSpreadOf(9850, 9600, 10000),
		performanceSpreadOf(39000, 38000, 40000))), performanceBaselineVariable+"="))
	fixture := newPerformanceFixture(test)
	writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"),
		shacklerSays([]int64{9900, 9700, 9800}))
	_, output, _, measureError := fixture.measuring()
	if measureError != nil {
		test.Fatalf("the measurement failed (%v):\n%s", measureError, output)
	}
	if !strings.Contains(output, noBaselineNote) {
		test.Errorf("the measurement read a baseline it was never handed:\n%s", output)
	}
}

// Shackler held: the measurement waits in line, saying on every wait whose claim it waits behind and since when, in
// her claim's own words, reads her claim again, never runs a gap of its own beside the holder's, and once
// COHERE_DEV_PERFORMANCE_WAIT has passed refuses, naming the holder.
func TestAMeasurementWaitsForShacklerAndRefusesOnceTheWaitPasses(test *testing.T) {
	test.Parallel()
	fixture := newPerformanceFixture(test)
	claim := "Shackler's hand gap is claimed by system_cohere_go_codebase pair 7, since 01:09Z (14 minutes ago), " +
		"until 01:24Z"
	writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".held"), "no gap:\n  "+claim+"\n")
	// A wait shorter than one read, so the case reads the same at any load: her claim is still read twice.
	_, output, calls, measureError := fixture.measuring(performanceWaitVariable + "=1ms")
	if measureError == nil {
		test.Fatalf("a measurement Shackler never ran ended cleanly:\n%s", output)
	}
	for _, want := range []string{
		"cohere-dev: Shackler is held: " + claim + ", exit status 1; the measurement waits in line, reading her " +
			"claim again in ",
		"no measurement from Shackler: Shackler stayed held through ",
		" of waiting: " + claim,
	} {
		if !strings.Contains(output, want) {
			test.Errorf("the measurement does not say %q:\n%s", want, output)
		}
	}
	reads := 0
	for _, line := range strings.Split(calls, "\n") {
		if line == "loom gap --box Shackler" {
			reads++
		}
		if strings.HasPrefix(line, "loom gap --box Shackler --within") {
			test.Errorf("a gap ran on Shackler while another held her: %s", line)
		}
	}
	if reads < 2 {
		test.Errorf("her claim was read %d times, want at least 2, a wait between:\n%s", reads, calls)
	}
}

// A measurement that fails is refused in the box's words: the script's own refusal, a run at the root that found
// something the gate never did, a run at deeafbf4 that crashed, a gap that ended badly with no refusal said, a row
// whose rounds checked different files or findings, a run whose summary counts other findings than it printed, and a
// run line that doesn't say what it checked.
func TestAMeasurementThatFailsIsRefused(test *testing.T) {
	test.Parallel()
	passing := shacklerSays([]int64{9900, 9700, 9800})
	for _, testCase := range []struct {
		name string
		run  string
		exit string
		said string
	}{
		{
			name: "the box refuses",
			run:  performanceRefusedMarker + "cohere didn't build at COMMIT: undefined: cohere\n",
			exit: "1",
			said: "Shackler refused to measure it: cohere didn't build at ",
		},
		{
			name: "a finding at the root",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0\n",
				"run cold root 2 9700 38800 970 1 3 120 3\n", 1),
			said: "Shackler's cold run at root, round 2, exited 1 with 3 findings",
		},
		{
			name: "deeafbf4 crashed",
			run: strings.Replace(passing, "run cold deeafbf4 1 4200 16800 420 1 7 95 7\n",
				"run cold deeafbf4 1 4200 16800 420 3 0 95 0\n", 1),
			said: "Shackler's cold run at deeafbf4, round 1, exited 3 with 0 findings",
		},
		{
			name: "rounds that walked different files",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0\n",
				"run cold root 2 9700 38800 970 0 0 118 0\n", 1),
			said: "Shackler's cold row at root checked 120 files and 0 findings in round 1, and 118 files and 0 " +
				"findings in round 2, so its rounds measured different things",
		},
		{
			name: "rounds that found different things",
			run: strings.Replace(passing, "run cold deeafbf4 2 4000 16000 400 1 7 95 7\n",
				"run cold deeafbf4 2 4000 16000 400 1 6 95 6\n", 1),
			said: "Shackler's cold row at deeafbf4 checked 95 files and 7 findings in round 1, and 95 files and 6 " +
				"findings in round 2, so its rounds measured different things",
		},
		{
			name: "a summary that counts other findings",
			run: strings.Replace(passing, "run warm root 1 800 3200 80 0 0 120 0\n",
				"run warm root 1 800 3200 80 0 0 120 2\n", 1),
			said: "Shackler's warm run at root, round 1, printed 0 findings and its summary counts 2",
		},
		{
			name: "a run line that doesn't say what it checked",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0\n",
				"run cold root 2 9700 38800 970 0 0\n", 1),
			said: `Shackler's run line "cold root 2 9700 38800 970 0 0" doesn't read as a row`,
		},
		{
			name: "a binary with no digest",
			run:  strings.Replace(passing, "binary "+performanceFixtureBinary+"\n", "binary \n", 1),
			said: `Shackler's measurement said the binary's digest as "", not a sha256`,
		},
		{
			name: "a gap that ended badly",
			run:  "ssh: connect to host shackler: Connection refused\n",
			exit: "255",
			said: "Shackler's measurement ended exit status 255 (ssh: connect to host shackler: Connection refused",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fixture := newPerformanceFixture(test)
			writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"), testCase.run)
			if testCase.exit != "" {
				writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".exit"), testCase.exit)
			}
			_, output, _, measureError := fixture.measuring()
			if measureError == nil {
				test.Fatalf("a measurement that failed ended cleanly:\n%s", output)
			}
			if !strings.Contains(output, "Shackler's measurement refused: "+testCase.said) {
				test.Errorf("the measurement does not refuse saying %q:\n%s", testCase.said, output)
			}
		})
	}
}

// A tree with no command/cohere has no cohere to measure, and says so in the sentence its landing carries; a tree
// with one has one to measure; and a tree git can't read is refused with exit 1, measuring nothing. What each commit's
// tree records at command/cohere is git's recorded answer.
// Not parallel: it writes the package-wide streams.
func TestATreeWithNoCohereHasNothingToMeasure(test *testing.T) {
	worktree := "/the/worktree"
	bare, measured, unreadable := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("c", 40)
	git := recordedGit(test, map[string]gitAnswer{
		gitCallKey(worktree, "ls-tree", bare, "--", "command/cohere"): {},
		gitCallKey(worktree, "ls-tree", measured, "--", "command/cohere"): {
			output: "040000 tree " + strings.Repeat("d", 40) + "\tcommand/cohere",
		},
		gitCallKey(worktree, "ls-tree", unreadable, "--", "command/cohere"): {
			output: "fatal: not a tree object",
			exit:   128,
		},
	})
	said, measurable, code := cohereToMeasure(git, worktree, bare)
	if measurable || code != 0 || said != "Nothing measured: "+shortCommit(bare)+" has no command/cohere, so there "+
		"is no cohere to time." {
		test.Errorf("a tree with no cohere read %q, measurable %t, exit %d", said, measurable, code)
	}
	if said, measurable, code := cohereToMeasure(git, worktree, measured); !measurable || code != 0 || said != "" {
		test.Errorf("a tree with a cohere read %q, measurable %t, exit %d", said, measurable, code)
	}
	refusal := capturedErrors(func() {
		said, measurable, code = cohereToMeasure(git, worktree, unreadable)
	})
	if measurable || code != 1 || said != "" || !strings.Contains(refusal, "reading whether there is a cohere to "+
		"measure: reading command/cohere at cccccccc") {
		test.Errorf("a tree git can't read read %q, measurable %t, exit %d, saying:\n%s", said, measurable, code,
			refusal)
	}
}

// A measurement's wait in line is a setting, as Go writes a duration: 2 hours unless it says, and refused when it is
// no wait.
func TestAMeasurementsWaitIsASetting(test *testing.T) {
	test.Parallel()
	for setting, want := range map[string]time.Duration{"": 2 * time.Hour, "90m": 90 * time.Minute, "2s": 2 *
		time.Second, "never": 0, "0s": 0, "-1m": 0} {
		wait, waitError := waitSetting(performanceWaitVariable, setting, performanceWaitDefault)
		if wait != want || (want == 0) != (waitError != nil) {
			test.Errorf("%s=%q read as %s, %v; want %s", performanceWaitVariable, setting, wait, waitError, want)
		}
	}
}

// The note's other lines: another build and another shape of measurement are each a line of their own, a row that
// checked other files or findings than main's same row is a line of its own while the rows that checked the same
// compare, a baseline that doesn't read is named, never compared, and so is one that measured nothing, one of another
// schema, even with no checks, and one taken on a box that wasn't quiet, as the seed was, or that says no load. A
// level range touching the old one at its edge is level, and moved says by how much of the old median.
func TestThePerformanceNoteComparesOnlyLikeWithLike(test *testing.T) {
	test.Parallel()
	measurement, problem := readPerformance([]byte(strings.ReplaceAll(shacklerSays([]int64{9700, 9800, 9900}),
		"COMMIT", performancePreviousCommit)), performancePreviousCommit, nil)
	if problem != "" {
		test.Fatal(problem)
	}
	current := performanceFileOf(measurement, performancePreviousCommit, "", time.Unix(0, 0))
	otherBuild, otherShape, otherChecked := copiedRecord(current), copiedRecord(current), copiedRecord(current)
	sameBinary, otherBinary := copiedRecord(current), copiedRecord(current)
	otherBuild.Tools.Go = "go1.27.2"
	otherShape.Checks.Rounds.Cold = 5
	// A baseline that measured nothing, as a landing on a loaded box records, has no numbers to compare.
	skipped := current
	skipped.Measured, skipped.Checks, skipped.Skipped = false, nil, "Shackler wasn't quiet"
	// A record written before keys were spelled whole, schema 1, reads as another shape, its min and max never read,
	// and so does one of schema 2, which names its numbers engine and so holds no checks of schema 3's.
	oldSpelling, schemaTwo := current, current
	oldSpelling.Schema = 1
	schemaTwo.Schema, schemaTwo.Checks = 2, nil
	// The seed of Loom's series, a7867bf3 as main's Performance.jsonc held it, measured at a one-minute load of 12.57
	// before and 11.46 after on 16 cores, and a record that says no load at all.
	seed, unloaded := copiedRecord(current), copiedRecord(current)
	seed.Commit = "a7867bf3b8c3dc52884fe2ced31409a554d286d6"
	seed.Machine = performanceMachine{Name: performanceBox, Cpu: "Apple M3 Max", Cores: 16,
		LoadBefore: []float64{12.57, 5.45, 3.33}, LoadAfter: []float64{11.46, 6.23, 3.74}, HeldQuiet: true}
	unloaded.Machine.LoadBefore, unloaded.Machine.LoadAfter = nil, nil
	otherChecked.Checks.Cold.Deeafbf4.Checked = &performanceChecked{Files: 2210, Findings: 1100}
	otherChecked.Tools.Binary = performanceMainBinary
	// main's record measured the same binary a little faster at the root, and another binary just the same.
	sameBinary.Checks.Cold.Root.Wall = performanceSpreadOf(9500, 9450, 9550)
	otherBinary.Checks.Cold.Root.Wall = sameBinary.Checks.Cold.Root.Wall
	otherBinary.Tools.Binary = performanceMainBinary
	for _, row := range []struct {
		name     string
		previous performanceFile
		unread   string
		want     string
	}{
		{"another build", otherBuild, "", "built as CGO_ENABLED=0 go build -trimpath -buildvcs=false " +
			"-ldflags='-s -w', darwin/arm64, on a cache the box kept with go1.27.1, and main's at 11111111 as " +
			"CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w', darwin/arm64, on a cache the box " +
			"kept with go1.27.2: another build, so not compared"},
		{"another shape", otherShape, "", fmt.Sprintf("main's at 11111111 was measured in another shape (schema 3, "+
			"rounds 5/2/%d), so not compared", performanceWarmRounds)},
		{"the old spelling", oldSpelling, "", fmt.Sprintf("main's at 11111111 was measured in another shape "+
			"(schema 1, rounds %d/%d/%d), so not compared", performanceColdRounds, performanceReferenceRounds,
			performanceWarmRounds)},
		{"a baseline that doesn't read", current, "unexpected end of JSON input", "the baseline record didn't " +
			"read (unexpected end of JSON input), so nothing is compared"},
		{"a schema 2 record with no checks", schemaTwo, "", "main's at 11111111 was measured in another shape " +
			"(schema 2), so not compared"},
		{"the seed, measured on a loaded box", seed, "", "main's record at a7867bf3 was measured on a box its " +
			"record doesn't show as quiet (her one-minute load 12.57 before and 11.46 after on 16 cores, where a " +
			"quiet box stays at or under 4.00), so nothing is compared"},
		{"a record that says no load", unloaded, "", "main's record at 11111111 was measured on a box its record " +
			"doesn't show as quiet (her record says no one-minute load before, nothing of what ran during it, or no " +
			"cores, so she can't be read as quiet), so nothing is compared"},
		{"a baseline that measured nothing", skipped, "", "main's record at 11111111 measured nothing (Shackler " +
			"wasn't quiet), so nothing is compared"},
		{"a row that checked otherwise", otherChecked, "", "against 11111111: cold root wall level (9800 ms, was " +
			"9800), user level (39200 ms, was 39200); cold deeafbf4 checked 95 files and 7 findings, and main's 2210 " +
			"and 1100, so not compared; warm root wall level (800 ms, was 800), user level (3200 ms, was 3200)"},
		{"the same binary", sameBinary, "", "against 11111111, the same binary (sha256 5f0c3a9e1d2b), so no change " +
			"to cohere and any difference is the box's: cold root wall drifted up by 300 ms, 3%, the box's " +
			"ranges apart (9800 ms, was 9500), user level (39200 ms, was 39200); cold deeafbf4 wall level (4100 ms, " +
			"was 4100), user level (16400 ms, was 16400); warm root wall level (800 ms, was 800), user level (3200 " +
			"ms, was 3200)"},
		{"another binary", otherBinary, "", "against 11111111: cold root wall slower by 300 ms, 3%, ranges apart " +
			"(9800 ms, was 9500), user level (39200 ms, was 39200); cold deeafbf4 wall level (4100 ms, was 4100), " +
			"user level (16400 ms, was 16400); warm root wall level (800 ms, was 800), user level (3200 ms, was 3200)"},
	} {
		if note := performanceNote(current, performanceBaseline{record: row.previous, found: true,
			unread: row.unread}); note != row.want {
			test.Errorf("%s: the note reads\n%s\nwant\n%s", row.name, note, row.want)
		}
	}
	for _, row := range []struct {
		now, before performanceSpread
		want        string
	}{
		{performanceSpreadOf(100, 90, 110), performanceSpreadOf(120, 110, 130), "level (100 ms, was 120)"},
		{performanceSpreadOf(100, 90, 109), performanceSpreadOf(120, 110, 130),
			"faster by 20 ms, 17%, ranges apart (100 ms, was 120)"},
		{performanceSpreadOf(150, 140, 160), performanceSpreadOf(120, 110, 130),
			"slower by 30 ms, 25%, ranges apart (150 ms, was 120)"},
	} {
		if said := spreadCompared(row.now, row.before); said != row.want {
			test.Errorf("%+v against %+v reads %q, want %q", row.now, row.before, said, row.want)
		}
	}
}

//go:build unix

package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/internal/testing/executable_testing"
	"github.com/system-inc/cohere/internal/testing/needs"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	measuresettings "github.com/system-inc/cohere/steward"
)

// performanceFixture is `steward measure` run in a worktree that holds no repository: git answers from a recorded
// git on the child's `PATH` (recordedGitOnPath), only what measure asks of it, and ahra is stood in for by measureAhra,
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
  echo "Loom's feed cohere.git holds it"; exit 0 ;;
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

// newPerformanceFixture makes the fixture, its worktree's repository holding the reference's tag at the commit
// Measure.jsonc names (measuredReference). measured says whether its measurement goes through, which alone reads the
// commit's first parent for the record: a recorded answer the run never asks for fails the test (recordedGitOnPath).
func newPerformanceFixture(test *testing.T, measured bool) *performanceFixture {
	test.Helper()
	return newPerformanceFixtureTagged(test, measured, gitAnswer{output: measuredReference(test).Commit})
}

// newPerformanceFixtureTagged makes the fixture with tag git's answer to the read of the reference's tag. Only a tag
// that peels to the commit Measure.jsonc names has the reference's own `.gitmodules` read after it: no `.gitmodules`,
// and a root holding nothing, so its compiler's place is typescript_submodule.Path.
func newPerformanceFixtureTagged(test *testing.T, measured bool, tag gitAnswer) *performanceFixture {
	test.Helper()
	reference := measuredReference(test)
	worktree, resolveError := filepath.EvalSymlinks(test.TempDir())
	if resolveError != nil {
		test.Fatal(resolveError)
	}
	fixture := &performanceFixture{test: test, wrapper: cohereDevBinary(test), worktree: worktree,
		replies: test.TempDir()}
	bin := test.TempDir()
	answers := map[string]gitAnswer{
		gitCallKey(worktree, "rev-parse", "--show-toplevel"):           {output: worktree},
		gitCallKey(worktree, "rev-parse", "--verify", "HEAD^{commit}"): {output: performanceFixtureCommit},
		// Where the commit holds TypeScript, read and checked before Shackler is asked: no .gitmodules, and a root
		// holding nothing, so no compiler to copy.
		gitCallKey(worktree, "-C", worktree, "ls-tree", performanceFixtureCommit, "--", ".gitmodules"):   {},
		gitCallKey(worktree, "-C", worktree, "ls-tree", "-z", performanceFixtureCommit+"^{tree}"):        {},
		gitCallKey(worktree, "rev-parse", "--verify", "--quiet", "refs/tags/"+reference.Tag+"^{commit}"): tag,
	}
	if tag.exit == 0 && tag.output == reference.Commit {
		for _, arguments := range [][]string{
			{"-C", worktree, "ls-tree", reference.Commit, "--", ".gitmodules"},
			{"-C", worktree, "ls-tree", "-z", reference.Commit + "^{tree}"},
		} {
			answers[gitCallKey(worktree, arguments...)] = gitAnswer{}
		}
	}
	if measured {
		answers[gitCallKey(worktree, "rev-parse", "--verify", "--quiet", performanceFixtureCommit+"^1")] = gitAnswer{
			output: performanceFixtureParent,
		}
	}
	recordedGitOnPath(test, bin, answers)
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

// measuring runs `steward measure` in the fixture's worktree with environment added, and returns the commit it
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
const noBaselineNote = "no baseline was handed (STEWARD_PREVIOUS_BASELINE and COHERE_PERFORMANCE_BASELINE unset), " +
	"so nothing is compared"

// performanceFixtureBinary is the digest the stand-in Shackler says her binary has.
const performanceFixtureBinary = "5f0c3a9e1d2b4c6a8e0f1a3b5c7d9e1f2a4b6c8d0e2f4a6b8c0d2e4f6a8b0c2d"

// shacklerSays is everything the stand-in Shackler prints for a measurement, `COMMIT` the commit the remote names:
// a gap's own quiet line among the script's, where her modules came from, which the reading passes over, her machine,
// the cold rounds at the root with walls coldWalls, the reference's, which find 7 things there and exit 1, as an older
// tree may, and the warm and timeline rows, each with its fills, the reference's phase named by the tag Measure.jsonc
// names. Each run's user is four times its wall and its system time a tenth of it, and each walks 120 files at the
// root and 95 at the reference, its summary counting the findings it printed.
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
	say("phase copy 4108")
	say("phase toolchain 2950")
	say("modules the box's installed set at /opt/loom-tools/gomod-cohere, offline")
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
	// Ignored: a Measure.jsonc that doesn't read leaves the tag empty here, and a test that reads the reference fails
	// naming why (measuredReference), as a measurement refuses at its reference before it reads what Shackler said.
	reference, _ := measuresettings.MeasureReference()
	say("phase cold-%s 17100", reference.Tag)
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
	reference := measuredReference(test)
	measurement, problem := readPerformance(machine, []byte(strings.ReplaceAll(shacklerSays([]int64{9700, 9800,
		9900}), "COMMIT", commit)), commit, reference.Tag, nil)
	if problem != "" {
		test.Fatal(problem)
	}
	file := performanceFileOf(measurement, commit, "", reference, time.Unix(0, 0))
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
	uncounted.Checks.Cold.Root.Checked, uncounted.Checks.Cold.Reference.Checked = nil, nil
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

// checkMeasuredRecord checks that record is the measurement shacklerSays says, taken on box, of commit, whose first
// parent is parent, its reference copied at the commit reference: its numbers as medians with their ranges, the box's
// name, its load before and after, what others used of it during it, that it was held quiet, the build, the timeline's
// areas, what each row checked and the reference's tag and commit.
func checkMeasuredRecord(test *testing.T, record performanceFile, box string, commit string, parent string,
	reference string) {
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
		{"cold reference wall", cold.Reference.Wall, performanceSpreadOf(4100, 4000, 4200)},
		{"warm root wall", warm.Root.Wall, performanceSpreadOf(800, 800, 800)},
		{"cold root checked", cold.Root.Checked, &performanceChecked{Files: 120, Findings: 0}},
		{"cold reference checked", cold.Reference.Checked, &performanceChecked{Files: 95, Findings: 7}},
		{"warm root checked", warm.Root.Checked, &performanceChecked{Files: 120, Findings: 0}},
		{"rounds", record.Checks.Rounds, performanceRounds{Cold: performanceColdRounds,
			Reference: performanceReferenceRounds, Warm: performanceWarmRounds}},
		{"reference", record.Reference, &performanceReferenceRecord{Tag: measuredReference(test).Tag,
			Commit: reference}},
		{"timeline", record.Checks.Timeline.Root,
			performanceTimeline{Listing: 812, Handover: 5100, Builds: 6201, Run: 9700}},
		{"machine", fmt.Sprint(machine), fmt.Sprint(performanceMachine{Name: box,
			Cpu: "Apple M2 Max", Cores: 12, LoadBefore: []float64{0.89, 0.91, 1.28},
			LoadAfter: []float64{1.1, 0.95, 1.27}, HeldQuiet: true})},
		{"tools", record.Tools, performanceTools{Cohere: shortCommit(commit) +
			" CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w', darwin/arm64, on a cache " +
			"the box kept", Go: "go1.27.1", Binary: performanceFixtureBinary}},
		{"schema", record.Schema, 4},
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
	reference := measuredReference(test)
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
				"cold " + reference.Tag + " wall level (4100 ms, was 4100), user level (16400 ms, was 16400); " +
				"warm root wall level (800 ms, was 800), user level (3200 ms, was 3200)",
		},
		{
			name:     "disjoint ranges read moved",
			previous: &moved,
			note: "against 11111111: cold root wall faster by 2200 ms, 18%, ranges apart (9800 ms, was 12000), " +
				"user faster by 8800 ms, 18%, ranges apart (39200 ms, was 48000); cold " + reference.Tag + " wall " +
				"level",
		},
		{
			name:     "the same binary reads as the box's drift",
			previous: &sameBinary,
			note: "against 11111111, the same binary (sha256 5f0c3a9e1d2b), so no change to cohere and any " +
				"difference is the box's: cold root wall drifted down by 2200 ms, 18%, the box's ranges apart " +
				"(9800 ms, was 12000), user drifted down by 8800 ms, 18%, the box's ranges apart (39200 ms, was " +
				"48000); cold " + reference.Tag + " wall level",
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
				"9850), user level (39200 ms, was 39000); cold " + reference.Tag + " wall level",
		},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			fixture := newPerformanceFixture(test, true)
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
				!strings.Contains(output, ": mirror 0.3s, copy 4.1s, toolchain 3.0s, modules 0.6s, build 11.9s, "+
					"cold-root 54.8s, cold-"+reference.Tag+" 17.1s, warm-root 9.8s, timeline-root 9.9s") {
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
			if string(script) != performanceScript(reference.Tag) || string(found[2]) != fmt.Sprintf(
				"%s %s %d %d %d %d %s %s", commit, reference.Commit, performanceFills, performanceColdRounds,
				performanceReferenceRounds, performanceWarmRounds, typescript_submodule.Path,
				typescript_submodule.Path) {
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
	fixture := newPerformanceFixture(test, true)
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

// `steward measure` measures on Shackler whatever box it is run on: with the runner's variable naming Sun1, as in a
// shell a job of hers left behind, it still asks for Shackler's claim, runs its script in her gap, and names her in its
// lines and its record, never Sun1.
func TestTheMeasureVerbNamesShacklerWhateverBoxRunsIt(test *testing.T) {
	test.Parallel()
	fixture := newPerformanceFixture(test, true)
	writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"),
		shacklerSays([]int64{9900, 9700, 9800}))
	commit, output, calls, measureError := fixture.measuring(integrateJobBoxVariable + "=Sun1")
	if measureError != nil {
		test.Fatalf("the measurement failed (%v):\n%s", measureError, output)
	}
	asked := strings.Split(calls, "\n")
	if !slices.Contains(asked, "loom gap --box Shackler") || !slices.ContainsFunc(asked, func(call string) bool {
		return strings.HasPrefix(call, "loom gap --box Shackler --within 30m -- ssh Shackler ")
	}) {
		test.Errorf("ahra wasn't asked for Shackler's claim and then her gap:\n%s", calls)
	}
	for _, want := range []string{"steward: Shackler measured " + shortCommit(commit) + " in ",
		`"name": "Shackler"`} {
		if !strings.Contains(output, want) {
			test.Errorf("the measurement doesn't say %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "Sun1") || strings.Contains(calls, "Sun1") {
		test.Errorf("a measurement on Shackler names Sun1, asking %q:\n%s", calls, output)
	}
}

// Shackler held: the measurement waits in line, saying on every wait whose claim it waits behind and since when, in
// her claim's own words, reads her claim again, never runs a gap of its own beside the holder's, and once
// COHERE_DEV_PERFORMANCE_WAIT has passed refuses, naming the holder.
func TestAMeasurementWaitsForShacklerAndRefusesOnceTheWaitPasses(test *testing.T) {
	test.Parallel()
	fixture := newPerformanceFixture(test, false)
	claim := "Shackler's hand gap is claimed by system_cohere_go_codebase pair 7, since 01:09Z (14 minutes ago), " +
		"until 01:24Z"
	writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".held"), "no gap:\n  "+claim+"\n")
	// A wait shorter than one read, so the case reads the same at any load: her claim is still read twice.
	_, output, calls, measureError := fixture.measuring(performanceWaitVariable + "=1ms")
	if measureError == nil {
		test.Fatalf("a measurement Shackler never ran ended cleanly:\n%s", output)
	}
	for _, want := range []string{
		"steward: Shackler is held: " + claim + ", exit status 1; the measurement waits in line, reading her " +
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
// something the gate never did, named finding by finding when the script said them, a finding line that doesn't read,
// a run at the reference that crashed, a gap that ended badly with no refusal said, a row whose rounds checked
// different files or findings, a run whose summary counts other findings than it printed, and a run line that doesn't
// say what it checked.
func TestAMeasurementThatFailsIsRefused(test *testing.T) {
	test.Parallel()
	tag := measuredReference(test).Tag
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
			// The refusal names each finding the script said, its path from the tree's root, and counts the rest
			// (#4s7cnhq), so the owner never rebuilds the merge to see them.
			name: "a finding at the root, named",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0\n",
				"run cold root 2 9700 38800 970 1 3 120 3\n"+
					performanceMarker+`finding cold root 2 {"kind":"finding","file":"/scratch/root/command/a.go",`+
					`"line":12,"rule":"cohere-go/SA4006","message":"this value of x is never used"}`+"\n"+
					performanceMarker+`finding cold root 2 {"kind":"finding","file":"/scratch/root/internal/b.go",`+
					`"line":7,"rule":"cohere-go/U1000","message":"func helper is unused"}`+"\n", 1),
			said: "Shackler's cold run at root, round 2, exited 1 with 3 findings, and a measured run at the root " +
				"ends 0 with none, as the gate's did: command/a.go:12 cohere-go/SA4006 this value of x is never " +
				"used; internal/b.go:7 cohere-go/U1000 func helper is unused; and 1 more",
		},
		{
			name: "a finding line that doesn't read",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0\n",
				"run cold root 2 9700 38800 970 1 1 120 1\n"+performanceMarker+"finding cold root 2 {not json\n", 1),
			said: `Shackler's finding line "cold root 2 {not json" doesn't read as a run and a finding record`,
		},
		{
			name: "the reference crashed",
			run: strings.Replace(passing, "run cold reference 1 4200 16800 420 1 7 95 7\n",
				"run cold reference 1 4200 16800 420 3 0 95 0\n", 1),
			said: "Shackler's cold run at " + tag + ", round 1, exited 3 with 0 findings",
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
			run: strings.Replace(passing, "run cold reference 2 4000 16000 400 1 7 95 7\n",
				"run cold reference 2 4000 16000 400 1 6 95 6\n", 1),
			said: "Shackler's cold row at " + tag + " checked 95 files and 7 findings in round 1, and 95 " +
				"files and 6 findings in round 2, so its rounds measured different things",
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
			fixture := newPerformanceFixture(test, false)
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
	reference := measuredReference(test)
	measurement, problem := readPerformance(performanceBox, []byte(strings.ReplaceAll(shacklerSays([]int64{9700, 9800,
		9900}), "COMMIT", performancePreviousCommit)), performancePreviousCommit, reference.Tag, nil)
	if problem != "" {
		test.Fatal(problem)
	}
	current := performanceFileOf(measurement, performancePreviousCommit, "", reference, time.Unix(0, 0))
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
	otherChecked.Checks.Cold.Reference.Checked = &performanceChecked{Files: 2210, Findings: 1100}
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
		{"another shape", otherShape, "", fmt.Sprintf("main's at 11111111 was measured in another shape (schema 4, "+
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
			"9800), user level (39200 ms, was 39200); cold " + reference.Tag + " checked 95 files and 7 findings, " +
			"and main's 2210 and 1100, so not compared; warm root wall level (800 ms, was 800), user level (3200 ms, " +
			"was 3200)"},
		{"the same binary", sameBinary, "", "against 11111111, the same binary (sha256 5f0c3a9e1d2b), so no change " +
			"to cohere and any difference is the box's: cold root wall drifted up by 300 ms, 3%, the box's " +
			"ranges apart (9800 ms, was 9500), user level (39200 ms, was 39200); cold " + reference.Tag + " wall " +
			"level (4100 ms, was 4100), user level (16400 ms, was 16400); warm root wall level (800 ms, was 800), " +
			"user level (3200 ms, was 3200)"},
		{"another binary", otherBinary, "", "against 11111111: cold root wall slower by 300 ms, 3%, ranges apart " +
			"(9800 ms, was 9500), user level (39200 ms, was 39200); cold " + reference.Tag + " wall level " +
			"(4100 ms, was 4100), user level (16400 ms, was 16400); warm root wall level (800 ms, was 800), user " +
			"level (3200 ms, was 3200)"},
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

// A record may name Shackler and hold Sun1's cpu and cores, as an integrate job's did while every measurement was named
// Shackler's. Read as a baseline it is another machine, by its name on Sun1 and by its cpu and cores on Shackler, so
// neither Mac compares its numbers with it, though it measured the very same binary.
func TestARecordNamingShacklerWithSun1sCoresIsAnotherMachineOnEither(test *testing.T) {
	test.Parallel()
	machine := func(name string, cpu string, cores int) performanceFile {
		record := sameBinaryPerformance(previousPerformance(test, performancePreviousCommit, name,
			performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000)))
		record.Machine.Cpu, record.Machine.Cores = cpu, cores
		return record
	}
	misnamed := machine("Shackler", "Apple M4 Pro", 14)
	for _, row := range []struct {
		name    string
		current performanceFile
		want    string
	}{
		{"on Sun1", machine("Sun1", "Apple M4 Pro", 14), "measured on Sun1 (Apple M4 Pro, 14 cores), and main's at " +
			"11111111 on Shackler (Apple M4 Pro, 14 cores): another machine, so not compared"},
		{"on Shackler", machine("Shackler", "Apple M3 Max", 16), "measured on Shackler (Apple M3 Max, 16 cores), and " +
			"main's at 11111111 on Shackler (Apple M4 Pro, 14 cores): another machine, so not compared"},
	} {
		if note := performanceNote(row.current, performanceBaseline{record: misnamed, found: true}); note != row.want {
			test.Errorf("%s: the note reads\n%s\nwant\n%s", row.name, note, row.want)
		}
	}
}

// The measurement's script, run with bash against mirrors and a toolchain of its own (#6wnsnq2): it waits for the
// mirror, copies the root at the commit and the reference at its own, each with TypeScript at its pin, under
// ~/scratch/system_cohere_tools/performance, checks the toolchain by its digest, builds the binary on the Go cache it
// keeps there, and runs cohere 2 fills and 3 rounds cold at the root, 2 and 2 at the reference, 1 and 1 warm and one
// timeline run, each over the binary's own system store under /usr/bin/time -l, saying each in lines readPerformance
// reads as a whole measurement, with the files walked and findings cohere's own records say. Run again, it keeps
// the reference as copied and clears what the runs before left in either tree. Both runs leave no configuration file
// behind.
// A run whose cohere printed no lint record or no summary refuses, naming its row and cohere's last words.
func TestThePerformanceScriptMeasuresInItsScratch(test *testing.T) {
	test.Parallel()
	needs.Platform(test, "darwin", "the script reads a Mac's sysctl and /usr/bin/time -l, and Shackler is one")
	needs.Tool(test, "bash", "the script is a bash script")
	directory := test.TempDir()
	// The test's own process may run under a runner's Go cache program, which the script reads, so it starts from none
	// and the row that is the runner's names a stand-in.
	environment := append(slices.DeleteFunc(withoutModuleCache(os.Environ()), func(entry string) bool {
		return strings.HasPrefix(entry, "GOCACHEPROG=")
	}), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.com", "GIT_COMMITTER_NAME=test",
		"GIT_COMMITTER_EMAIL=test@example.com")
	git := func(where string, arguments ...string) string {
		test.Helper()
		command := exec.Command("git", arguments...)
		command.Dir, command.Env = where, environment
		output, gitError := command.CombinedOutput()
		if gitError != nil {
			test.Fatalf("git %v in %s: %v\n%s", arguments, where, gitError, output)
		}
		return strings.TrimSpace(string(output))
	}
	// TypeScript, its one commit the pin, and cohere, whose commits record it as a gitlink.
	typeScript := filepath.Join(directory, "TypeScript")
	writeFixtureFile(test, filepath.Join(typeScript, "README.md"), "TypeScript\n")
	git(typeScript, "init", "-q", "-b", "main")
	git(typeScript, "add", ".")
	git(typeScript, "commit", "-q", "-m", "TypeScript")
	pin := git(typeScript, "rev-parse", "HEAD")
	source := filepath.Join(directory, "cohere")
	writeFixtureFile(test, filepath.Join(source, "command", "cohere", "main.go"), "package main\n")
	git(source, "init", "-q", "-b", "main")
	git(source, "add", ".")
	git(source, "update-index", "--add", "--cacheinfo", "160000,"+pin+",TypeScript")
	git(source, "commit", "-q", "-m", "the older cohere")
	reference := git(source, "rev-parse", "HEAD")
	writeFixtureFile(test, filepath.Join(source, "command", "cohere", "landed.go"), "package main\n")
	git(source, "add", "command")
	git(source, "commit", "-q", "-m", "the cohere being landed")
	commit := git(source, "rev-parse", "HEAD")
	mirrors := filepath.Join(directory, "mirrors")
	for name, from := range map[string]string{"cohere.git": source, "TypeScript.git": typeScript} {
		git(directory, "init", "-q", "--bare", filepath.Join(mirrors, name))
		git(from, "push", "-q", filepath.Join(mirrors, name), "HEAD:refs/heads/main")
	}

	// A toolchain whose go answers what the script asks, records each go mod with the tree it ran in, its module cache
	// and its proxy, records each build, and builds a stand-in for cohere that records each run, walks 2 files at the
	// root and finds 1 thing in 1 file at the reference, exiting 1 there as the real one does, its lint and summary
	// records saying so. With PERFORMANCE_COHERE_UNLINTED set it prints no lint record, with
	// PERFORMANCE_COHERE_UNSUMMARIZED no summary, and with PERFORMANCE_COHERE_TYPES_BAILED it ends as a run whose types
	// bail does, saying so only in its records: its lint phase not reached, one finding, exit 1 and nothing on stderr
	// (J-2gcpc6k).
	builds := filepath.Join(directory, "builds")
	modules := filepath.Join(directory, "modules")
	runs := filepath.Join(directory, "runs")
	binary := filepath.Join(directory, "stand-in-cohere")
	binaryScript := "#!/bin/sh\necho \"$PWD $COHERE_SYSTEM_CACHE $COHERE_GO_CHILD $*\" >> '" + runs + "'\n" +
		"root=''; timeline=''\n" +
		"while [ \"$#\" -gt 0 ]; do case \"$1\" in --root) root=\"$2\"; shift ;; --timeline) timeline=1 ;; esac; " +
		"shift; done\n" +
		"[ -z \"$timeline\" ] || echo '{\"kind\":\"timeline\",\"stamps\":[{\"label\":\"host.listing.end\"," +
		"\"wallMicroseconds\":1500,\"userMicroseconds\":0,\"systemMicroseconds\":0},{\"label\":\"run.end\"," +
		"\"wallMicroseconds\":4000,\"userMicroseconds\":0,\"systemMicroseconds\":0}]}'\n" +
		"[ -z \"$PERFORMANCE_COHERE_UNLINTED\" ] || { echo 'the lint phase never ran' >&2; " +
		"echo '{\"kind\":\"summary\",\"findings\":0,\"complete\":false,\"exitCode\":0}'; exit 0; }\n" +
		"[ -z \"$PERFORMANCE_COHERE_TYPES_BAILED\" ] || { " +
		"echo '{\"kind\":\"finding\",\"source\":\"compiler\",\"file\":\"'\"$root\"'/a.go\",\"line\":71,' " +
		"'\"column\":58,\"message\":\"not enough arguments in call to CompiledModules\\n\\thave (string)\"}'; " +
		"echo '{\"kind\":\"phase\",\"name\":\"lint\",\"outcome\":\"notReached\",\"elapsedMilliseconds\":0,' " +
		"'\"detail\":\"types bailed: 1 type errors\"}'; " +
		"echo '{\"kind\":\"summary\",\"findings\":1,\"complete\":false,\"exitCode\":1}'; exit 1; }\n" +
		"[ -z \"$PERFORMANCE_COHERE_UNSUMMARIZED\" ] || { echo 'cohere was killed' >&2; " +
		"echo '{\"kind\":\"lint\",\"findings\":0,\"rulesRun\":237,\"filesWalked\":2,\"nodesVisited\":80}'; " +
		"exit 0; }\n" +
		"case \"$root\" in */" + performanceReferenceTree + ") echo '{\"kind\":\"finding\"}'; " +
		"echo '{\"kind\":\"lint\",\"findings\":1,\"rulesRun\":237,\"filesWalked\":1,\"nodesVisited\":40}'; " +
		"echo '{\"kind\":\"summary\",\"findings\":1,\"complete\":true,\"exitCode\":1}'; exit 1 ;; esac\n" +
		"echo '{\"kind\":\"lint\",\"findings\":0,\"rulesRun\":237,\"filesWalked\":2,\"nodesVisited\":80}'\n" +
		"echo '{\"kind\":\"summary\",\"findings\":0,\"complete\":true,\"exitCode\":0}'\n"
	writeFixtureFile(test, binary, binaryScript)
	goroot := filepath.Join(directory, "go")
	goScript := "#!/bin/sh\ncase \"$1\" in\n" +
		"mod) echo \"$2 ${PWD##*/} GOMODCACHE=${GOMODCACHE:-} GOPROXY=${GOPROXY:-} GOSUMDB=${GOSUMDB:-}\" >> '" +
		modules +
		"'; exit 0 ;;\n" +
		"env) case \"$2\" in GOOS) echo darwin ;; GOARCH) echo arm64 ;; GOVERSION) echo go1.27.1 ;; esac; exit 0 ;;\n" +
		"build) echo \"GOCACHE=$GOCACHE CGO_ENABLED=$CGO_ENABLED $*\" >> '" +
		builds +
		"'\n" +
		"  while [ \"$#\" -gt 0 ]; do [ \"$1\" != -o ] || output=\"$2\"; shift; done\n" +
		"  cp '" +
		binary +
		"' \"$output\"; chmod +x \"$output\"; exit 0 ;;\nesac\n" +
		"echo \"the stand-in go has no answer for: $*\" >&2; exit 2\n"
	if makeError := os.MkdirAll(filepath.Join(goroot, "bin"), 0o755); makeError != nil {
		test.Fatal(makeError)
	}
	if writeError := executable_testing.WriteFile(filepath.Join(goroot, "bin", "go"), []byte(goScript),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	// The script names the reference by the tag Measure.jsonc names, and copies it at the test's own older commit.
	tag := measuredReference(test).Tag
	copied := performanceReferenceRecord{Tag: tag, Commit: reference}
	script := strings.Replace(performanceScript(tag), macBoxMirrorLine, "mirrors="+mirrors+"; tries=2; pause=0", 1)
	script = strings.Replace(script, `goroot="`+macBoxGoroot+`"; digest="`+macBoxToolchainDigest+`"`,
		`goroot="`+goroot+`"; digest="`+toolchainDigestOf(test, goroot)+`"`, 1)
	// Her CPU as a stand-in says it, never the machine running the test: an idle share of 90, a sample every tenth of
	// a second, so the samples are read whatever this box is doing.
	script = strings.Replace(script, performanceCpuSampleLine, `cpuSample() { sleep 0.1; echo "3 7 90 1.0 1.0 1.0"; }`,
		1)
	if strings.Count(script, mirrors) != 1 ||
		strings.Count(script, goroot) != 1 ||
		strings.Contains(script, "iostat -n") {
		test.Fatal("the script's mirror line, toolchain or cpu sample was not found to replace")
	}
	home := filepath.Join(directory, "home")
	scratch := filepath.Join(home, "scratch", "system_cohere_tools", "performance")
	// readScript runs text, the script as the test wrote it or as the integrate job sets it, once, with extra in its
	// environment, and reads what it said; read runs the script as the test wrote it.
	readScript := func(text string, extra ...string) ([]byte, performanceMeasurement, string) {
		test.Helper()
		bash := exec.Command("bash", "-s", "--", commit, reference, "2", "3", "2", fmt.Sprint(performanceWarmRounds),
			"TypeScript", "TypeScript")
		bash.Dir, bash.Stdin = test.TempDir(), strings.NewReader(text)
		// One sample of her CPU, never a wait for it to settle: the stand-in's sample is quiet, and a sampler that
		// gives no report would otherwise wait to the bound.
		bash.Env = slices.Concat(environment, []string{"HOME=" + home, "settleMost=0"}, extra)
		output, bashError := bash.CombinedOutput()
		measurement, problem := readPerformance(performanceBox, output, commit, tag, bashError)
		return output, measurement, problem
	}
	read := func(extra ...string) ([]byte, performanceMeasurement, string) {
		test.Helper()
		return readScript(script, extra...)
	}
	measure := func() performanceMeasurement {
		test.Helper()
		output, measurement, problem := read()
		if problem != "" {
			test.Fatalf("the script's measurement didn't read: %s\n%s", problem, output)
		}
		if _, statError := os.Stat(filepath.Join(scratch, macBoxSafeSettings)); !os.IsNotExist(statError) {
			test.Errorf("the script left its configuration file behind: %v", statError)
		}
		return measurement
	}
	measurement := measure()
	if len(measurement.cpuIdle) == 0 || slices.ContainsFunc(measurement.cpuIdle, func(idle float64) bool {
		return idle != 90
	}) || measurement.cpuInterval != 2 {
		test.Errorf("the script's samples read every %v seconds as %v, want 90 each", measurement.cpuInterval,
			measurement.cpuIdle)
	}
	// Her stand-in samples read quiet, so the settle settled at its one look and the record says no give-up.
	if record := performanceFileOf(measurement, commit, "", copied, time.Now()); record.Machine.Unsampled ||
		record.Machine.OthersCores == nil || record.Machine.Unsettled != nil {
		test.Errorf("a sampled measurement's machine reads unsampled %v, others %v, settle %s",
			record.Machine.Unsampled, record.Machine.OthersCores, settleNamed(record.Machine.Unsettled))
	}
	for tree, want := range map[string]string{"root": commit, performanceReferenceTree: reference} {
		if at := git(filepath.Join(scratch, tree), "rev-parse", "HEAD"); at != want {
			test.Errorf("%s is copied at %s, want %s", tree, at, want)
		}
		if at := git(filepath.Join(scratch, tree, "TypeScript"), "rev-parse", "HEAD"); at != pin {
			test.Errorf("%s's TypeScript is at %s, want the pin %s", tree, at, pin)
		}
	}
	if built := strings.TrimSpace(string(readMaybeMissing(test, builds))); built != "GOCACHE="+
		filepath.Join(scratch, "gocache")+" CGO_ENABLED=0 build -trimpath -buildvcs=false -ldflags=-s -w -o "+
		filepath.Join(scratch, "cohere")+" ./command/cohere" {
		test.Errorf("the binary was built as %q, want the release's Go build on the cache the scratch keeps", built)
	}
	ran := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, runs))), "\n")
	// Each cold row's fills and rounds, the warm row's one fill and rounds, and the timeline run.
	want := performanceFills + performanceColdRounds + performanceFills + performanceReferenceRounds + 1 +
		performanceWarmRounds + 1
	if len(ran) != want {
		test.Errorf("cohere ran %d times, want %d, fills included:\n%s", len(ran), want, strings.Join(ran, "\n"))
	}
	for _, line := range ran {
		if !strings.Contains(line, " "+filepath.Join(scratch, "system")+" 1 go-language --contract 4 --root ") {
			test.Errorf("a run was not cohere over the binary's own system store: %s", line)
		}
	}
	for _, run := range measurement.runs {
		filesWalked, findings := 2, 0
		if run.tree == performanceReferenceTree {
			filesWalked, findings = 1, 1
		}
		if run.filesWalked != filesWalked || run.findingsPrinted != findings || run.findingsSummarized != findings {
			test.Errorf("the %s run at %s, round %s, said %d files walked and %d findings, %d by its summary, want "+
				"%d and %d", run.mode, run.tree, run.round, run.filesWalked, run.findingsPrinted,
				run.findingsSummarized, filesWalked, findings)
		}
	}
	// Ten phases: mirror, copy, toolchain, modules, build, settle, and the four rows.
	if fmt.Sprintf("%s %d", measurement.timeline.Stamps[0].Label, len(measurement.phases)) != "host.listing.end 10" ||
		measurement.cores <= 0 || measurement.cpu == "" {
		test.Errorf("the measurement read %d phases, cpu %q with %d cores and stamps %+v", len(measurement.phases),
			measurement.cpu, measurement.cores, measurement.timeline.Stamps)
	}
	// The build phase names whose Go cache it built on: the measurement's kept one, or under a runner that declared a
	// cache program the runner's, which the build is left to use (#e94a6r4).
	for _, row := range []struct {
		extra []string
		cache string
	}{
		{cache: "the measurement's kept Go cache"},
		{extra: []string{"GOCACHEPROG=loom-job-runner gocacheprog"}, cache: "the runner's declared Go cache"},
	} {
		phases := measurement.phases
		if len(row.extra) > 0 {
			output, underRunner, problem := read(row.extra...)
			if problem != "" {
				test.Fatalf("the script's measurement under a runner's cache didn't read: %s\n%s", problem, output)
			}
			phases = underRunner.phases
		}
		built := slices.IndexFunc(phases, func(phase string) bool { return strings.HasPrefix(phase, "build ") })
		if built < 0 || !strings.HasSuffix(phases[built], "s on "+row.cache) {
			test.Errorf("with %q the phases read %q, want the build's on %s", row.extra, phases, row.cache)
		}
	}

	for _, tree := range []string{"root", performanceReferenceTree} {
		writeFixtureFile(test, filepath.Join(scratch, tree, ".cache", "left"), "a store a run before left\n")
	}
	writeFixtureFile(test, filepath.Join(scratch, performanceReferenceTree, "kept"), "copied once\n")
	measure()
	for _, tree := range []string{"root", performanceReferenceTree} {
		if _, statError := os.Stat(filepath.Join(scratch, tree, ".cache")); !os.IsNotExist(statError) {
			test.Errorf("%s keeps the store the runs before left: %v", tree, statError)
		}
	}
	if _, statError := os.Stat(filepath.Join(scratch, performanceReferenceTree, "kept")); statError != nil {
		test.Errorf("the reference was copied again rather than kept: %v", statError)
	}

	// A sampler whose iostat gives no report: the script still says its cpu line, empty, and the record says so.
	_, unsampled, unsampledProblem := readScript(strings.Replace(script,
		`cpuSample() { sleep 0.1; echo "3 7 90 1.0 1.0 1.0"; }`, `cpuSample() { sleep 0.1; return 1; }`, 1))
	if unsampledProblem != "" {
		test.Fatalf("a measurement with no samples didn't read: %s", unsampledProblem)
	}
	// Its settle read nothing either, and gave up at settleMost, 0 here, saying so with no busy cores. Its seconds are
	// the real clock's, which may pass a second under load, so they are left unread.
	if record := performanceFileOf(unsampled, commit, "", copied, time.Now()); !record.Machine.Unsampled ||
		record.Machine.OthersCores != nil || record.Machine.Unsettled == nil ||
		record.Machine.Unsettled.BusyCores != nil {
		test.Errorf("a measurement whose iostat gave no report reads unsampled %v, others %v, settle %s",
			record.Machine.Unsampled, record.Machine.OthersCores, settleNamed(record.Machine.Unsettled))
	}
	for _, unrecorded := range []struct{ variable, want string }{
		{"PERFORMANCE_COHERE_UNLINTED",
			"no lint record: exit 0; no lint phase record; no finding; its last words: the lint phase never ran"},
		{"PERFORMANCE_COHERE_UNSUMMARIZED",
			"no summary record: exit 0; no lint phase record; no finding; its last words: cohere was killed"},
		// A run whose types bail says why only in its records, and the refusal reads them (#9q210cs).
		{"PERFORMANCE_COHERE_TYPES_BAILED", "no lint record: exit 1; lint notReached: types bailed: 1 type errors; " +
			"first finding a.go:71 not enough arguments in call to CompiledModules; its last words: none"},
	} {
		output, _, problem := read(unrecorded.variable + "=1")
		if want := "Shackler refused to measure it: the cold run at root, round fill, printed " +
			unrecorded.want; problem != want {
			test.Errorf("a run with %s read as %q, want %q:\n%s", unrecorded.variable, problem, want, output)
		}
		// A refusal mid-runs stops the sampler too: its stop file is there once the script has ended.
		if _, statError := os.Stat(filepath.Join(scratch, "cpu.stop")); statError != nil {
			test.Errorf("a run with %s left the sampler without its stop: %v", unrecorded.variable, statError)
		}
	}

	// The modules both trees' runs read: in an integrate job (integrateJobSetting) with a set installed and named in
	// `GOMODCACHE`, as Loom names one, that set with the proxy and the checksum database off, go mod download only
	// confirming each module is there; anywhere else, as on main, a cache of the measurement's own under the scratch,
	// filled from the proxy as Go sets it, an account's `GOMODCACHE` never read, and so in an integrate job with no set
	// named.
	integrateJobScript, integrateJobError := replacedOnce(script, integrateJobLine, integrateJobSetting)
	if integrateJobError != nil {
		test.Fatal(integrateJobError)
	}
	ownCache, installed := filepath.Join(scratch, "gomodcache"), filepath.Join(directory, "installed modules")
	ownSaid := "modules this measurement's own cache at " + ownCache + ", from the proxy"
	for _, modulesCase := range []struct {
		name                                   string
		integrateJob                           bool
		named, cache, proxy, sumDatabase, said string
	}{
		{name: "outside an integrate job with no module cache named, its own cache from the proxy", cache: ownCache,
			said: ownSaid},
		{name: "outside an integrate job, an account's module cache is never read", named: installed, cache: ownCache,
			said: ownSaid},
		{name: "in an integrate job with no module set named, its own cache from the proxy", integrateJob: true,
			cache: ownCache, said: ownSaid},
		{
			name:         "in an integrate job, the module set installed for it read offline",
			integrateJob: true,
			named:        installed,
			cache:        installed,
			proxy:        "off",
			sumDatabase:  "off",
			said:         "modules the box's installed set at " + installed + ", offline",
		},
	} {
		// Not parallel: each case runs the script in the one scratch the cases before it filled, and reads the one
		// record of go mod's calls.
		test.Run(modulesCase.name, func(test *testing.T) {
			if removeError := os.Remove(modules); removeError != nil && !os.IsNotExist(removeError) {
				test.Fatal(removeError)
			}
			extra := []string{"GOPROXY=https://proxy.example.com"}
			if modulesCase.named != "" {
				extra = append(extra, "GOMODCACHE="+modulesCase.named)
			}
			text := script
			if modulesCase.integrateJob {
				text = integrateJobScript
			}
			output, _, problem := readScript(text, extra...)
			if problem != "" {
				test.Fatalf("the script's measurement didn't read: %s\n%s", problem, output)
			}
			want := []string{}
			for _, tree := range []string{"root", performanceReferenceTree} {
				for _, asked := range []string{"download", "verify"} {
					want = append(want, asked+" "+tree+" GOMODCACHE="+modulesCase.cache+" GOPROXY="+modulesCase.proxy+
						" GOSUMDB="+modulesCase.sumDatabase)
				}
			}
			if asked := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, modules))), "\n"); !slices.Equal(
				asked, want) {
				test.Errorf("go mod was asked\n%s\nwant\n%s", strings.Join(asked, "\n"), strings.Join(want, "\n"))
			}
			if !strings.Contains(string(output), performanceMarker+modulesCase.said+"\n") {
				test.Errorf("the script didn't say %q:\n%s", modulesCase.said, output)
			}
		})
	}

	// Handed main's binary, which is the one it builds here, the script says so after its build, and the platform it
	// tested on, and stops before any run, as the integrate job reads it (#6ex523f).
	sum := sha256.Sum256([]byte(binaryScript))
	mainBinary := hex.EncodeToString(sum[:])
	ranBefore := len(readMaybeMissing(test, runs))
	same := exec.Command("bash", "-s", "--", commit, reference, "2", "3", "2", fmt.Sprint(performanceWarmRounds),
		"TypeScript", "TypeScript", mainBinary)
	same.Dir, same.Stdin = test.TempDir(), strings.NewReader(script)
	same.Env = slices.Concat(environment, []string{"HOME=" + home, "settleMost=0"})
	output, sameError := same.CombinedOutput()
	isSame, platform, problem := sameBinaryAsMain(performanceBox, output, commit, mainBinary, sameError)
	if !isSame || platform != "darwin/arm64" || problem != "" || len(readMaybeMissing(test, runs)) != ranBefore {
		test.Errorf("handed main's binary, the script read as the same binary %t on %q (%s), cohere running after "+
			"it %t:\n%s", isSame, platform, problem, len(readMaybeMissing(test, runs)) != ranBefore, output)
	}
}

// toolchainDigestOf is sharedBoxToolchainCheck's digest of the tree at goroot, read here in Go: each regular file's
// sha256 and its path from the root, as sha256sum lists them in byte order, through sha256 again.
func toolchainDigestOf(test *testing.T, goroot string) string {
	test.Helper()
	paths := []string{}
	walkError := filepath.WalkDir(goroot, func(path string, entry fs.DirEntry, pathError error) error {
		if pathError != nil || !entry.Type().IsRegular() {
			return pathError
		}
		relative, relativeError := filepath.Rel(goroot, path)
		paths = append(paths, "./"+filepath.ToSlash(relative))
		return relativeError
	})
	if walkError != nil {
		test.Fatal(walkError)
	}
	sort.Strings(paths)
	var listing strings.Builder
	for _, path := range paths {
		contents, readError := os.ReadFile(filepath.Join(goroot, filepath.FromSlash(path)))
		if readError != nil {
			test.Fatal(readError)
		}
		sum := sha256.Sum256(contents)
		listing.WriteString(hex.EncodeToString(sum[:]) + "  " + path + "\n")
	}
	sum := sha256.Sum256([]byte(listing.String()))
	return hex.EncodeToString(sum[:])
}

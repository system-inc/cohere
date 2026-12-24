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
	"github.com/system-inc/cohere/internal/typescript_submodule"
	measuresettings "github.com/system-inc/cohere/steward"
	"github.com/system-inc/steward-go/source/steward"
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
const noBaselineNote = "no baseline was handed (STEWARD_PREVIOUS_BASELINE unset), " +
	"so nothing is compared"

// performanceFixtureBinary is the digest the stand-in Shackler says her binary has.
const performanceFixtureBinary = "5f0c3a9e1d2b4c6a8e0f1a3b5c7d9e1f2a4b6c8d0e2f4a6b8c0d2e4f6a8b0c2d"

// shacklerSays is everything the stand-in Shackler prints for a measurement, `COMMIT` the commit the remote names:
// a gap's own quiet line among the script's, where her modules came from, which the reading passes over, her machine,
// the cold rounds at the root with walls coldWalls, the reference's, which find 7 things there and exit 1, as an older
// tree may, and the warm and timeline rows, each with its fills, the reference's phase named by the tag Measure.jsonc
// names. Each run's user is four times its wall and its system time a tenth of it, and each walks 120 files at the
// root and 95 at the reference, its summary counting the findings it printed, and takes 30 million instructions and 12
// million cycles for each millisecond of its wall. Each reaches half of the 16 GB it may use, with 32 GB free.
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
		say("run %s %s %s %d %d %d %d %d %d %d %d %d", mode, tree, round, wall, 4*wall, wall/10, exit, findings,
			filesWalked, findings, wall*30_000_000, wall*12_000_000)
		say("memory %s %s %s %d %d - %d", mode, tree, round, int64(16<<30), int64(32<<30), int64(8<<30))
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
	run("warm", performanceReferenceTree, "fill", 9000, 1, 7)
	run("warm", performanceReferenceTree, "fill", 900, 1, 7)
	for round := 1; round <= performanceWarmRounds; round++ {
		run("warm", performanceReferenceTree, fmt.Sprint(round), 800, 1, 7)
	}
	say("phase warm-%s 9800", reference.Tag)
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
	if checks.TypeScript != nil {
		typeScript := *checks.TypeScript
		checks.TypeScript = &typeScript
	}
	record.Checks = &checks
	return record
}

// baselineSetting is STEWARD_PREVIOUS_BASELINE holding record, as Loom hands it: its JSON in base64.
func baselineSetting(test *testing.T, record performanceFile) string {
	test.Helper()
	contents, renderError := renderPerformance(record)
	if renderError != nil {
		test.Fatal(renderError)
	}
	return steward.VariablePreviousBaseline + "=" + base64.StdEncoding.EncodeToString(contents)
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
	uncounted.Checks.Warm.Reference.Checked = nil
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
	if cold.Root.Instructions == nil || cold.Root.Cycles == nil || warm.Reference.Instructions == nil {
		test.Fatalf("the record's rows hold no counts: %+v", record.Checks)
	}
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
		{"cold root instructions", *cold.Root.Instructions, performanceSpreadOf(294_000_000_000, 291_000_000_000,
			297_000_000_000)},
		{"cold root cycles", *cold.Root.Cycles, performanceSpreadOf(117_600_000_000, 116_400_000_000,
			118_800_000_000)},
		{"warm reference instructions", *warm.Reference.Instructions, performanceSpreadOf(24_000_000_000,
			24_000_000_000, 24_000_000_000)},
		{"cold reference wall", cold.Reference.Wall, performanceSpreadOf(4100, 4000, 4200)},
		{"warm reference wall", warm.Reference.Wall, performanceSpreadOf(800, 800, 800)},
		{"cold reference memory", cold.Reference.Memory, []performanceMemory{
			{LimitBytes: 16 << 30, AvailableBytes: 32 << 30, PeakBytes: 8 << 30},
			{LimitBytes: 16 << 30, AvailableBytes: 32 << 30, PeakBytes: 8 << 30}}},
		{"cold root checked", cold.Root.Checked, &performanceChecked{Files: 120, Findings: 0}},
		{"cold reference checked", cold.Reference.Checked, &performanceChecked{Files: 95, Findings: 7}},
		{"warm reference checked", warm.Reference.Checked, &performanceChecked{Files: 95, Findings: 7}},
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
		{"schema", record.Schema, 6},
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
// reads against the baseline STEWARD_PREVIOUS_BASELINE holds: none says none was handed, the same instructions read
// level however far apart the seconds are, fewer read faster, another machine is a line of its own, never compared, and
// a record with no checked counts says so and compares nothing. The record says the note, and what each phase cost is
// said beside it.
func TestAMeasurementOnShacklerSaysItsNote(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	level := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	moved := previousPerformance(test, performancePreviousCommit, performanceBox,
		performanceSpreadOf(12000, 11900, 12100), performanceSpreadOf(48000, 47600, 48400))
	fewer := copiedRecord(moved)
	fewer.Checks.Cold.Root.Instructions = &performanceSpread{Median: 360_000_000_000, Minimum: 357_000_000_000,
		Maximum: 363_000_000_000}
	sameBinary, uncounted := sameBinaryPerformance(fewer), uncountedPerformance(test, level)
	otherMachine := previousPerformance(test, performancePreviousCommit, "Marin",
		performanceSpreadOf(9850, 9600, 10000), performanceSpreadOf(39000, 38000, 40000))
	for _, testCase := range []struct {
		name     string
		previous *performanceFile
		note     string
	}{
		{name: "no baseline", note: noBaselineNote},
		{
			name:     "the same instructions read level",
			previous: &level,
			note: "against 11111111: cold root +0.0% by instructions (level), 9.80 s, was 9.85 s; cold " +
				reference.Tag + " +0.0% by instructions (level), 4.10 s, was 4.10 s; warm " + reference.Tag +
				" +0.0% by instructions (level), 0.80 s, was 0.80 s",
		},
		{
			name:     "the same instructions read level at other seconds",
			previous: &moved,
			note:     "against 11111111: cold root +0.0% by instructions (level), 9.80 s, was 12.00 s; cold ",
		},
		{
			name:     "fewer instructions read faster",
			previous: &fewer,
			note: "against 11111111: cold root -18.3% by instructions (faster), 9.80 s, was 12.00 s; cold " +
				reference.Tag + " +0.0% by instructions (level)",
		},
		{
			name:     "the same binary reads as the box's drift",
			previous: &sameBinary,
			note: "against 11111111, the same binary (sha256 5f0c3a9e1d2b), so no change to cohere and any " +
				"difference is the box's: cold root -18.3% by instructions (drifted down), 9.80 s, was 12.00 s; " +
				"cold " + reference.Tag + " +0.0% by instructions (level)",
		},
		{
			name:     "another machine reads as its own line",
			previous: &otherMachine,
			note: "measured on Shackler (Apple M2 Max, 12 cores), and main's at 11111111 on Marin (Apple M1, " +
				"8 cores): another machine, so not compared",
		},
		{
			name:     "a record with no checked counts says so and compares nothing",
			previous: &uncounted,
			note: "against 11111111: cold root doesn't say in both records what it checked, so not compared, 9.80 s, " +
				"was 9.85 s; cold " + reference.Tag + " doesn't say in both records what it checked, so not compared",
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
			if rates := "steward: Shackler took billions of cycles for each second of CPU time: cold root 2.93, cold " +
				reference.Tag + " 2.93, warm " + reference.Tag + " 2.93\n"; !strings.Contains(output, rates) {
				test.Errorf("the log does not say the rates %q:\n%s", rates, output)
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
					"cold-root 54.8s, cold-"+reference.Tag+" 17.1s, warm-"+reference.Tag+" 9.8s, timeline-root 9.9s") {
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
// that runs them is handed main's real record in STEWARD_PREVIOUS_BASELINE, and outsideThePool strips it, so a
// measurement handed none says none was handed.
// Not parallel: it sets the variable in this process with test.Setenv, which the fixture's environment starts from.
func TestAMeasurementNeverReadsTheTestsOwnBaseline(test *testing.T) {
	test.Setenv(steward.VariablePreviousBaseline, strings.TrimPrefix(baselineSetting(test, previousPerformance(test,
		performancePreviousCommit, performanceBox, performanceSpreadOf(9850, 9600, 10000),
		performanceSpreadOf(39000, 38000, 40000))), steward.VariablePreviousBaseline+"="))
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
// different files or findings, a run whose summary counts other findings than it printed, a run line that doesn't say
// what it checked, a run counted by its instructions and not its cycles, and a row counted in some of its rounds.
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
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0 291000000000 116400000000\n",
				"run cold root 2 9700 38800 970 1 3 120 3 291000000000 116400000000\n", 1),
			said: "Shackler's cold run at root, round 2, exited 1 with 3 findings",
		},
		{
			// The refusal names each finding the script said, its path from the tree's root, and counts the rest
			// (#4s7cnhq), so the owner never rebuilds the merge to see them.
			name: "a finding at the root, named",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0 291000000000 116400000000\n",
				"run cold root 2 9700 38800 970 1 3 120 3 291000000000 116400000000\n"+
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
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0 291000000000 116400000000\n",
				"run cold root 2 9700 38800 970 1 1 120 1 291000000000 116400000000\n"+
					performanceMarker+"finding cold root 2 {not json\n", 1),
			said: `Shackler's finding line "cold root 2 {not json" doesn't read as a run and a finding record`,
		},
		{
			name: "the reference crashed",
			run: strings.Replace(passing, "run cold reference 1 4200 16800 420 1 7 95 7 126000000000 50400000000\n",
				"run cold reference 1 4200 16800 420 3 0 95 0 126000000000 50400000000\n", 1),
			said: "Shackler's cold run at " + tag + ", round 1, exited 3 with 0 findings",
		},
		{
			name: "rounds that walked different files",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0 291000000000 116400000000\n",
				"run cold root 2 9700 38800 970 0 0 118 0 291000000000 116400000000\n", 1),
			said: "Shackler's cold row at root checked 120 files and 0 findings in round 1, and 118 files and 0 " +
				"findings in round 2, so its rounds measured different things",
		},
		{
			name: "rounds that found different things",
			run: strings.Replace(passing, "run cold reference 2 4000 16000 400 1 7 95 7 120000000000 48000000000\n",
				"run cold reference 2 4000 16000 400 1 6 95 6 120000000000 48000000000\n", 1),
			said: "Shackler's cold row at " + tag + " checked 95 files and 7 findings in round 1, and 95 " +
				"files and 6 findings in round 2, so its rounds measured different things",
		},
		{
			name: "a summary that counts other findings",
			run: strings.Replace(passing, "run warm reference 1 800 3200 80 1 7 95 7 24000000000 9600000000\n",
				"run warm reference 1 800 3200 80 1 7 95 2 24000000000 9600000000\n", 1),
			said: "Shackler's warm run at " + tag + ", round 1, printed 7 findings and its summary counts 2",
		},
		{
			name: "a run line that doesn't say what it checked",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0 291000000000 116400000000\n",
				"run cold root 2 9700 38800 970 0 0\n", 1),
			said: `Shackler's run line "cold root 2 9700 38800 970 0 0" doesn't read as a row`,
		},
		{
			name: "a run that counts instructions and no cycles",
			run: strings.Replace(passing, "run cold root 2 9700 38800 970 0 0 120 0 291000000000 116400000000\n",
				"run cold root 2 9700 38800 970 0 0 120 0 291000000000 -\n", 1),
			said: "Shackler's cold run at root, round 2, counted 291000000000 instructions and - cycles, and its " +
				"report says both or neither",
		},
		{
			name: "a row counted in one round alone",
			run: strings.Replace(passing, "run warm reference 1 800 3200 80 1 7 95 7 24000000000 9600000000\n",
				"run warm reference 1 800 3200 80 1 7 95 7 - -\n", 1),
			said: "Shackler's warm row at " + tag + " counted 0 instructions in round 1 and 24000000000 in round 2, " +
				"so its rounds weren't all counted",
		},
		{
			name: "a memory line that doesn't read",
			run: strings.Replace(passing, "memory cold root 2 17179869184 34359738368 - 8589934592\n",
				"memory cold root 2 17179869184 34359738368 8589934592\n", 1),
			said: `Shackler's memory line "cold root 2 17179869184 34359738368 8589934592" doesn't read as a row`,
		},
		{
			name: "a memory line of another run",
			run: strings.Replace(passing, "memory cold root 2 17179869184 34359738368 - 8589934592\n",
				"memory cold root 3 17179869184 34359738368 - 8589934592\n", 1),
			said: `Shackler's memory line "cold root 3 17179869184 34359738368 - 8589934592" follows another run's ` +
				`line`,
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

// The note's other lines: another shape of measurement is a line of its own, a row that checked other files or findings
// than main's same row says so while the rows that checked the same compare, a baseline that doesn't read is named,
// never compared, and so is one that measured nothing, one of another schema, even with no checks, and one taken on a
// box that wasn't quiet, as the seed was, or that says no load. A landing that built main's own binary drifts, and is
// never called slower or faster.
func TestThePerformanceNoteComparesOnlyLikeWithLike(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	measurement, problem := readPerformance(performanceBox, []byte(strings.ReplaceAll(shacklerSays([]int64{9700, 9800,
		9900}), "COMMIT", performancePreviousCommit)), performancePreviousCommit, reference.Tag, nil)
	if problem != "" {
		test.Fatal(problem)
	}
	current := performanceFileOf(measurement, performancePreviousCommit, "", reference, time.Unix(0, 0))
	otherShape, otherChecked := copiedRecord(current), copiedRecord(current)
	sameBinary, otherBinary := copiedRecord(current), copiedRecord(current)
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
	// main's record counted fewer instructions of the same binary at the root, and of another binary just the same.
	sameBinary.Checks.Cold.Root.Instructions = &performanceSpread{Median: 285_000_000_000, Minimum: 284_000_000_000,
		Maximum: 286_000_000_000}
	otherBinary.Checks.Cold.Root.Instructions = sameBinary.Checks.Cold.Root.Instructions
	otherBinary.Tools.Binary = performanceMainBinary
	for _, row := range []struct {
		name     string
		previous performanceFile
		unread   string
		want     string
	}{
		{"another shape", otherShape, "", fmt.Sprintf("main's at 11111111 was measured in another shape (schema 6, "+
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
		{"a row that checked otherwise", otherChecked, "", "against 11111111: cold root +0.0% by " +
			"instructions (level), 9.80 s, was 9.80 s; cold " + reference.Tag + " checked 95 files and 7 " +
			"findings, and main's 2210 and 1100, so not compared, 4.10 s, was 4.10 s; warm " + reference.Tag +
			" +0.0% by instructions (level), 0.80 s, was 0.80 s"},
		{"the same binary", sameBinary, "", "against 11111111, the same binary (sha256 5f0c3a9e1d2b), so no change " +
			"to cohere and any difference is the box's: cold root +3.2% by instructions (drifted up), 9.80 s, was " +
			"9.80 s; cold " + reference.Tag + " +0.0% by instructions (level), 4.10 s, was 4.10 s; warm " +
			reference.Tag + " +0.0% by instructions (level), 0.80 s, was 0.80 s"},
		{"another binary", otherBinary, "", "against 11111111: cold root +3.2% by instructions (slower), 9.80 s, " +
			"was 9.80 s; cold " + reference.Tag + " +0.0% by instructions (level), 4.10 s, was 4.10 s; warm " +
			reference.Tag + " +0.0% by instructions (level), 0.80 s, was 0.80 s"},
	} {
		if note := performanceCompared(current, performanceBaseline{record: row.previous, found: true,
			unread: row.unread}).Note; note != row.want {
			test.Errorf("%s: the note reads\n%s\nwant\n%s", row.name, note, row.want)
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
		if note := performanceCompared(row.current, performanceBaseline{record: misnamed,
			found: true}).Note; note != row.want {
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
	fixture := newPerformanceScriptFixture(test)
	copied := performanceReferenceRecord{Tag: fixture.tag, Commit: fixture.reference}
	measure := func() performanceMeasurement {
		test.Helper()
		output, measurement, problem := fixture.read()
		if problem != "" {
			test.Fatalf("the script's measurement didn't read: %s\n%s", problem, output)
		}
		if _, statError := os.Stat(filepath.Join(fixture.scratch, macBoxSafeSettings)); !os.IsNotExist(statError) {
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
	if record := performanceFileOf(measurement, fixture.commit, "", copied, time.Now()); record.Machine.Unsampled ||
		record.Machine.OthersCores == nil || record.Machine.Unsettled != nil {
		test.Errorf("a sampled measurement's machine reads unsampled %v, others %v, settle %s",
			record.Machine.Unsampled, record.Machine.OthersCores, settleNamed(record.Machine.Unsettled))
	}
	for tree, want := range map[string]string{"root": fixture.commit, performanceReferenceTree: fixture.reference} {
		if at := fixture.git(filepath.Join(fixture.scratch, tree), "rev-parse", "HEAD"); at != want {
			test.Errorf("%s is copied at %s, want %s", tree, at, want)
		}
		if at := fixture.git(filepath.Join(fixture.scratch, tree, "TypeScript"), "rev-parse",
			"HEAD"); at != fixture.pin {
			test.Errorf("%s's TypeScript is at %s, want the pin %s", tree, at, fixture.pin)
		}
	}
	if built := strings.TrimSpace(string(readMaybeMissing(test, fixture.builds))); built != "GOCACHE="+
		filepath.Join(fixture.scratch, "gocache")+" CGO_ENABLED=0 build -trimpath -buildvcs=false -ldflags=-s -w -o "+
		filepath.Join(fixture.scratch, "cohere")+" ./command/cohere" {
		test.Errorf("the binary was built as %q, want the release's Go build on the cache the scratch keeps", built)
	}
	ran := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, fixture.runs))), "\n")
	// Each row's fills and rounds, and the timeline run.
	want := performanceFills + performanceColdRounds + performanceFills + performanceReferenceRounds +
		performanceFills + performanceWarmRounds + 1
	if len(ran) != want {
		test.Errorf("cohere ran %d times, want %d, fills included:\n%s", len(ran), want, strings.Join(ran, "\n"))
	}
	for _, line := range ran {
		if !strings.Contains(line, " "+filepath.Join(fixture.scratch, "system")+" 1 go-language --contract 4 --root ") {
			test.Errorf("a run was not cohere over the binary's own system store: %s", line)
		}
	}
	// The warm row's first fill leaves the next run more to do than those after it, so it is filled twice.
	warmFills := 0
	for _, run := range measurement.runs {
		if run.mode == "warm" && run.round == "fill" {
			warmFills++
		}
	}
	if warmFills != 2 {
		test.Errorf("the warm row was filled %d times before its rounds, want 2", warmFills)
	}
	for _, run := range measurement.runs {
		// The limits and what was free are cohere's own records', and the peak /usr/bin/time's, of a small shell here.
		if memory := run.memory; memory.LimitBytes != 16<<30 || memory.AvailableBytes != 32<<30 ||
			(memory.RaisedToBytes != 0) != (run.tree == performanceReferenceTree) || memory.PeakBytes <= 0 ||
			memory.PeakBytes >= 1<<30 {
			test.Errorf("the %s run at %s, round %s, said its memory as %+v, want a limit of 16 GB, 32 GB free, a "+
				"small peak, and a raised limit at the reference alone", run.mode, run.tree, run.round, memory)
		}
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
	// Eleven phases: mirror, copy, toolchain, modules, build, the TypeScript project, settle, and the four Go rows.
	if fmt.Sprintf("%s %d", measurement.timeline.Stamps[0].Label, len(measurement.phases)) != "host.listing.end 11" ||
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
			output, underRunner, problem := fixture.read(row.extra...)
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
		writeFixtureFile(test, filepath.Join(fixture.scratch, tree, ".cache", "left"), "a store a run before left\n")
	}
	writeFixtureFile(test, filepath.Join(fixture.scratch, performanceReferenceTree, "kept"), "copied once\n")
	measure()
	for _, tree := range []string{"root", performanceReferenceTree} {
		if _, statError := os.Stat(filepath.Join(fixture.scratch, tree, ".cache", "left")); !os.IsNotExist(statError) {
			test.Errorf("%s keeps the store the runs before left: %v", tree, statError)
		}
	}
	if _, statError := os.Stat(filepath.Join(fixture.scratch, performanceReferenceTree, "kept")); statError != nil {
		test.Errorf("the reference was copied again rather than kept: %v", statError)
	}

	// A sampler whose iostat gives no report: the script still says its cpu line, empty, and the record says so.
	_, unsampled, unsampledProblem := fixture.readScript(strings.Replace(fixture.script,
		`cpuSample() { sleep 0.1; echo "3 7 90 1.0 1.0 1.0"; }`, `cpuSample() { sleep 0.1; return 1; }`, 1))
	if unsampledProblem != "" {
		test.Fatalf("a measurement with no samples didn't read: %s", unsampledProblem)
	}
	// Its settle read nothing either, and gave up at settleMost, 0 here, saying so with no busy cores. Its seconds are
	// the real clock's, which may pass a second under load, so they are left unread.
	if record := performanceFileOf(unsampled, fixture.commit, "", copied, time.Now()); !record.Machine.Unsampled ||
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
		output, _, problem := fixture.read(unrecorded.variable + "=1")
		if want := "Shackler refused to measure it: the cold run at root, round fill, printed " +
			unrecorded.want; problem != want {
			test.Errorf("a run with %s read as %q, want %q:\n%s", unrecorded.variable, problem, want, output)
		}
		// A refusal mid-runs stops the sampler too: its stop file is there once the script has ended.
		if _, statError := os.Stat(filepath.Join(fixture.scratch, "cpu.stop")); statError != nil {
			test.Errorf("a run with %s left the sampler without its stop: %v", unrecorded.variable, statError)
		}
	}

	// The modules both trees' runs read: in an integrate job (integrateJobSetting) with a set installed and named in
	// `GOMODCACHE`, as Loom names one, that set with the proxy and the checksum database off, go mod download only
	// confirming each module is there; anywhere else, as on main, a cache of the measurement's own under the scratch,
	// filled from the proxy as Go sets it, an account's `GOMODCACHE` never read, and so in an integrate job with no set
	// named.
	integrateJobScript, integrateJobError := replacedOnce(fixture.script, integrateJobLine, integrateJobSetting)
	if integrateJobError != nil {
		test.Fatal(integrateJobError)
	}
	ownCache := filepath.Join(fixture.scratch, "gomodcache")
	installed := filepath.Join(fixture.directory, "installed modules")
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
			if removeError := os.Remove(fixture.modules); removeError != nil && !os.IsNotExist(removeError) {
				test.Fatal(removeError)
			}
			extra := []string{"GOPROXY=https://proxy.example.com"}
			if modulesCase.named != "" {
				extra = append(extra, "GOMODCACHE="+modulesCase.named)
			}
			text := fixture.script
			if modulesCase.integrateJob {
				text = integrateJobScript
			}
			output, _, problem := fixture.readScript(text, extra...)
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
			if asked := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, fixture.modules))),
				"\n"); !slices.Equal(asked, want) {
				test.Errorf("go mod was asked\n%s\nwant\n%s", strings.Join(asked, "\n"), strings.Join(want, "\n"))
			}
			if !strings.Contains(string(output), performanceMarker+modulesCase.said+"\n") {
				test.Errorf("the script didn't say %q:\n%s", modulesCase.said, output)
			}
		})
	}

	// The counts are /usr/bin/time's own, read from its report as it prints them, here by a stand-in time: both make
	// each row's instructions and cycles, neither leaves both keys out of the record, never a zero, and one without
	// the other refuses.
	standInTime := filepath.Join(fixture.directory, "stand-in-time")
	if writeError := executable_testing.WriteFile(standInTime, []byte("#!/bin/sh\nshift\n\"$@\"; ended=$?\n"+
		"echo '        0.10 real         0.30 user         0.02 sys' >&2\n"+
		"[ -z \"$PERFORMANCE_INSTRUCTIONS\" ] ||\n"+
		"  echo \"        $PERFORMANCE_INSTRUCTIONS  instructions retired\" >&2\n"+
		"[ -z \"$PERFORMANCE_CYCLES\" ] || echo \"        $PERFORMANCE_CYCLES  cycles elapsed\" >&2\n"+
		"exit \"$ended\"\n"),
		0o755); writeError != nil {
		test.Fatal(writeError)
	}
	const timedRun = `/usr/bin/time -l "$base/cohere" `
	if strings.Count(fixture.script, timedRun) != 1 {
		test.Fatalf("the script doesn't time its runs by %q once", timedRun)
	}
	timedScript := strings.Replace(fixture.script, timedRun, standInTime+` -l "$base/cohere" `, 1)
	for _, counted := range []struct{ instructions, cycles, problem string }{
		{"311523252912", "125254026012", ""},
		{"", "", ""},
		{"311523252912", "", "Shackler's cold run at root, round fill, counted 311523252912 instructions and - " +
			"cycles, and its report says both or neither"},
		{"", "125254026012", "Shackler's cold run at root, round fill, counted - instructions and 125254026012 " +
			"cycles, and its report says both or neither"},
	} {
		output, measurement, problem := fixture.readScript(timedScript,
			"PERFORMANCE_INSTRUCTIONS="+counted.instructions, "PERFORMANCE_CYCLES="+counted.cycles)
		if problem != counted.problem {
			test.Errorf("a time that counts %+v reads as %q, want %q:\n%s", counted, problem, counted.problem, output)
		}
		if counted.problem != "" || problem != "" {
			continue
		}
		contents, renderError := renderPerformance(performanceFileOf(measurement, fixture.commit, "", copied,
			time.Now()))
		if renderError != nil {
			test.Fatal(renderError)
		}
		// Three rows, each a median, a minimum and a maximum of the one count the stand-in prints.
		for key, count := range map[string]string{"instructions": counted.instructions, "cycles": counted.cycles} {
			keys, numbers := 3, 9
			if count == "" {
				keys, numbers, count = 0, 0, "311523252912"
			}
			if strings.Count(string(contents), `"`+key+`"`) != keys ||
				strings.Count(string(contents), ": "+count) != numbers {
				test.Errorf("a time that counts %+v leaves a record holding %s %d times, want %d, and %s %d times, "+
					"want %d:\n%s", counted, key, strings.Count(string(contents), `"`+key+`"`), keys, count,
					strings.Count(string(contents), ": "+count), numbers, contents)
			}
		}
	}

	// Handed main's binary, which is the one it builds here, the script says so after its build, and the platform it
	// tested on, and stops before any run, as the integrate job reads it (#6ex523f).
	sum := sha256.Sum256([]byte(fixture.binaryScript))
	mainBinary := hex.EncodeToString(sum[:])
	ranBefore := len(readMaybeMissing(test, fixture.runs))
	same := exec.Command("bash", append([]string{"-s", "--"}, append(fixture.arguments(), mainBinary)...)...)
	same.Dir, same.Stdin = test.TempDir(), strings.NewReader(fixture.script)
	same.Env = slices.Concat(fixture.environment, []string{"HOME=" + fixture.home, "settleMost=0"})
	output, sameError := same.CombinedOutput()
	isSame, platform, problem := sameBinaryAsMain(performanceBox, output, fixture.commit, mainBinary, sameError)
	if !isSame || platform != "darwin/arm64" || problem != "" ||
		len(readMaybeMissing(test, fixture.runs)) != ranBefore {
		test.Errorf("handed main's binary, the script read as the same binary %t on %q (%s), cohere running after "+
			"it %t:\n%s", isSame, platform, problem, len(readMaybeMissing(test, fixture.runs)) != ranBefore, output)
	}
}

// The warm row runs at the reference, after its cold rounds, over the project store its own fills left there and no
// other: its first fill finds none, in a second landing's measurement as in the first, every run after it finds that
// one, and no other row finds or leaves any. The script waits for that store to settle once, right after its first
// fill. An environment that names a folder for cohere's project cache, as a job started inside another run's may, moves
// none of it: nothing is read or written there.
func TestTheWarmRowReadsOnlyTheStoreItsOwnFillsLeft(test *testing.T) {
	test.Parallel()
	fixture := newPerformanceScriptFixture(test)
	named := filepath.Join(fixture.directory, "a cache the environment names")
	writeFixtureFile(test, filepath.Join(named, "store"), "another run's\n")
	reference := filepath.Join(fixture.scratch, performanceReferenceTree)
	for _, landing := range []string{"the first landing", "the next landing"} {
		if removeError := os.Remove(fixture.runs); removeError != nil && !os.IsNotExist(removeError) {
			test.Fatal(removeError)
		}
		if removeError := os.Remove(fixture.settles); removeError != nil && !os.IsNotExist(removeError) {
			test.Fatal(removeError)
		}
		output, measurement, problem := fixture.read("COHERE_CACHE_DIRECTORY=" + named)
		if problem != "" {
			test.Fatalf("%s's measurement didn't read: %s\n%s", landing, problem, output)
		}
		order := []string{}
		for _, run := range measurement.runs {
			order = append(order, performanceRunKey(run.mode, run.tree, run.round))
		}
		want := []string{"cold root fill", "cold root fill", "cold root 1", "cold root 2", "cold root 3",
			"cold reference fill", "cold reference fill", "cold reference 1", "cold reference 2",
			"warm reference fill", "warm reference fill", "warm reference 1", "warm reference 2", "warm reference 3",
			"timeline root 1"}
		if !slices.Equal(order, want) {
			test.Fatalf("%s's runs were\n%s\nwant\n%s", landing, strings.Join(order, "\n"), strings.Join(want, "\n"))
		}
		firstFill := slices.Index(want, "warm reference fill") + 1
		if settled := string(readMaybeMissing(test, fixture.settles)); settled != fmt.Sprintf("%d\n", firstFill) {
			test.Errorf("%s waited for the store to settle after %q runs, want once, after %d", landing, settled,
				firstFill)
		}
		ran := strings.Split(strings.TrimSpace(string(readMaybeMissing(test, fixture.runs))), "\n")
		if len(ran) != len(want) {
			test.Fatalf("%s's cohere recorded %d runs, want %d", landing, len(ran), len(want))
		}
		filled := false
		for index, line := range ran {
			tree := filepath.Join(fixture.scratch, "root")
			if strings.Contains(want[index], " "+performanceReferenceTree+" ") {
				tree = reference
			}
			store := "none"
			if filled && tree == reference {
				store = "kept"
			}
			if prefix := "store=" + store + " directory=" + filepath.Join(tree, ".cache", "cohere") + " " + tree +
				" "; !strings.HasPrefix(line, prefix) {
				test.Errorf("%s's run %s read %q, want it to open %q", landing, want[index], line, prefix)
			}
			warm := strings.HasPrefix(want[index], "warm ")
			if strings.Contains(line, " --no-cache") == warm {
				test.Errorf("%s's run %s was asked %q, want --no-cache of every row but the warm one", landing,
					want[index], line)
			}
			filled = filled || warm
		}
		if contents := string(readMaybeMissing(test, filepath.Join(named, "store"))); contents != "another run's\n" {
			test.Errorf("%s wrote %q to the store the environment names", landing, contents)
		}
	}
}

// Each run's instructions and cycles are cohere's own: the script has /usr/bin/time start cohere itself, never a shell
// around it, whose own few cycles it would then count against all of cohere's CPU time. The rate is held to half of
// the least a row may take, so a Mac that runs this test slowly still tells the two apart.
func TestTheScriptCountsCoheresOwnProcess(test *testing.T) {
	test.Parallel()
	fixture := newPerformanceScriptFixture(test)
	output, measurement, problem := fixture.read("PERFORMANCE_COHERE_WORKS=1")
	if problem != "" {
		test.Fatalf("the script's measurement didn't read: %s\n%s", problem, output)
	}
	for _, run := range measurement.runs {
		milliseconds := run.user + run.system
		if milliseconds < 20 || run.cycles <= 0 {
			test.Errorf("the %s run at %s, round %s, took %d ms of CPU and %d cycles, too little to tell", run.mode,
				run.tree, run.round, milliseconds, run.cycles)
			continue
		}
		if perSecond := run.cycles * 1000 / milliseconds; perSecond < performanceLeastCyclesPerSecond/2 {
			test.Errorf("the %s run at %s, round %s, took %d cycles a second of CPU, so they aren't its own", run.mode,
				run.tree, run.round, perSecond)
		}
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

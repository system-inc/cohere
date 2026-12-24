//go:build unix

package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/typescript_timing_project"
)

// typeScriptSays is what the stand-in Shackler prints of the TypeScript project, which shacklerSays leaves out: its
// digest, and its rows' fills and rounds, each over 4,806 files with 10 findings. Cold runs judge them all, the run
// that fills the cache too, and an edit judges 1. Each reaches half of the 16 GB it may use, with 32 GB free.
func typeScriptSays() string {
	var said strings.Builder
	run := func(mode string, round string, wall int64, instructions int64, judged int) {
		fmt.Fprintf(&said, "%srun %s typescript %s %d %d %d 1 10 4806 10 %d %d\n", performanceMarker, mode, round, wall,
			8*wall, wall/2, instructions*1_000_000, instructions*360_000)
		fmt.Fprintf(&said, "%smemory %s typescript %s %d %d - %d\n", performanceMarker, mode, round, int64(16<<30),
			int64(32<<30), int64(8<<30))
		fmt.Fprintf(&said, "%sjudged %s typescript %s %d\n", performanceMarker, mode, round, judged)
	}
	said.WriteString(performanceMarker + "typescript " + typescript_timing_project.PinnedDigest + "\n")
	run("cold", "fill", 1900, 119_000, 4806)
	run("cold", "fill", 1500, 118_500, 4806)
	run("cold", "1", 1500, 118_400, 4806)
	run("cold", "2", 1400, 118_600, 4806)
	run("cold", "3", 1450, 118_500, 4806)
	said.WriteString(performanceMarker + "phase cold-typescript 7800\n")
	run("edit", "fill", 1700, 124_800, 4806)
	run("edit", "fill", 350, 21_000, 1)
	run("edit", "fill", 340, 19_900, 1)
	for round := 1; round <= performanceTypeScriptEditRounds; round++ {
		run("edit", fmt.Sprint(round), 340, 19_900, 1)
	}
	said.WriteString(performanceMarker + "phase edit-typescript 3500\n")
	for round := 1; round <= performanceTypeScriptEditRounds; round++ {
		run("type-edit", fmt.Sprint(round), 1200, 82_400, 1)
	}
	said.WriteString(performanceMarker + "phase type-edit-typescript 4900\n")
	return said.String()
}

// withTypeScript is said, what the stand-in Shackler says, with typeScript after her timeline, as the script says it.
func withTypeScript(said string, typeScript string) string {
	const after = performanceMarker + "cpu every "
	return strings.Replace(said, after, typeScript+after, 1)
}

// typeScriptPerformance is the record of a landing at commit, of binary, that timed the TypeScript project.
func typeScriptPerformance(test *testing.T, commit string, binary string) performanceFile {
	test.Helper()
	said := strings.ReplaceAll(withTypeScript(shacklerSays([]int64{9900, 9700, 9800}), typeScriptSays()), "COMMIT",
		commit)
	reference := measuredReference(test)
	measurement, problem := readPerformance(performanceBox, []byte(said), commit, reference.Tag, nil)
	if problem != "" || measurement.typeScriptUntimed != "" {
		test.Fatalf("the measurement didn't read: %q, its TypeScript %q", problem, measurement.typeScriptUntimed)
	}
	record := performanceFileOf(measurement, commit, "", reference, time.Unix(0, 0))
	record.Tools.Binary = binary
	return record
}

// changedTypeScript is record with its TypeScript changed, its own left as it was.
func changedTypeScript(
	record performanceFile,
	change func(checks *performanceTypeScriptChecks),
) performanceFile {
	changed := copiedRecord(record)
	change(changed.Checks.TypeScript)
	return changed
}

// The project's numbers are kept under checks.typescript by the names Loom reads, each row its median with its range,
// what it checked and how many files it judged, and its memory, and they read back as they were written.
func TestTheRecordHoldsTheTypeScriptRows(test *testing.T) {
	test.Parallel()
	record := typeScriptPerformance(test, performancePreviousCommit, performanceMainBinary)
	contents, renderError := renderPerformance(record)
	if renderError != nil {
		test.Fatal(renderError)
	}
	type row struct {
		Instructions map[string]int64   `json:"instructions"`
		Wall         map[string]int64   `json:"wall"`
		Checked      map[string]int     `json:"checked"`
		Memory       []map[string]int64 `json:"memory"`
	}
	read := struct {
		Checks struct {
			TypeScript struct {
				Tree     map[string]string `json:"tree"`
				Rounds   map[string]int    `json:"rounds"`
				Cold     row               `json:"cold"`
				Edit     row               `json:"edit"`
				TypeEdit row               `json:"typeEdit"`
			} `json:"typescript"`
		} `json:"checks"`
	}{}
	if decodeError := json.Unmarshal(contents, &read); decodeError != nil {
		test.Fatal(decodeError)
	}
	held := read.Checks.TypeScript
	if !maps.Equal(held.Tree, map[string]string{"digest": typescript_timing_project.PinnedDigest}) ||
		!maps.Equal(held.Rounds, map[string]int{"cold": 3, "edit": 4, "typeEdit": 4}) {
		test.Errorf("the record names the project %v in rounds %v", held.Tree, held.Rounds)
	}
	for _, check := range []struct {
		name               string
		row                row
		instructions, wall int64
		least, most        int64
		judged, rounds     int
	}{
		{"cold", held.Cold, 118_500_000_000, 1450, 118_400_000_000, 118_600_000_000, 4806, 3},
		{"edit", held.Edit, 19_900_000_000, 340, 19_900_000_000, 19_900_000_000, 1, 4},
		{"typeEdit", held.TypeEdit, 82_400_000_000, 1200, 82_400_000_000, 82_400_000_000, 1, 4},
	} {
		if !maps.Equal(check.row.Instructions, map[string]int64{"median": check.instructions, "minimum": check.least,
			"maximum": check.most}) || check.row.Wall["median"] != check.wall ||
			!maps.Equal(check.row.Checked, map[string]int{"files": 4806, "findings": 10, "judged": check.judged}) ||
			len(check.row.Memory) != check.rounds || check.row.Memory[0]["limitBytes"] != 16<<30 {
			test.Errorf("the %s row reads %+v", check.name, check.row)
		}
	}
	baseline := readPerformanceBaseline(base64.StdEncoding.EncodeToString(contents))
	again, againError := renderPerformance(baseline.record)
	if againError != nil || string(again) != string(contents) {
		test.Errorf("the record handed back reads as\n%s\nwant\n%s", again, contents)
	}
	// A Go row says nothing of what it judged, and a record that timed no TypeScript leaves the key out whole.
	if strings.Count(string(contents), `"judged"`) != 3 {
		test.Errorf("the record says judged %d times, want the project's rows alone",
			strings.Count(string(contents), `"judged"`))
	}
	untimed := copiedRecord(record)
	untimed.Checks.TypeScript = nil
	contents, renderError = renderPerformance(untimed)
	if renderError != nil || strings.Contains(string(contents), "typescript") {
		test.Errorf("a record that timed no TypeScript still names it (%v):\n%s", renderError, contents)
	}
}

// Each of the project's rows is compared by its own instructions, under its own name, and by its cycles past its own
// bound. What can't be compared says why, in the closed set of reasons Loom reads and in the note, and leaves every
// other row as it was: another project, other rounds, an edit that judged more files, whatever it then took, a project
// main's record or this one didn't time, memory that isn't known, and rules that found nothing. Findings that moved are
// compared, and the note says both counts.
func TestTheTypeScriptRowsAreComparedOrSayWhy(test *testing.T) {
	test.Parallel()
	main := typeScriptPerformance(test, performancePreviousCommit, performanceMainBinary)
	current := typeScriptPerformance(test, performanceFixtureCommit, performanceFixtureBinary)
	names := []string{"typescript.cold", "typescript.edit", "typescript.typeEdit"}
	scaled := func(spread *performanceSpread, percent int64) *performanceSpread {
		return &performanceSpread{Median: spread.Median * percent / 100, Minimum: spread.Minimum * percent / 100,
			Maximum: spread.Maximum * percent / 100}
	}
	judging := func(checks *performanceTypeScriptChecks) {
		judged := 400
		checks.Edit.Checked = &performanceChecked{Files: 4806, Findings: 10, Judged: &judged}
		checks.Edit.Instructions = scaled(checks.Edit.Instructions, 150)
	}
	finding := func(findings int) func(checks *performanceTypeScriptChecks) {
		return func(checks *performanceTypeScriptChecks) {
			checks.Cold.Checked = &performanceChecked{Files: 4806, Findings: findings,
				Judged: checks.Cold.Checked.Judged}
		}
	}
	untimed := func(record performanceFile) performanceFile {
		without := copiedRecord(record)
		without.Checks.TypeScript = nil
		return without
	}
	other := strings.Repeat("ab", 20)
	for _, row := range []struct {
		name           string
		current, main  performanceFile
		compared       map[string]float64
		by             map[string]performanceDecider
		reasons        map[string]performanceUncomparedReason
		side           performanceSide
		note, notInAny string
	}{
		{name: "the same work", current: current, main: main,
			compared: map[string]float64{"typescript.cold": 0, "typescript.edit": 0, "typescript.typeEdit": 0},
			note: "; cold typescript +0.0% by instructions (level), 1.45 s, was 1.45 s; edit typescript +0.0% by " +
				"instructions (level), 0.34 s, was 0.34 s; type-edit typescript +0.0% by instructions (level), " +
				"1.20 s, was 1.20 s"},
		{name: "a dearer cold run", current: changedTypeScript(current, func(checks *performanceTypeScriptChecks) {
			checks.Cold.Instructions = scaled(checks.Cold.Instructions, 110)
		}), main: main,
			compared: map[string]float64{"typescript.cold": 10, "typescript.edit": 0, "typescript.typeEdit": 0},
			note:     "; cold typescript +10.0% by instructions (slower), 1.45 s, "},
		{name: "a dearer type edit", current: changedTypeScript(current, func(checks *performanceTypeScriptChecks) {
			checks.TypeEdit.Instructions = scaled(checks.TypeEdit.Instructions, 102)
		}), main: main,
			compared: map[string]float64{"typescript.cold": 0, "typescript.edit": 0, "typescript.typeEdit": 2},
			note:     "; type-edit typescript +2.0% by instructions (slower), 1.20 s, "},
		{name: "a cold run of more cycles", current: changedTypeScript(current,
			func(checks *performanceTypeScriptChecks) {
				checks.Cold.Cycles = scaled(checks.Cold.Cycles, 108)
				checks.Edit.Cycles = scaled(checks.Edit.Cycles, 108)
			}), main: main,
			compared: map[string]float64{"typescript.cold": 8, "typescript.edit": 0, "typescript.typeEdit": 0},
			by:       map[string]performanceDecider{"typescript.cold": performanceByCycles},
			note:     "; cold typescript +8.0% by cycles (slower), "},
		{name: "another project", current: changedTypeScript(current, func(checks *performanceTypeScriptChecks) {
			checks.Tree.Digest = other
		}), main: main,
			reasons: map[string]performanceUncomparedReason{"typescript.cold": "OtherReference",
				"typescript.edit": "OtherReference", "typescript.typeEdit": "OtherReference"},
			note: "; cold typescript ran over the project abababab, and main's over 67e28cbd, so not compared, " +
				"1.45 s, was 1.45 s; "},
		{name: "other rounds", current: changedTypeScript(current, func(checks *performanceTypeScriptChecks) {
			checks.Rounds.Edit = 6
		}), main: main,
			reasons: map[string]performanceUncomparedReason{"typescript.cold": "OtherReference",
				"typescript.edit": "OtherReference", "typescript.typeEdit": "OtherReference"},
			note: "; edit typescript took rounds of 3/6/4, and main's of 3/4/4, so not compared, "},
		{name: "an edit that judged more", current: changedTypeScript(current, judging), main: main,
			compared: map[string]float64{"typescript.cold": 0, "typescript.typeEdit": 0},
			reasons:  map[string]performanceUncomparedReason{"typescript.edit": "OtherJudged"},
			note: "; edit typescript judged 400 files afresh where main's judged 1, so its cache answered otherwise, " +
				"so not compared, 0.34 s, was 0.34 s; ", notInAny: "slower"},
		{name: "an edit that judged fewer", current: current, main: changedTypeScript(main, judging),
			compared: map[string]float64{"typescript.cold": 0, "typescript.typeEdit": 0},
			reasons:  map[string]performanceUncomparedReason{"typescript.edit": "OtherJudged"},
			note:     "; edit typescript judged 1 files afresh where main's judged 400, ", notInAny: "faster"},
		{name: "a baseline from before the rows", current: current, main: untimed(main),
			reasons: map[string]performanceUncomparedReason{"typescript.cold": "NotCounted",
				"typescript.edit": "NotCounted", "typescript.typeEdit": "NotCounted"}, side: performanceLastSide,
			note: "; cold typescript wasn't timed in main's record, so not compared, 1.45 s; edit typescript "},
		{name: "a project not timed here", current: untimed(current), main: main,
			reasons: map[string]performanceUncomparedReason{"typescript.cold": "NotCounted",
				"typescript.edit": "NotCounted", "typescript.typeEdit": "NotCounted"}, side: performanceThisSide,
			note: "; cold typescript wasn't timed here, so not compared, was 1.45 s; edit typescript "},
		{name: "a project timed in neither", current: untimed(current), main: untimed(main), notInAny: "typescript"},
		{name: "memory not said", current: changedTypeScript(current, func(checks *performanceTypeScriptChecks) {
			checks.Edit.Memory = []performanceMemory{{PeakBytes: 1 << 30}}
		}), main: main,
			compared: map[string]float64{"typescript.cold": 0, "typescript.typeEdit": 0},
			reasons:  map[string]performanceUncomparedReason{"typescript.edit": "NoMemorySaid"},
			side:     performanceThisSide,
			note:     "; edit typescript doesn't say here what memory it had, so not compared, "},
		{name: "a rule that finds more", current: changedTypeScript(current, finding(490)), main: main,
			compared: map[string]float64{"typescript.cold": 0, "typescript.edit": 0, "typescript.typeEdit": 0},
			note: "; cold typescript +0.0% by instructions (level), 1.45 s, was 1.45 s, it finds 490 where main's " +
				"found 10, so some of this may be the rules' own work; "},
		{name: "rules that found nothing", current: changedTypeScript(current, finding(0)), main: main,
			compared: map[string]float64{"typescript.edit": 0, "typescript.typeEdit": 0},
			reasons:  map[string]performanceUncomparedReason{"typescript.cold": "FoundNothing"},
			note:     "; cold typescript finds nothing where main's found 10, "},
	} {
		read := performanceCompared(row.current, performanceBaseline{record: row.main, found: true})
		for _, name := range names {
			change, isCompared := read.Compared[name]
			want, wantCompared := row.compared[name]
			why := read.Uncompared[name]
			if isCompared != wantCompared || change != want || why.Reason != row.reasons[name] ||
				row.side != "" && why.Reason != "" && why.Side != row.side {
				test.Errorf("%s: %s reads %v (%t), uncompared %+v, want %v (%t) and %q", row.name, name, change,
					isCompared, why, want, wantCompared, row.reasons[name])
			}
			by := performanceByInstructions
			if named, isNamed := row.by[name]; isNamed {
				by = named
			}
			if isCompared && read.ComparedBy[name] != by {
				test.Errorf("%s: %s is decided by %s, want %s", row.name, name, read.ComparedBy[name], by)
			}
		}
		if len(read.Compared) != 3+len(row.compared) {
			test.Errorf("%s: %d rows are compared, want the 3 Go rows and %d", row.name, len(read.Compared),
				len(row.compared))
		}
		if !strings.Contains(read.Note, row.note) || row.notInAny != "" && strings.Contains(read.Note, row.notInAny) {
			test.Errorf("%s: the note doesn't say %q, or says %q:\n%s", row.name, row.note, row.notInAny, read.Note)
		}
	}
	// What each side judged is among the numbers Loom words its own sentence from.
	read := performanceCompared(changedTypeScript(current, judging), performanceBaseline{record: main, found: true})
	contents, marshalError := json.Marshal(read.Uncompared["typescript.edit"])
	if want := `{"reason":"OtherJudged","this":{"files":4806,"findings":10,"judged":400},` +
		`"last":{"files":4806,"findings":10,"judged":1},"said":"`; marshalError != nil ||
		!strings.HasPrefix(string(contents), want) {
		test.Errorf("an edit that judged more says %s (%v), want it to open %s", contents, marshalError, want)
	}
}

// A project that can't be timed costs only itself: the record holds the Go rows and no TypeScript, and the log and the
// measurement say why, whether the script refused it, its digest doesn't read, or its runs aren't rows. A line that
// can't be laid to its run refuses the measurement whole, as any of the script's lines does.
func TestATypeScriptThatCantBeTimedCostsOnlyItself(test *testing.T) {
	test.Parallel()
	said := typeScriptSays()
	const second = "run edit typescript 2 340 2720 170 1 10 4806 10 19900000000 7164000000\n"
	for _, row := range []struct{ name, said, why, refusal string }{
		{"the script refused it", performanceMarker +
			"typescript-refused the project wasn't written: no such package\n",
			"the project wasn't written: no such package", ""},
		{"refused after some of its runs", strings.SplitAfter(said, "phase cold-typescript 7800\n")[0] +
			performanceMarker + "typescript-refused the edit run at typescript, round fill, found 2 type errors\n",
			"the edit run at typescript, round fill, found 2 type errors", ""},
		{"nothing said of it", "", `the script said the project's digest as "", not 40 hexadecimal digits`, ""},
		{"a round short", strings.Replace(said, performanceMarker+second, "", 1), "",
			`Shackler's memory line "edit typescript 2 17179869184 34359738368 - 8589934592" follows another run's ` +
				`line`},
		{"a run that crashed", strings.Replace(said, second,
			"run edit typescript 2 340 2720 170 3 0 4806 0 19900000000 7164000000\n", 1),
			"Shackler's edit run at typescript, round 2, exited 3 with 0 findings", ""},
		{"rounds that found different things", strings.Replace(said, second,
			"run edit typescript 2 340 2720 170 1 9 4806 9 19900000000 7164000000\n", 1),
			"Shackler's edit row at typescript checked 4806 files and 10 findings in round 1, and 4806 files and 9 " +
				"findings in round 2, so its rounds measured different things", ""},
		{"rounds that judged different files", strings.Replace(said, "judged edit typescript 2 1\n",
			"judged edit typescript 2 30\n", 1), "Shackler's edit row at typescript judged 1 files in round 1 and 30 " +
			"in round 2, so its rounds measured different things", ""},
		{"a judged line that counts nothing", strings.Replace(said, "judged edit typescript 2 1\n",
			"judged edit typescript 2 -\n", 1), "", `Shackler's judged line "edit typescript 2 -" counts no files`},
	} {
		if row.said == said {
			test.Fatalf("%s: what the stand-in says is unchanged", row.name)
		}
		reference := measuredReference(test)
		measurement, problem := readPerformance(performanceBox, []byte(strings.ReplaceAll(withTypeScript(
			shacklerSays([]int64{9900, 9700, 9800}), row.said), "COMMIT", performanceFixtureCommit)),
			performanceFixtureCommit, reference.Tag, nil)
		if !strings.HasPrefix(problem, row.refusal) || (problem == "") != (row.refusal == "") {
			test.Errorf("%s: the measurement refuses with %q, want %q", row.name, problem, row.refusal)
		}
		if problem != "" {
			continue
		}
		record := performanceFileOf(measurement, performanceFixtureCommit, "", reference, time.Unix(0, 0))
		if record.Checks.TypeScript != nil || record.Checks.Warm.Reference.Wall.Median != 800 {
			test.Errorf("%s: the record holds %+v", row.name, record.Checks)
		}
		if log := performanceTypeScriptSaid(measurement); !strings.HasPrefix(log, "timed no TypeScript: "+row.why) {
			test.Errorf("%s: the log says %q, want why, %q", row.name, log, row.why)
		}
	}
}

// The whole road, `steward measure` over the stand-in Shackler: the rows are in the record, compared by the names Loom
// reads, and the log says their rates and their memory beside the Go rows'. A landing whose tree writes another project
// than this steward holds says so, and still keeps its numbers under their own digest.
func TestAMeasurementSaysItsTypeScript(test *testing.T) {
	test.Parallel()
	reference := measuredReference(test)
	main := typeScriptPerformance(test, performancePreviousCommit, performanceMainBinary)
	other := strings.Repeat("cd", 20)
	for _, row := range []struct {
		name, said    string
		wants, absent []string
	}{
		{"the project this steward holds", typeScriptSays(), []string{
			"; edit typescript +0.0% by instructions (level), 0.34 s, was 0.34 s; type-edit typescript +0.0% by ",
			`"typescript.typeEdit": 0`, ", warm " + reference.Tag + " 2.93, cold typescript 3.46, edit typescript " +
				"2.48, type-edit typescript 2.91\n",
			" 50% with 32.0 GB free, cold typescript 50% with 32.0 GB free, edit typescript 50% with 32.0 GB free, " +
				"type-edit typescript 50% with 32.0 GB free\n",
			"timeline-root 9.9s, cold-typescript 7.8s, edit-typescript 3.5s, type-edit-typescript 4.9s\n",
		}, []string{"timed no TypeScript", "timed the TypeScript project"}},
		{"another project", strings.Replace(typeScriptSays(), typescript_timing_project.PinnedDigest, other,
			1), []string{
			"steward: Shackler timed the TypeScript project cdcdcdcd, where this steward holds 67e28cbd, so this " +
				"landing changes it\n", `"digest": "` + other + `"`, `"reason": "OtherReference"`,
		}, []string{"timed no TypeScript"}},
		{"none", performanceMarker + "typescript-refused the project wasn't written: no space left\n", []string{
			"steward: Shackler timed no TypeScript: the project wasn't written: no space left\n",
			"cold typescript wasn't timed here, so not compared, was 1.45 s",
		}, []string{`"typescript": {`}},
	} {
		// Not parallel: each case is one short run, and the group is already beside every other test.
		test.Run(row.name, func(test *testing.T) {
			fixture := newPerformanceFixture(test, true)
			writeFixtureFile(test, filepath.Join(fixture.replies, performanceBox+".run"),
				withTypeScript(shacklerSays([]int64{9900, 9700, 9800}), row.said))
			_, output, _, measureError := fixture.measuring(baselineSetting(test, main))
			if measureError != nil {
				test.Fatalf("the measurement failed (%v):\n%s", measureError, output)
			}
			for _, want := range row.wants {
				if !strings.Contains(output, want) {
					test.Errorf("the measurement doesn't say %q:\n%s", want, output)
				}
			}
			for _, absent := range row.absent {
				if strings.Contains(output, absent) {
					test.Errorf("the measurement says %q:\n%s", absent, output)
				}
			}
		})
	}
}

// The script writes the project afresh with the landed tree's own program and times it after every Go row, as a person
// runs cohere, over stores of its own: cold with no cache, then each edit made and taken back in turn, so the hub ends
// as it was written. What the Go rows run and read is the same with it as without it.
func TestTheScriptTimesTheTypeScriptProject(test *testing.T) {
	test.Parallel()
	fixture := newPerformanceScriptFixture(test)
	project := filepath.Join(fixture.scratch, performanceTypeScriptTree)
	hub := filepath.Join(project, filepath.FromSlash(typescript_timing_project.HubPath))
	// What a landing before left there goes, its cache with it.
	writeFixtureFile(test, filepath.Join(project, ".cache", "cohere", "store"), "a landing's before\n")
	ran := func(extra ...string) ([]string, performanceMeasurement) {
		test.Helper()
		if removeError := os.Remove(fixture.runs); removeError != nil && !os.IsNotExist(removeError) {
			test.Fatal(removeError)
		}
		output, measurement, problem := fixture.read(extra...)
		if problem != "" {
			test.Fatalf("the script's measurement didn't read: %s\n%s", problem, output)
		}
		return strings.Split(strings.TrimSpace(string(readMaybeMissing(test, fixture.runs))), "\n"), measurement
	}
	alone, without := ran()
	if !strings.HasPrefix(without.typeScriptUntimed, "the project wasn't written: the stand-in go has no answer") {
		test.Errorf("a project that can't be written reads as %q", without.typeScriptUntimed)
	}
	lines, measurement := ran("PERFORMANCE_TYPESCRIPT=1")
	if measurement.typeScriptUntimed != "" {
		test.Fatalf("the project wasn't timed: %s", measurement.typeScriptUntimed)
	}
	if len(lines) <= len(alone) || !slices.Equal(lines[:len(alone)], alone) {
		test.Fatalf("the Go rows ran\n%s\nwant them as they run alone\n%s", strings.Join(lines, "\n"),
			strings.Join(alone, "\n"))
	}
	wants := []struct {
		key, store, hub, flags string
		judged                 int
	}{
		{"cold typescript fill", "none", "written", " --no-cache", 3},
		{"cold typescript fill", "none", "written", " --no-cache", 3},
		{"cold typescript 1", "none", "written", " --no-cache", 3},
		{"cold typescript 2", "none", "written", " --no-cache", 3},
		{"cold typescript 3", "none", "written", " --no-cache", 3},
		{"edit typescript fill", "none", "written", "", 3},
		{"edit typescript fill", "kept", "comment", "", 1},
		{"edit typescript fill", "kept", "written", "", 1},
		{"edit typescript 1", "kept", "comment", "", 1},
		{"edit typescript 2", "kept", "written", "", 1},
		{"edit typescript 3", "kept", "comment", "", 1},
		{"edit typescript 4", "kept", "written", "", 1},
		{"type-edit typescript 1", "kept", "member", "", 1},
		{"type-edit typescript 2", "kept", "written", "", 1},
		{"type-edit typescript 3", "kept", "member", "", 1},
		{"type-edit typescript 4", "kept", "written", "", 1},
	}
	runs := measurement.runs[len(without.runs):]
	if len(runs) != len(wants) || len(lines) != len(alone)+len(wants) {
		test.Fatalf("the project was run %d times and said %d, want %d:\n%s", len(lines)-len(alone), len(runs),
			len(wants), strings.Join(lines[len(alone):], "\n"))
	}
	for index, want := range wants {
		run, line := runs[index], lines[len(alone)+index]
		if key := performanceRunKey(run.mode, run.tree, run.round); key != want.key {
			test.Errorf("run %d is %s, want %s", index, key, want.key)
		}
		// Its own system store, and no mark of a Go child, which is the empty word between the two.
		if asked := "store=" + want.store + " directory=" + filepath.Join(project, ".cache", "cohere") + " " + project +
			" " + filepath.Join(fixture.scratch, "typescript-system") + "  --json --no-fix" + want.flags + " hub=" +
			want.hub; line != asked {
			test.Errorf("%s ran as\n%s\nwant\n%s", want.key, line, asked)
		}
		raised := int64(0)
		if want.hub == "member" {
			raised = 24 << 30
		}
		if run.filesWalked != 3 || run.findingsPrinted != 1 || run.findingsSummarized != 1 || run.judged == nil ||
			*run.judged != want.judged || run.memory.LimitBytes != 16<<30 || run.memory.AvailableBytes != 32<<30 ||
			run.memory.RaisedToBytes != raised || run.memory.PeakBytes <= 0 {
			test.Errorf("%s reads as %+v, judging %s", want.key, run, judgedSaid(run))
		}
	}
	if contents := string(readMaybeMissing(test, hub)); contents !=
		"export interface SuccessInterface<Value> {\n    readonly value: Value;\n}\n" {
		test.Errorf("the hub ends as %q, not as it was written", contents)
	}
	if entries, readError := os.ReadDir(project); readError != nil || len(entries) != 2 {
		test.Errorf("the project holds %v (%v), want its sources and cohere's cache alone", entries, readError)
	}

	// A type error stops the project's rows, and nothing else.
	_, erred := ran("PERFORMANCE_TYPESCRIPT=TypeErrors")
	if !strings.HasPrefix(erred.typeScriptUntimed, "the type-edit run at typescript, round 1, found 2 type errors: ") ||
		erred.timeline == nil {
		test.Errorf("a project with type errors reads as %q", erred.typeScriptUntimed)
	}
}

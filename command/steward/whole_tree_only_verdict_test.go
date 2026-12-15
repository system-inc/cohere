//go:build unix

package main

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// wholeTreeOnlyOutput is a run of the due whole tree readers alone as sharedBoxGate prints it in that mode
// (macBoxWholeTreeOnlyLine), at commit on darwin/arm64: its checks' steps, then plain, the whole-tree job's events,
// after boxApartMarker when it holds any, then, when race holds any, boxRaceMarker and the whole-tree-race job's.
func wholeTreeOnlyOutput(commit string, plain []string, race []string) []byte {
	lines := []string{boxMarker + commit + " on darwin/arm64", boxStepMarker + "toolchain 1",
		boxStepMarker + "modules 0", boxStepMarker + "before-parts 0"}
	if len(plain) > 0 {
		lines = append(append(append(lines, boxApartMarker), plain...), boxStepMarker+wholeTreeJobStep+" 3")
	}
	if len(race) > 0 {
		lines = append(append(append(lines, boxRaceMarker), race...), boxStepMarker+wholeTreeRaceJobStep+" 4")
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// A run of the due whole tree readers alone is read as a verdict of its own (readWholeTreeOnlyRun): its module half
// holds the whole-tree job alone, or nothing when only -race runs are due, and each due reader must be said in its
// half, passed or failed. It still names the commit and the platform it tested, and a reader that failed reads as
// failed. A package no due reader is, the module's own run among them, says the run wasn't the readers' alone, and
// refuses it.
func TestARunOfTheWholeTreeReadersAloneIsReadAsItsOwnVerdict(test *testing.T) {
	test.Parallel()
	commit := strings.Repeat("a", 40)
	const reader = "example.com/module/internal/reader"
	const racer = "example.com/module/internal/racer"
	passed := func(importPath string) string { return `{"Action":"pass","Package":"` + importPath + `"}` }
	failed := func(importPath string) string { return `{"Action":"fail","Package":"` + importPath + `"}` }
	exited := errors.New("exit status 1")
	for _, row := range []struct {
		name               string
		output             []byte
		runError           error
		plainDue, raceDue  []string
		refusal            string
		failed, raceFailed []string
	}{
		{name: "a plain reader that passed", output: wholeTreeOnlyOutput(commit, []string{passed(reader)}, nil),
			plainDue: []string{reader}},
		{name: "only a -race reader due, its module half empty",
			output: wholeTreeOnlyOutput(commit, nil, []string{passed(racer)}), raceDue: []string{racer}},
		{name: "both halves", output: wholeTreeOnlyOutput(commit, []string{passed(reader)}, []string{passed(racer)}),
			plainDue: []string{reader}, raceDue: []string{racer}},
		{name: "a plain reader that failed reads as failed", runError: exited,
			output: wholeTreeOnlyOutput(commit, []string{failed(reader)}, nil), plainDue: []string{reader},
			failed: []string{reader}},
		{name: "a -race reader that failed reads as failed", runError: exited,
			output: wholeTreeOnlyOutput(commit, nil, []string{failed(racer)}), raceDue: []string{racer},
			raceFailed: []string{racer}},
		{name: "a run that never said its commit", output: []byte(boxApartMarker + "\n" + passed(reader) + "\n"),
			plainDue: []string{reader}, refusal: "never said what it tested"},
		{name: "a run of another commit", output: wholeTreeOnlyOutput(strings.Repeat("b", 40),
			[]string{passed(reader)}, nil), plainDue: []string{reader}, refusal: "tested bbbbbbbb, not aaaaaaaa"},
		{name: "a run that never said its platform", output: []byte(boxMarker + commit + "\n" + passed(reader) + "\n"),
			plainDue: []string{reader}, refusal: "never said which platform"},
		{name: "a due reader the run never said",
			output:   wholeTreeOnlyOutput(commit, []string{passed(reader)}, nil),
			plainDue: []string{reader, racer}, refusal: "said nothing of the due whole tree reader " + racer},
		{name: "a due -race reader the run never said",
			output:   wholeTreeOnlyOutput(commit, []string{passed(reader)}, nil),
			plainDue: []string{reader}, raceDue: []string{racer},
			refusal: "said nothing of the due whole tree reader " + racer + " -race"},
		{name: "the module's own run", output: wholeTreeOnlyOutput(commit, []string{passed("example.com/module"),
			passed(reader)}, nil), plainDue: []string{reader},
			refusal: "ran example.com/module, which no due whole tree reader is"},
		{name: "a token's -race run", output: wholeTreeOnlyOutput(commit, nil, []string{passed(racer),
			passed(reader)}), raceDue: []string{racer},
			refusal: "ran " + reader + " -race, which no due whole tree reader is"},
		{name: "a run that ended with nothing failing", runError: exited,
			output: wholeTreeOnlyOutput(commit, []string{passed(reader)}, nil), plainDue: []string{reader},
			refusal: "with no test failing"},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			verdict, refusal := readWholeTreeOnlyRun(row.output, row.runError, "Shackler", commit, row.plainDue,
				row.raceDue)
			if row.refusal != "" {
				if !strings.Contains(refusal, row.refusal) {
					test.Errorf("the run was read as %q, want it refused saying %q", refusal, row.refusal)
				}
				return
			}
			if refusal != "" {
				test.Fatalf("the run was refused: %s", refusal)
			}
			if verdict.commit != commit || verdict.operatingSystem != "darwin" || verdict.architecture != "arm64" {
				test.Errorf("the verdict names %s on %s/%s", verdict.commit, verdict.operatingSystem,
					verdict.architecture)
			}
			var raceFailed []string
			if verdict.race != nil {
				raceFailed = verdict.race.packagesFailed
			}
			if !slices.Equal(verdict.packagesFailed, row.failed) || !slices.Equal(raceFailed, row.raceFailed) {
				test.Errorf("the verdict failed %q and under -race %q, want %q and %q", verdict.packagesFailed,
					raceFailed, row.failed, row.raceFailed)
			}
		})
	}
}

// The integrate job's own reading of its run is as strict as ever beside it: a module half that passed nothing is no
// verdict there, though a run of the whole tree readers alone reads one whose -race readers alone were due.
func TestTheIntegrateJobsReadingStillRefusesAModuleHalfThatPassedNothing(test *testing.T) {
	test.Parallel()
	commit := strings.Repeat("a", 40)
	output := wholeTreeOnlyOutput(commit, nil, []string{`{"Action":"pass","Package":"example.com/racer"}`})
	if _, refusal := readBoxRun(output, nil, "Shackler", commit, nil); !strings.Contains(refusal,
		"passed no package") {
		test.Errorf("the integrate job read a module half that passed nothing as %q, want it refused", refusal)
	}
	if _, refusal := readWholeTreeOnlyRun(output, nil, "Shackler", commit, nil,
		[]string{"example.com/racer"}); refusal != "" {
		test.Errorf("the whole tree readers' run alone was refused: %s", refusal)
	}
}

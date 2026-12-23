package main

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/tools/txtar"
)

// TestEveryPlantedCaseReads: every case the command carries is one it can lay.
func TestEveryPlantedCaseReads(test *testing.T) {
	test.Parallel()
	cases, readError := readPlantedCases()
	if readError != nil {
		test.Fatal(readError)
	}
	if len(cases) == 0 {
		test.Fatal("the command carries no planted case")
	}
	for _, each := range cases {
		root := test.TempDir()
		if layError := each.layBefore(root); layError != nil {
			test.Errorf("%s before its edit: %v", each.name, layError)
			continue
		}
		if layError := each.layEdited(root); layError != nil {
			test.Errorf("%s after its edits: %v", each.name, layError)
		}
	}
}

// TestEarlierEditsAreMadeInOrder: the earlier edits are laid one after another, each over the last, and the planted one
// over them all.
func TestEarlierEditsAreMadeInOrder(test *testing.T) {
	test.Parallel()
	planted, readError := readPlantedCase("case", []byte("About it.\n-- before/A.ts --\nbefore\n"+
		"-- earlier-2/A.ts --\nsecond\n-- earlier-1/A.ts --\nfirst\n-- earlier-1/B.ts --\nfirst\n"+
		"-- after/A.ts --\nafter\n"))
	if readError != nil {
		test.Fatal(readError)
	}
	root := test.TempDir()
	for _, row := range []struct {
		lay    func() error
		first  string
		second string
	}{
		{func() error { return planted.layEarlier(root, 0) }, "before\n", ""},
		{func() error { return planted.layEarlier(root, 1) }, "first\n", "first\n"},
		{func() error { return planted.layEarlier(root, 2) }, "second\n", "first\n"},
		{func() error { return planted.layEdited(root) }, "after\n", "first\n"},
	} {
		if layError := row.lay(); layError != nil {
			test.Fatal(layError)
		}
		for name, want := range map[string]string{"A.ts": row.first, "B.ts": row.second} {
			held, readError := os.ReadFile(filepath.Join(root, name))
			if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
				test.Fatal(readError)
			}
			if string(held) != want {
				test.Errorf("%s holds %q, want %q", name, held, want)
			}
		}
	}
}

// TestAPlantedCaseThatSaysLessThanItSeemsIsRefused: a setting misspelled, no edit, or no words.
func TestAPlantedCaseThatSaysLessThanItSeemsIsRefused(test *testing.T) {
	test.Parallel()
	for contents, want := range map[string]string{
		"About it.\nstil: a control\n-- after/A.ts --\n":      `the setting "stil"`,
		"About it.\nopen: #a on bare\n-- after/A.ts --\n":     "needs open and shows together",
		"About it.\nshows: exit code\n-- after/A.ts --\n":     "needs open and shows together",
		"About it.\nopen: #a\n-- after/A.ts --\n":             "needs the road it shows on",
		"About it.\n-- before/A.ts --\n":                      "plants no edit",
		"-- after/A.ts --\n":                                  "says nothing",
		"About it.\n-- later/A.ts --\n":                       "no before/, earlier-1/, after/ or removed/",
		"About it.\n-- after/../A.ts --\n":                    "no before/, earlier-1/, after/ or removed/",
		"About it.\n-- earlier-1/A.ts --\n":                   "plants no edit",
		"About it.\n-- earlier-2/A.ts --\n-- after/A.ts --\n": "none is earlier-1/",
	} {
		_, readError := readPlantedCase("case", []byte(contents))
		if readError == nil || !strings.Contains(readError.Error(), want) {
			test.Errorf("%q: %v, want %q", contents, readError, want)
		}
	}
}

// TestACaseIsHeldToWhatItSaysOfItself: an edit that moves no cold answer proves nothing unless the case is a control,
// a control's must move none, and a hole marked open fails once it closes.
func TestACaseIsHeldToWhatItSaysOfItself(test *testing.T) {
	test.Parallel()
	const known = `cold only: {"kind":"finding","rule":"SA1019","path":"/work/a.go","line":7}`
	shows := []string{"exit code: cached 0, cold 1", "cold only: finding SA1019 a.go:7", `summary "" verdict`}
	shown := []string{"exit code: cached 0, cold 1", secondRun + known,
		`summary "" verdict: cached "pass", cold "fail"`}
	for _, row := range []struct {
		name string
		held plantedCase
		made step
		want outcome
	}{
		{"an edit that moves the answer, agreed on", plantedCase{}, step{Outcome: outcomeAgrees, ColdMoved: true},
			outcomeAgrees},
		{"an edit that moves nothing", plantedCase{}, step{Outcome: outcomeAgrees}, outcomeDiffers},
		{"a control", plantedCase{still: "a comment"}, step{Outcome: outcomeAgrees}, outcomeAgrees},
		{"a control that moves the answer", plantedCase{still: "a comment"},
			step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeDiffers},
		{"an open hole that shows", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: shown}, outcomeOpen},
		{"another finding behind an open hole", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: append(slices.Clone(shown),
				`cold only: {"kind":"finding","rule":"SA1019","path":"/work/b.go","line":7}`)}, outcomeDiffers},
		{"a summary's field behind an open hole", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: append(slices.Clone(shown),
				`summary "" gaps: cached 1, cold 0`)}, outcomeDiffers},
		{"an exit code behind an open hole", plantedCase{open: map[string]string{roadBare: "#a"}, shows: shows[1:]},
			step{Outcome: outcomeDiffers, ColdMoved: true, Differences: shown}, outcomeDiffers},
		{"an open hole that closed", plantedCase{open: map[string]string{roadBare: "#a"}},
			step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeDiffers},
		{"a hole open on another road, agreed on here", plantedCase{open: map[string]string{roadInstalled: "#a"}},
			step{Outcome: outcomeAgrees, ColdMoved: true}, outcomeAgrees},
		{"a hole open on another road, showing here", plantedCase{open: map[string]string{roadInstalled: "#a"}},
			step{Outcome: outcomeDiffers, ColdMoved: true}, outcomeDiffers},
	} {
		row.held.judge(&row.made, road{name: roadBare})
		if row.made.Outcome != row.want {
			test.Errorf("%s: %s, want %s", row.name, row.made.Outcome, row.want)
		}
	}
}

// TestAFileThatHoldsItsContentsIsLeftAlone: putting a project back moves the time of no file that didn't change, since
// a moved time makes cohere look again, and a cache that never noticed the planted edit would go unseen.
func TestAFileThatHoldsItsContentsIsLeftAlone(test *testing.T) {
	test.Parallel()
	root := test.TempDir()
	planted := plantedCase{files: []txtar.File{{Name: "before/A.ts", Data: []byte("held\n")}}}
	if layError := planted.layBefore(root); layError != nil {
		test.Fatal(layError)
	}
	place, long := filepath.Join(root, "A.ts"), time.Unix(1, 0)
	if timesError := os.Chtimes(place, long, long); timesError != nil {
		test.Fatal(timesError)
	}
	if layError := planted.layBefore(root); layError != nil {
		test.Fatal(layError)
	}
	if held, statError := os.Stat(place); statError != nil || !held.ModTime().Equal(long) {
		test.Errorf("an unchanged file was written again: %v (%v)", held.ModTime(), statError)
	}
}

// TestARoadThatWritesHasAProjectOfItsOwn: a bare run rewrites files and they are put back, which moves their times, so
// it never runs in the project the roads that only read replay whole over.
func TestARoadThatWritesHasAProjectOfItsOwn(test *testing.T) {
	test.Parallel()
	planted, readError := readPlantedCase("case",
		[]byte("About it.\n-- before/answer.ts --\nclean\n-- after/answer.ts --\nnot clean\n"))
	if readError != nil {
		test.Fatal(readError)
	}
	work := test.TempDir()
	steps, runError := runPlanted(options{cohere: standInCohere(test, standInHonest), bare: true, work: work}, planted,
		io.Discard, io.Discard)
	if runError != nil {
		test.Fatal(runError)
	}
	for index, want := range []struct{ road, folder string }{{roadInstalled, "reading"}, {roadBare, "writing"}} {
		if len(steps) != 2 || steps[index].Road != want.road || steps[index].Outcome != outcomeAgrees {
			test.Fatalf("the steps are %+v, want one that agrees on each of the two roads", steps)
		}
		place := filepath.Join(work, "planted", "case", want.folder, "project", "answer.ts")
		if held, heldError := os.ReadFile(place); heldError != nil || string(held) != "not clean\n" {
			test.Errorf("the %s road's own project holds %q (%v), want the case after its edit",
				want.road, held, heldError)
		}
	}
}

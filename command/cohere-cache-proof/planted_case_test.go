package main

import (
	"os"
	"path/filepath"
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
		if layError := each.layAfter(root); layError != nil {
			test.Errorf("%s after its edit: %v", each.name, layError)
		}
	}
}

// TestAPlantedCaseThatSaysLessThanItSeemsIsRefused: a setting misspelled, no edit, or no words.
func TestAPlantedCaseThatSaysLessThanItSeemsIsRefused(test *testing.T) {
	test.Parallel()
	for contents, want := range map[string]string{
		"About it.\nstil: a control\n-- after/A.ts --\n": `the setting "stil"`,
		"About it.\nopen: #a\n-- after/A.ts --\n":        "needs the road it shows on",
		"About it.\n-- before/A.ts --\n":                 "plants no edit",
		"-- after/A.ts --\n":                             "says nothing",
		"About it.\n-- later/A.ts --\n":                  "no before/, after/ or removed/",
		"About it.\n-- after/../A.ts --\n":               "no before/, after/ or removed/",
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
		{"an open hole that shows", plantedCase{open: map[string]string{roadBare: "#a"}},
			step{Outcome: outcomeDiffers, ColdMoved: true}, outcomeOpen},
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

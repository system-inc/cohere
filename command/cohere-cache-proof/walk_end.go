package main

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// walkEnd is what a walk came to: its steps, and how many commits were passed over (walk.notLaid).
type walkEnd struct {
	steps   []step
	notLaid int
	planted bool
}

// conclude says what the steps came to and returns the exit code. Agreement alone proves nothing, so each road has to
// have replayed something, and over real commits to have reached lint with it: a tree with type errors stops every run
// before lint, and nothing is kept of it. A planted case answers for itself, by an edit that must move the cold answer
// (judge) and caches that held it (judgeEmpty), and most of them end in a type error, so there a replay is enough.
// One that doesn't is the case's own fault, with an exit code of its own, since it says nothing against cohere. A road
// on which no case at all replayed anything is no case's fault, so it comes first.
//
// It says how many runs were replayed whole, since a walk that never saw one has tested none: over a new tree, which a
// real commit seldom allows, and over the same tree again, which shows the run cache was answering when the next came.
// It says how many files were fixed, since a road that writes tests nothing where there is nothing to fix. The rules
// that read other files, Tailwind's among them, are replayed apart from the rest and run again when what they read
// moves, so it says how many runs replayed them all.
func (ended walkEnd) conclude(output io.Writer) int {
	proving := map[string]int{}
	counted := map[outcome]int{}
	replaying, linting, moved, whole, againWhole, fixed, everyRule := 0, 0, 0, 0, 0, 0, 0
	for _, each := range ended.steps {
		counted[each.Outcome]++
		isReplaying := each.Account.isReplaying()
		proved := 0
		if isReplaying && (ended.planted || each.Account.LintReached) {
			proved = 1
		}
		proving[each.Road] += proved
		if isReplaying {
			replaying++
		}
		if each.Account.LintReached {
			linting++
		}
		if each.ColdMoved {
			moved++
		}
		fixed += each.Account.FilesFixed
		if each.Account.isReplayingEveryRule() {
			everyRule++
		}
		if each.Account.ReplayedWhole {
			whole++
		}
		if each.AgainWhole {
			againWhole++
		}
	}
	idle := []string{}
	for _, road := range slices.Sorted(maps.Keys(proving)) {
		if proving[road] == 0 {
			idle = append(idle, road)
		}
	}
	verdict, exitCode := "every cached run agrees with its cold run", 0
	switch {
	case counted[outcomeDiffers] > 0:
		verdict, exitCode = fmt.Sprintf("%d cached runs differ from their cold runs", counted[outcomeDiffers]), 1
	case replaying == 0:
		verdict, exitCode = "no cached run replayed anything, so nothing was proved", 2
	case len(idle) > 0:
		verdict, exitCode = fmt.Sprintf("nothing was proved of the road %s, no cached run of which replayed anything "+
			"and reached lint", strings.Join(idle, ", nor of ")), 2
	case counted[outcomeEmpty]+counted[outcomeMisstated] > 0:
		verdict, exitCode = fmt.Sprintf("no cached run differs from its cold run, but %d planted steps tested no "+
			"cache and %d aren't what their case says, so those prove nothing", counted[outcomeEmpty],
			counted[outcomeMisstated]), 3
	case counted[outcomeExplained]+counted[outcomeOpen]+counted[outcomeSpared] > 0:
		verdict = fmt.Sprintf("%d agree, %d differ as another cold run does too, %d by a hole known and open, and %d "+
			"say why they can test no cache", counted[outcomeAgrees], counted[outcomeExplained], counted[outcomeOpen],
			counted[outcomeSpared])
	}
	if exitCode == 0 && moved == 0 {
		verdict += ", and no edit moved a cold answer, so a cache that replayed everything would say the same"
	}
	if _, writeError := fmt.Fprintf(output, "%d steps: %s; %d replayed something and %d showed no replay, %d reached "+
		"lint, %d moved the cold answer, %d replayed whole over a new tree and %d over the same one again, "+
		"%d with every rule that reads other files replayed, %d files fixed, "+
		"%d explained, %d open holes, %d commits not laid\n",
		len(ended.steps), verdict, replaying, len(ended.steps)-replaying, linting, moved, whole, againWhole,
		everyRule, fixed, counted[outcomeExplained], counted[outcomeOpen],
		ended.notLaid); writeError != nil {
		return 2
	}
	return exitCode
}

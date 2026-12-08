package main

import (
	"bytes"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Where the Tests step's time goes (#8p2wqhg). On 39 integrations that ran their parts one after another, the parts'
// step lines added up to 65% of the step: each job had about 55 s, 210 to 260 s or 350 to 385 s that no part named,
// growing with how much of load's whole tree verdicts were judged again, and nothing on the log said where. So the
// step is cut into phases, every moment of tests() in one of them, and each phase says its seconds once the step ends,
// on every way out, the sum of the lines the step's own seconds.

// testsRestPhase is the phase that holds what no other names, said last.
const testsRestPhase = "the rest"

// testsPhases times the phases of the tests step. Each moment belongs to the phase last entered, read from now, one
// clock for every phase, a phase entered again adding to what it held, so its line is every stretch of it summed.
type testsPhases struct {
	now     func() time.Time
	order   []string
	spent   map[string]time.Duration
	current string
	since   time.Time
}

// newTestsPhases is testsPhases on the process's clock, which reads monotonic time, so a wall clock set while the
// tests run moves no phase.
func newTestsPhases() *testsPhases {
	return &testsPhases{now: time.Now, spent: map[string]time.Duration{}}
}

// enter ends the phase in force, adding its stretch to it, starts phase, and returns the moment it read, which ends
// the one and starts the other.
func (phases *testsPhases) enter(phase string) time.Time {
	moment := phases.now()
	if phases.current != "" {
		phases.spent[phases.current] += moment.Sub(phases.since)
	}
	if _, seen := phases.spent[phase]; !seen {
		phases.order = append(phases.order, phase)
		phases.spent[phase] = 0
	}
	phases.current, phases.since = phase, moment
	return moment
}

// lines are each phase entered and its seconds, `<phase> <seconds>s`, in the order each was first entered but
// testsRestPhase, which comes last, the phase in force ended now.
func (phases *testsPhases) lines() []string {
	if phases.current != "" {
		moment := phases.now()
		phases.spent[phases.current] += moment.Sub(phases.since)
		phases.since = moment
	}
	ordered := slices.DeleteFunc(slices.Clone(phases.order), func(phase string) bool { return phase == testsRestPhase })
	if _, rest := phases.spent[testsRestPhase]; rest {
		ordered = append(ordered, testsRestPhase)
	}
	lines := make([]string, 0, len(ordered))
	for _, phase := range ordered {
		lines = append(lines, phase+" "+integrateJobSeconds(phases.spent[phase]))
	}
	return lines
}

// say says each of the phases' lines on job's account, `tests <phase> <seconds>s`.
func (phases *testsPhases) say(job *integrateJobRun) {
	for _, line := range phases.lines() {
		job.say("tests %s", line)
	}
}

// cutScriptEnd is output, the tests' script's, without its last boxScriptEndedMarker line, the moment that line says
// the script ended, in whole seconds since the Unix epoch, and whether it said one that reads. The line is cut before
// any reader of the output sees it, so the run reads as it did before the script said it, and its last words, which a
// refusal quotes, are still the run's own.
func cutScriptEnd(output []byte) ([]byte, int64, bool) {
	start := bytes.LastIndex(output, []byte("\n"+boxScriptEndedMarker))
	if start >= 0 {
		start++
	} else if bytes.HasPrefix(output, []byte(boxScriptEndedMarker)) {
		start = 0
	} else {
		return output, 0, false
	}
	end := len(output)
	if newline := bytes.IndexByte(output[start:], '\n'); newline >= 0 {
		end = start + newline + 1
	}
	said := strings.TrimSpace(string(output[start+len(boxScriptEndedMarker) : end]))
	cut := slices.Concat(output[:start], output[end:])
	ended, parseError := strconv.ParseInt(said, 10, 64)
	if parseError != nil {
		return cut, 0, false
	}
	return cut, ended, true
}

// afterScriptEnd is output with the script's end cut from it (cutScriptEnd), and the account's line of how long after
// that end the script's run returned, at returned, once what the script left in its group was stopped: time a child
// that outlived the script spent holding its output open, or stopping it. Both moments are this machine's wall clock,
// the script's from `date +%s` in whole seconds, so the line says whole seconds, true to within one. A script that said
// no end, one killed or refused before its tests' stage began, is said so.
func afterScriptEnd(output []byte, returned time.Time) ([]byte, string) {
	cut, ended, said := cutScriptEnd(output)
	if !said {
		return cut, "tests after the script's end unread: the script said no end"
	}
	return cut, fmt.Sprintf("tests after the script's end %ds", max(returned.Unix()-ended, 0))
}

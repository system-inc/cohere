package driver

import (
	"bufio"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// fixCrashes gathers the rules that crashed while the fix phase asked them about text it had rewritten. Its workers
// settle files side by side, so it is safe for several at once.
type fixCrashes struct {
	lock  sync.Mutex
	found []runCrash
}

// keep keeps crash, once for each rule on each file, and returns it as the run says it, with whether it is new. A file
// is asked about again after every pass that changed it, and a rule that crashed on one pass's text usually crashes on
// the next's.
func (crashes *fixCrashes) keep(crash program.RuleCrash) (runCrash, bool) {
	made := runCrash{
		Path:   filepath.Clean(crash.FileName),
		Rule:   crash.RuleName,
		Cause:  fmt.Sprint(crash.Cause),
		Fixing: true,
	}
	crashes.lock.Lock()
	defer crashes.lock.Unlock()
	if slices.ContainsFunc(crashes.found, made.isSameRuleAndFile) {
		return made, false
	}
	crashes.found = append(crashes.found, made)
	return made, true
}

// add is keep for a caller that names every crash later, from sorted.
func (crashes *fixCrashes) add(crash program.RuleCrash) {
	// Ignored: what was kept, and whether it is new, are sorted's to say.
	_, _ = crashes.keep(crash)
}

// sorted is every crash kept, by file and then by rule, whichever worker met it first.
func (crashes *fixCrashes) sorted() []runCrash {
	crashes.lock.Lock()
	defer crashes.lock.Unlock()
	return slices.SortedFunc(slices.Values(crashes.found), func(first runCrash, second runCrash) int {
		if byPath := strings.Compare(first.Path, second.Path); byPath != 0 {
			return byPath
		}
		return strings.Compare(first.Rule, second.Rule)
	})
}

// nameFixCrashes names each crash of the fix phase that lint didn't, a rule's or the formatter's, once, and counts it
// as lint counts its own, so it fails the run. Every end of a run comes through here.
//
// A crash on a file as the fix phase found it is lint's to name wherever lint ran, since lint asked every rule about
// the file as it stands. A run that only fixes has no lint, and one a type error stopped never reached it (#51yf0eg).
// A crash on what the fixes made of a file is named here on every run, since one that writes nothing never has lint ask
// about that text, and so is a file the formatter failed on, since lint formats nothing.
//
// Mutates: invocation the crashes join its summary's gaps
// Mutates: report it says the run fell short when nothing else had
func nameFixCrashes(invocation *cohereInvocation, report *pipelineReport, out *bufio.Writer) {
	gaps := &invocation.summary.Gaps
	hasLinted := slices.ContainsFunc(report.records, func(phase phaseRecord) bool {
		return phase.Name == phaseLint && (phase.Outcome == outcomeRan || phase.Outcome == outcomeReused)
	})
	var unnamed []runCrash
	files, verdicts, fixes, formats := 0, 0, 0, 0
	for _, crash := range invocation.fixCrashes {
		isLints := hasLinted && !crash.Fixing && !crash.Formatting
		if isLints || slices.ContainsFunc(gaps.Crashes, crash.isSameRuleAndFile) ||
			slices.ContainsFunc(unnamed, crash.isSameRuleAndFile) {
			continue
		}
		unnamed = append(unnamed, crash)
		switch {
		case crash.Formatting:
			formats++
		case crash.Rule == "":
			files++
		case crash.Fixing:
			fixes++
		default:
			verdicts++
		}
	}
	invocation.fixCrashes = nil
	if len(unnamed) == 0 {
		return
	}
	for _, crash := range unnamed {
		printCrash(invocation, out, crash)
	}
	printCrashGroups(invocation, out, unnamed)
	if invocation.output.Mode == outputVerbose {
		for _, crash := range unnamed {
			writeCrashedNote(out, crash)
		}
	}
	switch crashed := gaps.RuleCrashes + verdicts + fixes; {
	case verdicts+fixes == 0 || gaps.Unread != "" && gaps.RuleCrashes == 0:
		// No rule crashed, or the run already says what else it couldn't check.
	case crashed == fixes:
		gaps.Unread = counted(fixes, "rule crash while fixing", "rule crashes while fixing")
	case crashed == verdicts:
		gaps.Unread = missingVerdicts(verdicts)
	default:
		gaps.Unread = counted(crashed, "rule crash", "rule crashes")
	}
	if formats > 0 {
		failed := counted(formats, "file the formatter failed on", "files the formatter failed on")
		if gaps.Unread != "" {
			failed = gaps.Unread + ", " + failed
		}
		gaps.Unread = failed
	}
	gaps.CrashedFiles += files
	gaps.RuleCrashes += verdicts + fixes + formats
	gaps.Crashes = slices.Concat(gaps.Crashes, unnamed)
	switch {
	case report.incompleteBeyondPhases != "":
	case files > 0:
		report.incompleteBeyondPhases = namedGapsSentence
	case formats == len(unnamed):
		report.incompleteBeyondPhases = namedFormatGapsSentence
	default:
		report.incompleteBeyondPhases = namedRuleGapsSentence
	}
}

// missingVerdicts is what the footer says of count rules that each crashed on a file.
func missingVerdicts(count int) string {
	return counted(count, "rule crash left a file's verdict missing", "rule crashes left files' verdicts missing")
}

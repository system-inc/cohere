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

// nameFixCrashes names each crash of the fix phase that lint didn't, a rule's or the formatter's, and counts it as lint
// counts its own, so it fails the run. Lint asks the rules about the files as they stand, and on a run that writes
// nothing those are never the text a rule crashed on, so without this such a crash would be said nowhere. Every end of
// a run comes through here, one whose lint was never reached included.
//
// Mutates: invocation the crashes join its summary's gaps
// Mutates: report it says the run fell short when nothing else had
func nameFixCrashes(invocation *cohereInvocation, report *pipelineReport, out *bufio.Writer) {
	gaps := &invocation.summary.Gaps
	unnamed := slices.DeleteFunc(slices.Clone(invocation.fixCrashes), func(crash runCrash) bool {
		return slices.ContainsFunc(gaps.Crashes, crash.isSameRuleAndFile)
	})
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
	formatting := 0
	for _, crash := range unnamed {
		if crash.Formatting {
			formatting++
		}
	}
	if fixing := len(unnamed) - formatting; fixing > 0 {
		if gaps.Unread == "" {
			gaps.Unread = counted(fixing, "rule crash while fixing", "rule crashes while fixing")
		} else if gaps.RuleCrashes > 0 {
			gaps.Unread = counted(gaps.RuleCrashes+fixing, "rule crash", "rule crashes")
		}
	}
	if formatting > 0 {
		failed := counted(formatting, "file the formatter failed on", "files the formatter failed on")
		if gaps.Unread == "" {
			gaps.Unread = failed
		} else {
			gaps.Unread += ", " + failed
		}
	}
	gaps.RuleCrashes += len(unnamed)
	gaps.Crashes = slices.Concat(gaps.Crashes, unnamed)
	if report.incompleteBeyondPhases == "" {
		report.incompleteBeyondPhases = namedRuleGapsSentence
		if formatting == len(unnamed) {
			report.incompleteBeyondPhases = namedFormatGapsSentence
		}
	}
}

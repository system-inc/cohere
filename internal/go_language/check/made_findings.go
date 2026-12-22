package check

import (
	"golang.org/x/tools/go/analysis"
	"golang.org/x/tools/go/packages"

	"github.com/system-inc/cohere/internal/go_language/check/checker"
	"github.com/system-inc/cohere/internal/go_language/findings_account"
	"github.com/system-inc/cohere/internal/go_language/rule"
)

// madeFindings is a new account of every finding that came into a run (#p34jyy2): what each rule made or took from the
// host's run on each package, by the tally of the one action the gather reads there, or by the count a restored entry
// holds beside its findings. It's a walk of its own over the same actions and entries, reading no finding, so one the
// gather passes over is in the account all the same, with nothing to say where it went.
//
// Those actions are rootsOf's (rootActions), and no other action's reports are counted. A package the first wave
// analyzed and the second analyzed again has two, and the later stands. And printf, a rule that learns facts, runs on
// every dependency for its facts, where what it reports was never asked for: a dependency of the project's own is
// analyzed as a package given too, or by the test variant that holds its files, and is counted there.
//
// files are each analyzed package's files (analyzedFiles), which say which one cgo wrote of its own and which it
// translated from which.
//
// A finding of a package restored from the host's run is taken: the host's account holds it as made, in this run of
// cohere. One the findings cache restored was made by the run that wrote the entry, which is over, so it's made here.
func madeFindings(
	analyzers []*analysis.Analyzer,
	ruleOf map[*analysis.Analyzer]rule.Rule,
	analyzed []*packages.Package,
	gathering []gatheredPackage,
	rootsOf [][]*checker.Action,
	session *CacheSession,
	files map[*packages.Package][]storedFile,
) *findings_account.Account {
	account := findings_account.New()
	for packageIndex, analyzedPackage := range analyzed {
		for _, file := range files[analyzedPackage] {
			if file.WrittenByCgo {
				account.WrittenByCgo(file.Name)
			}
			if file.Translation != "" {
				account.Translated(file.Translation, file.Name)
			}
		}
		if restored := gathering[packageIndex].restored; restored != nil {
			countRestored := account.Made
			if session.takenFromHost(analyzedPackage) {
				countRestored = account.Taken
			}
			for analyzer, counts := range restored.counts {
				counted, isAsked := ruleOf[analyzer]
				if !isAsked {
					continue
				}
				for _, made := range counts.made {
					countRestored(counted.Name, made.File, made.Count)
				}
				for _, move := range counts.moved {
					account.Moved(counted.Name, move.From, move.To, move.Count)
				}
			}
			continue
		}
		for analyzerIndex, analyzer := range analyzers {
			ruleName := ruleOf[analyzer].Name
			action := rootsOf[analyzerIndex][packageIndex]
			if action == nil {
				// The gather refuses the run, which has no account then, as it does over an entry that lacks the rule.
				continue
			}
			tally := action.Tally()
			for file, count := range tally.Made {
				account.Made(ruleName, file, count)
			}
			for file, count := range tally.Taken {
				account.Taken(ruleName, file, count)
			}
		}
	}
	return account
}

// crashedFindings counts every finding of tally, a rule's on a package it did not finish on, as dropped for the crash
// the gather records there, the one place it's called. A rule can stop in the middle of any hand-off, its walk, a
// shard's or its action's replay, so what each held then is no count of what it lost. All of it is lost, by the rule a
// crash is judged by, so the tally itself is the count: a finding of the action that is written all the same went out
// twice, and is named. It's the one drop whose count is read from what came in, and only because the run says it's
// incomplete there: every other step counts its own drops, or a finding it lost would explain itself.
func crashedFindings(account *findings_account.Account, ruleName string, tally findings_account.Tally) {
	for _, file := range tally.Files() {
		account.Dropped(findings_account.Crashed, ruleName, file, tally.Made[file]+tally.Taken[file])
	}
}

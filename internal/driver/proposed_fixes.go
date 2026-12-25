package driver

import (
	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/program"
)

// proposedFixes is what a round's files are asked for their repairs from. The guard keeps it after the round, to settle
// a file again without a fix it holds, so it holds what that takes and nothing else of the round (fixRound).
type proposedFixes struct {
	graph *program.Graph
	// writable and repositoryRoot are where the run may write, and write is whether it does.
	writable       formatScope
	repositoryRoot string
	write          bool

	// byFileName is the repairs of the walk's findings, by the file they are in.
	byFileName map[string][]edit.Proposal
	// linted is every file the walk ran the rules over, in the form the candidates are keyed by.
	linted map[string]bool
	// typed is the rules that rest on types, and readsProgram those whose repairs runtimeHold holds where a runtime
	// type-checks: each that reads the program.
	typed        map[string]bool
	readsProgram map[string]bool
	// runtimeHold is what the runtimes judge, read only for a walk that proposed a repair it could hold. The zero hold
	// holds nothing.
	runtimeHold runtimeFixHold
	// madeUp holds every repair that may rest on types, where TypeScript's checker gave up on one: it hands the answer
	// it made up to every rule after with no word, so the repair would be on disk before anyone read that a type ran
	// out.
	madeUp fixHeld
}

// heldForRuntimes is whether a repair of ruleName in fileName is the runtimes' to judge.
func (proposed *proposedFixes) heldForRuntimes(fileName string, ruleName string) bool {
	return proposed.readsProgram[ruleName] && proposed.runtimeHold.held[fileName] ||
		ruleName == settings.UnusedDisable && proposed.runtimeHold.linted[fileName]
}

// propose is what a file's fixpoint asks for proposals. The first pass reuses the proposals already
// collected; later passes re-lint the rewritten text. Reusing them for the first pass and only the
// first pass is what keeps offsets honest: a proposal is valid exactly against the text it was
// computed from.
//
// relint is how a later pass gets its proposals: the rules, asked by the worker that settles the file.
func (proposed *proposedFixes) propose(fileName string, relint edit.Propose) edit.Propose {
	firstPass := proposed.byFileName[fileName]
	used := false

	// A format candidate outside the repository the run writes, the project above a library the run started
	// in, is never fixed on a whole-tree run. Its first-pass proposals were withheld above, and without this its
	// later passes re-linted the formatted text and applied them anyway: formatting one file rewrote it under
	// nexus/consistency-no-multiline-arrow-function on a run that reported those fixes as not applied.
	//
	// A format candidate the walk never linted is formatted and never fixed either, for the same reason:
	// no rule ran over it, so no finding was reported for it, and a fix landing there is a repair nobody
	// was told about. It was costly as well as wrong. angular/angular's deploy-docs-site action keeps a
	// 2.8 MB esbuild bundle beside a tsconfig that does not include it; the format pass printed it, every
	// later pass re-linted all 2.8 MB with every rule, and `--no-fix` reported prefer-template, strict and
	// more as rewrites of a vendored file the lint phase never looked at (#xn1k1gz).
	fixesWithheld := !proposed.linted[fileName] ||
		proposed.writable.Everything && proposed.repositoryRoot != "" && unwritableRepository(proposed.repositoryRoot,
			fileName) != ""

	return func(_ string, text string) ([]edit.Proposal, error) {
		if !used {
			used = true
			return firstPass, nil
		}
		if fixesWithheld {
			return nil, nil
		}
		proposals, relintError := relint(fileName, text)
		warnOnly := !proposed.write && unusedDisableSeverity(proposed.graph.LintConfiguration,
			fileName) == settings.SeverityWarn
		if proposed.runtimeHold.held[fileName] || warnOnly || proposed.madeUp != (fixHeld{}) {
			kept := proposals[:0]
			for _, proposal := range proposals {
				held := proposed.heldForRuntimes(fileName, proposal.RuleName) ||
					proposed.madeUp != (fixHeld{}) && restsOnTypes(proposal.RuleName, proposed.typed)
				if !held && !(warnOnly && proposal.RuleName == settings.UnusedDisable) {
					kept = append(kept, proposal)
				}
			}
			proposals = kept
		}
		return proposals, relintError
	}
}

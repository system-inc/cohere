//go:build cohere_rules

package driver

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
)

/*
 * A disable comment withholds the repair as well as the finding.
 *
 * The lint path filters every diagnostic through `directives.Suppresses` before reporting it
 * (`internal/typescript_language/program/walk.go:500`). The fix path did not build that index at all, so a rule's
 * finding was correctly withheld and its fix was applied anyway.
 *
 * That combination is worse than either half alone. Both linters report nothing on the disabled
 * line, both fixers rewrite it, and the file changes with no diagnostic explaining why. The only
 * evidence is in `git diff`, which is the last place anyone looks after a formatting pass.
 *
 * It cost a real repair rather than being theoretical.
 * `libraries/structure/source/router/hooks/useRouter.ts` carries a deliberate disable for
 * `nexus/import-no-forbidden-source`, because that module is the implementation the navigation
 * barrel re-exports and importing through the barrel closes a cycle that makes the hook's own type
 * `any`. A fixer run reverted it and reintroduced 108 findings across five rules.
 *
 * # Why this rule and not a more interesting one
 *
 * `relinter.proposals` re-parses the text it is given and does not wire parent pointers, so any rule
 * consulting `node.Parent` reports nothing here regardless of suppression. `no-else-return` was the
 * first choice and failed for exactly that reason, with its unsuppressed control going red, which
 * is what a control is for. `no-debugger` asks nothing of the tree above the node, so it fires on a
 * bare parse and isolates the suppression question from the parsing one.
 *
 * # The unsuppressed cases are the load-bearing half
 *
 * A repair that withheld every fix, or that failed to build the index and returned nothing, would
 * satisfy a table written only from the suppressed cases.
 */
func TestFixPathHonoursADisableComment(test *testing.T) {
	test.Parallel()

	const body = "function f() {\n    debugger;\n}\n"

	for name, testCase := range map[string]struct {
		text          string
		wantProposals bool
	}{
		"unsuppressed": {
			text:          body,
			wantProposals: true,
		},
		"suppressedForTheFile": {
			text:          "/* eslint-disable no-debugger */\n" + body,
			wantProposals: false,
		},
		"suppressedForTheLine": {
			text:          "function f() {\n    // eslint-disable-next-line no-debugger\n    debugger;\n}\n",
			wantProposals: false,
		},
		"suppressedForADifferentRule": {
			// A disable naming another rule must not withhold this one's repair. Without this case
			// an implementation that suppressed everything would pass.
			text:          "/* eslint-disable no-console */\n" + body,
			wantProposals: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rules := []rule.Entry{rule_testing.EntryOf(test, core.NoDebugger)}
			asked := newRelinter(&program.Graph{}, rules, noCrash(test))
			proposals, proposalsError := asked.proposals("/Probe.ts", testCase.text)
			if proposalsError != nil {
				test.Fatalf("asking the rules again: %v", proposalsError)
			}
			if got := len(proposals) > 0; got != testCase.wantProposals {
				test.Errorf("proposals = %d, want %s", len(proposals),
					map[bool]string{true: "at least one", false: "none"}[testCase.wantProposals])
			}
		})
	}
}

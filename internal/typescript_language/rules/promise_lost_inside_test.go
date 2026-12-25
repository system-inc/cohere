package rules

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// promiseLostInsideFindings is what subject reports of source with no options, each as the text it points at.
func promiseLostInsideFindings[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	source string,
) []string {
	test.Helper()
	contents := promiseNobodyWaitsForDeclarations + source
	files := map[string]string{"file.ts": contents, "library.d.ts": promiseNobodyWaitsForLibrary}
	result := rule_testing.RunTypedFilesGuarded(test, subject, files, "file.ts", rule.Given[Options]{},
		rule_testing.Guards{})
	return reportedTexts(result.Diagnostics, rule_testing.FixtureText(contents))
}

// TestWhoSpeaksOfWhatIsLostInsideACaughtFunction: nothing gets out of a function that catches everything itself, and
// something may still be lost inside it. This holds which other rule says so, since no-misused-promises may only leave
// a loss alone where one does (#gz30c3q).
func TestWhoSpeaksOfWhatIsLostInsideACaughtFunction(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source        string
		floating      []string
		empty         []string
		emptyFunction []string
	}{
		"a promise let go in the try": {
			source:   `setInterval(async () => { try { load(); } catch { names.pop(); } });`,
			floating: []string{"load();"},
		},
		"one let go with void, which none of these reports": {
			source: `setInterval(async () => { try { void load(); } catch { names.pop(); } });`,
		},
		"an empty catch": {
			source: `setInterval(async () => { try { await load(); } catch {} });`,
			empty:  []string{"{}"},
		},
		"an empty catch that says why": {
			source: `setInterval(async () => { try { await load(); } catch { /* tried again in a second */ } });`,
		},
		"an empty .catch": {
			source:        `setInterval(() => upload('a').catch(() => {}));`,
			emptyFunction: []string{"{}"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			if got := promiseLostInsideFindings(test, typescript.NoFloatingPromises, row.source); !slices.Equal(
				got, row.floating) {
				test.Errorf("no-floating-promises reported %q, want %q", got, row.floating)
			}
			if got := promiseLostInsideFindings(test, core.NoEmpty, row.source); !slices.Equal(got, row.empty) {
				test.Errorf("no-empty reported %q, want %q", got, row.empty)
			}
			if got := promiseLostInsideFindings(test, core.NoEmptyFunction, row.source); !slices.Equal(
				got, row.emptyFunction) {
				test.Errorf("no-empty-function reported %q, want %q", got, row.emptyFunction)
			}
		})
	}
}

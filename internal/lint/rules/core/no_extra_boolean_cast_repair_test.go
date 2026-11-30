package core

import (
	"sort"
	"testing"

	"github.com/system-inc/cohere/internal/lint/rule"
	"github.com/system-inc/cohere/internal/lint/testing"
)

// noExtraBooleanCastRepairCase is one repair upstream's `expect_fix` vector asserts: the source, the
// source after every repair is applied, and the options it runs under.
type noExtraBooleanCastRepairCase struct {
	sourceText string
	wantSource string
	options    rule.Given[NoExtraBooleanCastOptions]
}

// The Boolean-call repairs, asserted through the shared harness.
//
// These 199 entries are the ones whose only finding is a redundant `Boolean(...)`, so every repair
// is a Fix and `rule_testing.ExpectFixedSource` can apply them. It is the shelf's assertion and it
// refuses overlapping fixes rather than guessing which wins, which is stricter than anything written
// here would be.
//
// The expected output is upstream's own, from the `expect_fix` vector its Tester runs. That is the
// assertion the message-id cases structurally cannot make: a rule reporting the right finding at the
// wrong span, or writing the right text over the wrong bytes, passes all 441 of them and is broken.
func TestNoExtraBooleanCastFixesBooleanCalls(test *testing.T) {
	test.Parallel()

	for _, testCase := range noExtraBooleanCastBooleanCallRepairCases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFixedSource(test,
				rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile,
					testCase.sourceText, testCase.options), testCase.wantSource)
		})
	}
}

// The repairs that involve a double negation, which the shared harness cannot apply.
//
// `rule_testing.ExpectFixedSource` reads Fixes only, and correctly so: a Suggestion is not something the
// fix pass applies, and a harness that silently applied one would be asserting a rewrite that never
// happens in production. These 183 entries each carry at least one `!!` finding, whose repair is a
// Suggestion, so they are applied here instead.
//
// Upstream's expected output covers them because its own tester applies suggestions alongside fixes.
// Comparing against it is still the right assertion: it says what the offered repair would produce
// if a human took it, which is exactly what a suggestion promises.
func TestNoExtraBooleanCastSuggestsTheRightRepairs(test *testing.T) {
	test.Parallel()

	for _, testCase := range noExtraBooleanCastDoubleNegationRepairCases {
		test.Run(testCase.sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, NoExtraBooleanCast, extraBooleanCastFile,
				testCase.sourceText, testCase.options)
			if got := applyEveryRepair(testCase.sourceText, result); got != testCase.wantSource {
				test.Fatalf("applying the repairs gave %q, wanted %q", got, testCase.wantSource)
			}
		})
	}
}

// applyEveryRepair rewrites source with every repair a run proposed, back to front.
//
// Both kinds, because upstream's expected-output vector was produced by a tester that applies
// suggestions alongside fixes, so comparing against it with fixes only would fail on the 177 entries
// whose only repair is the `!!` removal.
//
// Back to front so no surviving edit is measured against text that moved under it, which is the same
// ordering `internal/fix` uses. Overlapping repairs are skipped rather than applied: a nested cast
// such as `Boolean(Boolean(a))` reports twice with the outer repair spanning the inner one, and
// upstream's fixer lands one pass too.
func applyEveryRepair(sourceText string, result rule_testing.Result) string {
	type edit struct {
		start int
		end   int
		text  string
	}

	edits := []edit{}
	for _, diagnostic := range result.Diagnostics {
		for _, repair := range diagnostic.Fixes {
			edits = append(edits, edit{repair.Range.Pos(), repair.Range.End(), repair.Text})
		}
		for _, suggestion := range diagnostic.Suggestions {
			for _, repair := range suggestion.Fixes {
				edits = append(edits, edit{repair.Range.Pos(), repair.Range.End(), repair.Text})
			}
		}
	}
	sort.Slice(edits, func(first int, second int) bool {
		if edits[first].start != edits[second].start {
			return edits[first].start < edits[second].start
		}
		return edits[first].end > edits[second].end
	})

	// Keep the first of any overlapping group, which after the sort above is the outermost.
	kept := []edit{}
	lastEnd := -1
	for _, candidate := range edits {
		if candidate.start < lastEnd {
			continue
		}
		kept = append(kept, candidate)
		lastEnd = candidate.end
	}

	rewritten := sourceText
	for index := len(kept) - 1; index >= 0; index-- {
		rewritten = rewritten[:kept[index].start] + kept[index].text + rewritten[kept[index].end:]
	}
	return rewritten
}

// The two findings carry different repair kinds, and collapsing them is the defect this pins.
//
// `Boolean(x)` unwrapping is a Fix the fix pass applies unattended. `!!x` removal is a Suggestion a
// human chooses. Upstream declares exactly this with `conditional_fix_or_conditional_suggestion`,
// which is the only occurrence of that declaration in its 946 rules, so there is no second rule to
// copy the shape from and nothing else in this package would notice if the two were swapped.
func TestNoExtraBooleanCastSplitsFixFromSuggestion(test *testing.T) {
	test.Parallel()

	booleanCall := rule_testing.Run(test, NoExtraBooleanCast, extraBooleanCastFile, "if (Boolean(foo)) {}")
	if len(booleanCall.Diagnostics) != 1 {
		test.Fatalf("wanted one finding for the Boolean call, got %d", len(booleanCall.Diagnostics))
	}
	if len(booleanCall.Diagnostics[0].Fixes) != 1 {
		test.Fatalf("the Boolean call should carry exactly one Fix, got %d",
			len(booleanCall.Diagnostics[0].Fixes))
	}
	if len(booleanCall.Diagnostics[0].Suggestions) != 0 {
		test.Fatalf("the Boolean call should carry no Suggestion, got %d",
			len(booleanCall.Diagnostics[0].Suggestions))
	}

	doubleNegation := rule_testing.Run(test, NoExtraBooleanCast, extraBooleanCastFile, "if (!!foo) {}")
	if len(doubleNegation.Diagnostics) != 1 {
		test.Fatalf("wanted one finding for the double negation, got %d",
			len(doubleNegation.Diagnostics))
	}
	if len(doubleNegation.Diagnostics[0].Fixes) != 0 {
		test.Fatalf("the double negation should carry no Fix, got %d",
			len(doubleNegation.Diagnostics[0].Fixes))
	}
	if len(doubleNegation.Diagnostics[0].Suggestions) != 1 {
		test.Fatalf("the double negation should carry exactly one Suggestion, got %d",
			len(doubleNegation.Diagnostics[0].Suggestions))
	}
}

// The findings upstream emits with no repair at all, which the fix vector cannot show.
//
// Upstream's `expect_fix` vector is an allowlist rather than a census, so a case missing from it
// proves nothing on its own. These two are read from the rule body instead: more than one argument,
// or a spread, hits `fixer.noop()`, because there is no single expression `Boolean(...foo)` reduces
// to without knowing what `foo` holds.
func TestNoExtraBooleanCastDeclinesToRepairMultipleArguments(test *testing.T) {
	test.Parallel()

	cases := []string{"!Boolean(...foo);", "!Boolean(foo, bar());"}

	for _, sourceText := range cases {
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, NoExtraBooleanCast, extraBooleanCastFile, sourceText)
			if len(result.Diagnostics) != 1 {
				test.Fatalf("wanted one finding, got %d", len(result.Diagnostics))
			}
			if len(result.Diagnostics[0].Fixes) != 0 ||
				len(result.Diagnostics[0].Suggestions) != 0 {
				test.Fatalf("wanted a finding with no repair, got %d fixes and %d suggestions",
					len(result.Diagnostics[0].Fixes), len(result.Diagnostics[0].Suggestions))
			}
		})
	}
}

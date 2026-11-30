package react

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// The corpus is oxc's 325 cases, with every verdict re-derived from React rather than from oxc.
//
// oxc's own pass/fail split is deliberately not the expectation. React is this rule's authority and
// the two disagree on seven inputs, so using the split would have pinned the reimplementation
// wherever it is wrong. Each case in exhaustiveDepsFiresFirstHalf and exhaustiveDepsFiresSecondHalf
// was run through eslint-plugin-react-hooks 7.1.1 via the ESLint Linter API with
// `@typescript-eslint/parser`, and each message it produced was mapped to this rule's message id.
// Every string is byte-identical to oxc's file; only the verdicts come from elsewhere.
//
// One note about the parser, because it produced a confident wrong answer first. Run with the
// default JavaScript parser, this same comparison reported eleven disagreements. Seven were the
// probe failing to parse TypeScript, which surfaces as a parse error rather than as a finding, so
// those cases read as React declining inputs it actually reports on. A probe that cannot read its
// input agrees with everything.
//
// Findings are expected in source position order, which is this rule's emission order: entries in
// the dependency array are reported as the array is read, and the finding about the array as a
// whole comes last. ESLint reports the summary first, so an expectation copied from its output
// order would be wrong about eleven cases while being right about every id.
func TestExhaustiveDepsFires(test *testing.T) {
	test.Parallel()

	cases := slices.Concat(exhaustiveDepsFiresFirstHalf, exhaustiveDepsFiresSecondHalf)

	for index, testCase := range cases {
		test.Run(exhaustiveDepsCaseName(index, testCase.sourceText), func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test,
				rule_testing.RunTyped(test, ExhaustiveDeps, exhaustiveDepsFile, testCase.sourceText),
				testCase.wantIds...)
		})
	}
}

// exhaustiveDepsFiringCase is one corpus input and the ids React reports on it. The rows are split
// across two files only to keep each file small; the test joins them back in corpus order.
type exhaustiveDepsFiringCase struct {
	sourceText string
	wantIds    []string
}

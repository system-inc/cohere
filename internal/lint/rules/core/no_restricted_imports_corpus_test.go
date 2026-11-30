package core

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// The corpus is ESLint's own, extracted mechanically rather than retyped.
//
// `/tmp/lint-sources-fresh/eslint/tests/lib/rules/no-restricted-imports.js` was loaded with its
// RuleTester stubbed, then every case was replayed against the installed ESLint 10.8.1 rule through
// the Linter API under `sourceType: module` with the typescript-eslint parser and a `.ts` filename,
// which is the only configuration cohere has. The rows' expectations are what the installed rule
// answered, not what the corpus file annotates. They agree with upstream's own annotations exactly:
// 111 cases upstream calls valid reported nothing, 152 it calls invalid reported, and zero disagreed
// in either direction.
//
// One row then departs from that measurement, and it is marked at the line in
// noRestrictedImportsJavaScriptValidCases. Its source carries an `// eslint-disable-line` comment,
// so what the oracle recorded was ESLint's suppression layer removing a finding the rule had already
// produced. cohere suppresses outside the rule, so the rule's own verdict is what belongs in a rule
// fixture. Verified by re-running the same source without the comment, which reports. That makes
// 153 reporting rows here against the oracle's 152.
//
// The clone (10.10.0) and the installed build (10.8.1) hold byte-identical copies of this rule,
// checked with diff, so there is no version drift to reason about.
//
// Upstream's options are a positional array with four legal shapes; ours is one struct, and the
// decoder is where the four collapse. The rows are written in the collapsed shape, so a row
// that came from `["error", "foo"]` reads as one path entry named `foo`.
func noRestrictedImportsCases() []noRestrictedImportsCase {
	// The rows live in the files beside this one, a function per upstream array, joined here in
	// upstream's order.
	return slices.Concat(
		noRestrictedImportsJavaScriptValidCases(),
		noRestrictedImportsJavaScriptInvalidCases(),
		noRestrictedImportsTypeScriptCases(),
	)
}

// TestNoRestrictedImportsMatchesUpstream replays the whole corpus.
func TestNoRestrictedImportsMatchesUpstream(test *testing.T) {
	test.Parallel()

	cases := noRestrictedImportsCases()

	reporting := 0
	for _, testCase := range cases {
		if len(testCase.wantIds) > 0 {
			reporting++
		}
	}
	if len(cases) != 263 {
		test.Fatalf("expected 263 corpus cases, have %d", len(cases))
	}
	if reporting != 153 {
		test.Fatalf("expected 153 reporting cases, have %d", reporting)
	}

	for _, testCase := range cases {
		result := runNoRestrictedImports(test, testCase)
		rule_testing.ExpectFindings(test, result, testCase.wantIds...)
	}
}

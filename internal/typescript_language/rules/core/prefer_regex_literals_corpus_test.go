package core

import (
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

/*
 * ESLint 10.8.1's prefer-regex-literals, run through the installed rule under @typescript-eslint/parser
 * over the edges the move onto the shelf's ReferenceTracker raised (#jjfa7qb), with every finding's id,
 * text and byte offset written here as ESLint answered: RegExp reached through an alias, a parenthesized
 * callee, globalThis and a pattern destructured from it, a local RegExp and a parameter named RegExp.
 *
 * These are the edges ESLint's own test corpus does not hold. Its rows are judged for place and message
 * id by TestCohereAgreesWithEsLintsCoreCorpus in internal/typescript_language/registry.
 *
 * One edge is left out because the rule departs from ESLint there, as the tracker does for every rule
 * on it: `window.RegExp('a')`, which ESLint reports only under browser globals, and which the tracker
 * follows, since an undeclared `window` is the runtime's global object here. Its own test says so.
 */
func TestPreferRegexLiteralsAgreesWithEsLint(test *testing.T) {
	test.Parallel()

	decode := rule.DecodeOptionsInto[PreferRegexLiteralsOptions]()
	cases := []struct {
		options string
		code    string
		want    []string
	}{
		{"", "const R = RegExp; new R('a');", []string{"unexpectedRegExp new R('a')@18"}},
		{"", "(RegExp)('a');", []string{"unexpectedRegExp (RegExp)('a')@0"}},
		{"", "globalThis.RegExp('a');", []string{"unexpectedRegExp globalThis.RegExp('a')@0"}},
		{"", "let RegExp; new RegExp('a');", []string{}},
		{"", "const r = RegExp; r('a', 'g');", []string{"unexpectedRegExp r('a', 'g')@18"}},
		{
			"{\"disallowRedundantWrapping\":true}",
			"const R = RegExp; new R(/a/);",
			[]string{"unexpectedRedundantRegExp new R(/a/)@18"},
		},
		{"", "const {RegExp: R} = globalThis; new R('a');", []string{"unexpectedRegExp new R('a')@32"}},
		{
			"",
			"const R = globalThis.RegExp; R(String.raw`\\d`);",
			[]string{"unexpectedRegExp R(String.raw`\\d`)@29"},
		},
		{"", "function f(RegExp) { return RegExp('a'); }", []string{}},
		{"", "new RegExp(x);", []string{}},
	}

	for index, testCase := range cases {
		var options rule.Given[PreferRegexLiteralsOptions]
		if testCase.options != "" {
			decoded, decodeError := decode([]byte(testCase.options))
			if decodeError != nil {
				test.Fatalf(
					"case %d: ESLint accepts %s and the decoder refused it: %v",
					index,
					testCase.options,
					decodeError,
				)
			}
			options = rule.Configured(decoded)
		}
		result := rule_testing.RunTypedVerbatimGiven(
			test,
			PreferRegexLiterals,
			"input.ts",
			testCase.code,
			options,
		)
		source := result.SourceFile.Text()
		got := []string{}
		for _, diagnostic := range result.Diagnostics {
			got = append(got, fmt.Sprintf("%s %s@%d", diagnostic.Message.Id,
				source[diagnostic.Range.Pos():diagnostic.Range.End()], diagnostic.Range.Pos()))
		}
		want := append([]string{}, testCase.want...)
		sort.Strings(got)
		sort.Strings(want)
		if strings.Join(got, "\n") != strings.Join(want, "\n") {
			test.Errorf(
				"case %d (%s): %q\n got: %q\nwant: %q",
				index,
				testCase.options,
				testCase.code,
				got,
				want,
			)
		}
	}
}

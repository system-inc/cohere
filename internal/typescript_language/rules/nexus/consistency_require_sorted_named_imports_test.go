package nexus

import (
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const consistencyRequireSortedNamedImportsFile = "/repository/source/Thing.ts"

// sortedNamedImportsSource joins lines into a file, each ending in a line break.
func sortedNamedImportsSource(lines ...string) string {
	return strings.Join(lines, "\n") + "\n"
}

// sortedNamedImportsFixCases are the lists the rule reports and puts in order. Each names the part of the rule it
// pins, so a red case says which part broke.
var sortedNamedImportsFixCases = []struct {
	name   string
	source string
	fixed  string
	// braces is the reported span's text, the list's braces and what they hold.
	braces string
}{
	{
		name: "the task's own example",
		source: "import { swapArrayElements, arrayCompact, arrayFromLength, arrayGetRandom, arrayRequireRandom } " +
			"from '@nexus/source/collections/Array';\n",
		fixed: "import { arrayCompact, arrayFromLength, arrayGetRandom, arrayRequireRandom, swapArrayElements } " +
			"from '@nexus/source/collections/Array';\n",
		braces: "{ swapArrayElements, arrayCompact, arrayFromLength, arrayGetRandom, arrayRequireRandom }",
	},
	{
		name:   "case is folded, so a lowercase name is not put after every capital",
		source: "import { swap, Array } from 'm';\n",
		fixed:  "import { Array, swap } from 'm';\n",
		braces: "{ swap, Array }",
	},
	{
		name:   "a tie in folded names breaks with uppercase first",
		source: "import { ab, Ab, AB } from 'm';\n",
		fixed:  "import { AB, Ab, ab } from 'm';\n",
		braces: "{ ab, Ab, AB }",
	},
	{
		name:   "a type-only member sorts by its name",
		source: "import { type Zed, alpha } from 'm';\n",
		fixed:  "import { alpha, type Zed } from 'm';\n",
		braces: "{ type Zed, alpha }",
	},
	{
		name:   "a type-only member is not put after every plain one",
		source: "import { beta, type Alpha } from 'm';\n",
		fixed:  "import { type Alpha, beta } from 'm';\n",
		braces: "{ beta, type Alpha }",
	},
	{
		name:   "an alias sorts by the name the module exports",
		source: "import { b, a as zebra } from 'm';\n",
		fixed:  "import { a as zebra, b } from 'm';\n",
		braces: "{ b, a as zebra }",
	},
	{
		name:   "default as a name sorts as default",
		source: "import { zeta, default as Thing } from 'm';\n",
		fixed:  "import { default as Thing, zeta } from 'm';\n",
		braces: "{ zeta, default as Thing }",
	},
	{
		name:   "a string name sorts by its text",
		source: "import { 'b-c' as bc, 'A-b' as ab } from 'm';\n",
		fixed:  "import { 'A-b' as ab, 'b-c' as bc } from 'm';\n",
		braces: "{ 'b-c' as bc, 'A-b' as ab }",
	},
	{
		// Folding is per rune with no locale, and the order after it is by bytes: `ä` and `é` fold from their
		// capitals, sort after `z`, and `Ärger` comes before `ärger` on the byte tie.
		name:   "a name outside ASCII folds by rune and sorts after every ASCII letter",
		source: "import { ärger, Zeta, Écrire, éclat, Ärger, alpha } from 'm';\n",
		fixed:  "import { alpha, Zeta, Ärger, ärger, éclat, Écrire } from 'm';\n",
		braces: "{ ärger, Zeta, Écrire, éclat, Ärger, alpha }",
	},
	{
		name:   "a default import stays outside the braces",
		source: "import Thing, { zeta, alpha } from 'm';\n",
		fixed:  "import Thing, { alpha, zeta } from 'm';\n",
		braces: "{ zeta, alpha }",
	},
	{
		name:   "import type",
		source: "import type { Zeta, Alpha } from 'm';\n",
		fixed:  "import type { Alpha, Zeta } from 'm';\n",
		braces: "{ Zeta, Alpha }",
	},
	{
		name:   "export from",
		source: "export { zeta, alpha } from 'm';\n",
		fixed:  "export { alpha, zeta } from 'm';\n",
		braces: "{ zeta, alpha }",
	},
	{
		name:   "export type from",
		source: "export type { Zeta, Alpha } from 'm';\n",
		fixed:  "export type { Alpha, Zeta } from 'm';\n",
		braces: "{ Zeta, Alpha }",
	},
	{
		name:   "an exported alias sorts by the name the module exports",
		source: "export { b, a as zebra } from 'm';\n",
		fixed:  "export { a as zebra, b } from 'm';\n",
		braces: "{ b, a as zebra }",
	},
	{
		name:   "two re-exports of one name sort by their local names",
		source: "export { a as zeta, a as beta } from 'm';\n",
		fixed:  "export { a as beta, a as zeta } from 'm';\n",
		braces: "{ a as zeta, a as beta }",
	},
	{
		name:   "an import inside an ambient module",
		source: "declare module 'thing' {\n    import { zeta, alpha } from 'm';\n}\n",
		fixed:  "declare module 'thing' {\n    import { alpha, zeta } from 'm';\n}\n",
		braces: "{ zeta, alpha }",
	},
	{
		name: "a multi-line list keeps its trailing comma, and each comment rides with its specifier",
		source: sortedNamedImportsSource(
			"import {",
			"    // Leading note about zeta",
			"    zeta, // why zeta",
			"    /* beta */ beta,",
			"    alpha, // why alpha",
			"} from 'm';",
		),
		fixed: sortedNamedImportsSource(
			"import {",
			"    alpha, // why alpha",
			"    /* beta */ beta,",
			"    // Leading note about zeta",
			"    zeta, // why zeta",
			"} from 'm';",
		),
		braces: "{\n    // Leading note about zeta\n    zeta, // why zeta\n    /* beta */ beta,\n    alpha, // why alpha\n}",
	},
	{
		name: "a multi-line list with no trailing comma keeps none, and the last specifier's comment moves with it",
		source: sortedNamedImportsSource(
			"export {",
			"    zeta,",
			"    alpha // why alpha",
			"} from 'm';",
		),
		fixed: sortedNamedImportsSource(
			"export {",
			"    alpha, // why alpha",
			"    zeta",
			"} from 'm';",
		),
		braces: "{\n    zeta,\n    alpha // why alpha\n}",
	},
	{
		name: "a comment on the brace's line stays with it, and one above the closing brace stays there",
		source: sortedNamedImportsSource(
			"import { // the array helpers",
			"    zeta,",
			"    alpha,",
			"    // more to come",
			"} from 'm';",
		),
		fixed: sortedNamedImportsSource(
			"import { // the array helpers",
			"    alpha,",
			"    zeta,",
			"    // more to come",
			"} from 'm';",
		),
		braces: "{ // the array helpers\n    zeta,\n    alpha,\n    // more to come\n}",
	},
	{
		name:   "on one line, a comment before a specifier leads it and one before its comma stays glued to it",
		source: "import { c /* C */, /* B */ b, a } from 'm';\n",
		fixed:  "import { a, /* B */ b, c /* C */ } from 'm';\n",
		braces: "{ c /* C */, /* B */ b, a }",
	},
	{
		name:   "on one line, a comment after a comma leads the specifier after it",
		source: "import { b, /* A */ a } from 'm';\n",
		fixed:  "import { /* A */ a, b } from 'm';\n",
		braces: "{ b, /* A */ a }",
	},
	{
		name:   "on one line, a comment before the first specifier leads it",
		source: "import { /* B */ b, a } from 'm';\n",
		fixed:  "import { a, /* B */ b } from 'm';\n",
		braces: "{ /* B */ b, a }",
	},
	{
		name:   "on one line, a comment before the closing brace stays glued to the last specifier",
		source: "import { c, b /* B */ } from 'm';\n",
		fixed:  "import { b /* B */, c } from 'm';\n",
		braces: "{ c, b /* B */ }",
	},
	{
		name:   "a comment between type and the name moves inside its specifier",
		source: "import { type /* why */ Zed, alpha } from 'm';\n",
		fixed:  "import { alpha, type /* why */ Zed } from 'm';\n",
		braces: "{ type /* why */ Zed, alpha }",
	},
}

func TestConsistencyRequireSortedNamedImportsFixes(test *testing.T) {
	test.Parallel()

	for _, testCase := range sortedNamedImportsFixCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				consistencyRequireSortedNamedImportsFile, testCase.source)
			rule_testing.ExpectFindings(test, result, "namesNotSorted")
			span := result.Diagnostics[0].Range
			if reported := testCase.source[span.Pos():span.End()]; reported != testCase.braces {
				test.Fatalf("the finding covers %q, want the list's braces %q", reported, testCase.braces)
			}
			rule_testing.ExpectFixedSource(test, result, testCase.fixed)
		})
	}
}

// The fix is run twice over every fix case, the second time over the text the first one wrote, and the second
// must propose nothing. It applies the fixes itself rather than reading the case's expected text, so a fix that
// writes a list the rule still reports goes red here even where the expected text agrees with the fix.
func TestConsistencyRequireSortedNamedImportsFixIsIdempotent(test *testing.T) {
	test.Parallel()

	for _, testCase := range sortedNamedImportsFixCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			first := rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				consistencyRequireSortedNamedImportsFile, testCase.source)
			once := applySortedNamedImportsFixes(test, testCase.source, first.Diagnostics)
			if once == testCase.source {
				test.Fatal("the first pass changed nothing, so there is no second pass to judge")
			}
			second := rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				consistencyRequireSortedNamedImportsFile, once)
			rule_testing.ExpectClean(test, second)
			if twice := applySortedNamedImportsFixes(test, once, second.Diagnostics); twice != once {
				test.Fatalf("the second pass changed the text:\n  %q\nto\n  %q", once, twice)
			}
		})
	}
}

// applySortedNamedImportsFixes writes every fix the findings carry into the source, back to front.
func applySortedNamedImportsFixes(test *testing.T, source string, diagnostics []rule.Diagnostic) string {
	test.Helper()
	fixes := []rule.Fix{}
	for _, diagnostic := range diagnostics {
		fixes = append(fixes, diagnostic.Fixes...)
	}
	sort.Slice(fixes, func(first int, second int) bool {
		return fixes[first].Range.Pos() > fixes[second].Range.Pos()
	})
	written := source
	for _, fix := range fixes {
		written = written[:fix.Range.Pos()] + fix.Text + written[fix.Range.End():]
	}
	return written
}

// A comment the fix cannot move without changing what it sits beside is reported with no fix.
func TestConsistencyRequireSortedNamedImportsDeclinesTheFix(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{
			// beta's comment trails it, and beta's new place has alpha's neighbour zeta after it on the same line,
			// so the comment would swallow zeta.
			name: "a trailing comment would land with another specifier after it on its line",
			source: sortedNamedImportsSource(
				"import {",
				"    beta, // why beta",
				"    alpha, zeta,",
				"} from 'm';",
			),
		},
		{
			// beta's comment sits on its own line, and beta's new place is after alpha on alpha's line, where the
			// comment would read as alpha's.
			name: "a comment on its own line would land on a line that holds code",
			source: sortedNamedImportsSource(
				"import {",
				"    zeta, alpha,",
				"    // about beta",
				"    beta,",
				"} from 'm';",
			),
		},
		{
			name:   "a comma on the line after its specifier",
			source: "import {\n    beta\n    , alpha } from 'm';\n",
		},
		{
			name:   "a comment after the last comma of a one-line list",
			source: "import { beta, alpha, /* end */ } from 'm';\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				consistencyRequireSortedNamedImportsFile, testCase.source)
			rule_testing.ExpectFindings(test, result, "namesNotSorted")
			if fixes := result.Diagnostics[0].Fixes; len(fixes) != 0 {
				test.Fatalf("want the finding with no fix, got %q", fixes[0].Text)
			}
		})
	}
}

func TestConsistencyRequireSortedNamedImportsStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name   string
		source string
	}{
		{"a sorted list", "import { arrayCompact, arrayFromLength, swapArrayElements } from 'm';\n"},
		{"a sorted mixed-case list", "import { Array, assert, Test } from 'm';\n"},
		{"a sorted list with a type-only member", "import { alpha, type Beta, gamma } from 'm';\n"},
		{"a local export list keeps its author's grouping", "const a = 1;\nconst b = 2;\nexport { b, a };\n"},
		{"a local export type list", "type A = 1;\ntype B = 2;\nexport type { B, A };\n"},
		{"one specifier", "import { zeta } from 'm';\n"},
		{"a namespace import", "import * as Thing from 'm';\n"},
		{"a namespace re-export", "export * as Thing from 'm';\n"},
		{"a default import", "import Thing from 'm';\n"},
		{"a side-effect import", "import 'm';\n"},
		{"empty braces", "import {} from 'm';\n"},
		// Sorted by the local names this would read `{ Alpha, cat }`, and the rule sorts by the exported names.
		{"an alias in order by its exported name", "import { cat, default as Alpha } from 'm';\n"},
		{"a sorted multi-line list with comments", sortedNamedImportsSource(
			"import {",
			"    alpha, // why alpha",
			"    // about beta",
			"    beta,",
			"} from 'm';",
		)},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyRequireSortedNamedImports,
				consistencyRequireSortedNamedImportsFile, testCase.source)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// The message names the first specifier written after one it sorts before.
func TestConsistencyRequireSortedNamedImportsMessage(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, ConsistencyRequireSortedNamedImports, consistencyRequireSortedNamedImportsFile,
		"import { alpha, zeta, type Beta, gamma } from 'm';\n")
	rule_testing.ExpectFindings(test, result, "namesNotSorted")
	want := "`type Beta` sorts before `zeta`. The names in an import or re-export list run in alphabetical order, " +
		"ignoring case and `type`, and an alias sorts by the name the module exports, so a reader finds a name where " +
		"they expect it and every file lists one module's names in the same order."
	if got := result.Diagnostics[0].Message.Description; got != want {
		test.Fatalf("message:\n  %q\nwant:\n  %q", got, want)
	}
}

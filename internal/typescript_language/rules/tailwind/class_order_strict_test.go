package tailwind

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/testing/recorded"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestStrictVariantsMatchUpstream holds the variants strict order groups each class by against
// upstream's own reading of them: eslint-plugin-better-tailwindcss 4.7.0's getDissectedClasses run on
// the real Tailwind, followed by the rule's colon fallback, which comes down to this:
//
//	const [parsed] = designSystem.parseCandidate(className);
//	const variants = parsed?.variants?.map((variant) => designSystem.printVariant(variant)).reverse()
//	    ?? className.match(/^(.*):/)?.[1]?.split(':') ?? [];
//
// tools/generate_strict_variants runs it on the planted theme into testdata/strict_variants/, plain parts
// under 50 KB read through recorded.Join (#7nf1r8v), over 63 edge cases no tree writes (arbitrary
// selectors, `&:is(…)`, named groups, container queries, the `(--x)` shorthand, each rewrite of the
// arbitrary-value printer, and strings that do not parse) and the classes of the two generated trees,
// collapse/testdata/public_repository and collapse/testdata/planted_repository, whose variants are not
// what the colon fallback alone answers (#1mcvp3r). The other 6,061 tree classes were dropped: a reading
// that never parsed them gives the same golden, and of 22 mutants planted in strictVariantsOf and
// PrintVariant, the edge cases kill every one the whole tree half killed, on both themes. The reading
// first reproduced all 559 goldens of a capture on a consumer's theme, on both themes here.
//
// The goldens are asked of both systems, since the reading is `parseCandidate` and `printVariant`,
// which neither theme changes for a class both read alike. The generator checks each class on the
// public theme and leaves out the 20 tree classes that parse on one theme and reach the fallback on
// the other with a different split, so every golden binds both systems.
func TestStrictVariantsMatchUpstream(test *testing.T) {
	test.Parallel()
	forEachThemeSystem(test, func(test *testing.T, designSystem DesignSystemResult) {
		expectStrictVariantsMatchUpstream(test, designSystem)
	})
}

// expectStrictVariantsMatchUpstream compares strict order's variants with upstream's goldens on one system.
func expectStrictVariantsMatchUpstream(test *testing.T, designSystem DesignSystemResult) {
	test.Helper()

	data, joinError := recorded.Join(filepath.Join("testdata", "strict_variants"))
	if joinError != nil {
		test.Fatal(joinError)
	}
	var file struct {
		Classes []struct {
			ClassName string   `json:"className"`
			Variants  []string `json:"variants"`
		} `json:"classes"`
	}
	if decodeError := json.Unmarshal(data, &file); decodeError != nil {
		test.Fatal(decodeError)
	}
	// 145 goldens, 63 edge cases and 82 tree classes, so a file that lost either half falls below.
	if len(file.Classes) < 130 {
		test.Fatalf("only %d classes in the goldens, too few to speak for the printer", len(file.Classes))
	}

	for _, golden := range file.Classes {
		got := strictVariantsOf(golden.ClassName, designSystem.System)
		if len(got) == 0 && len(golden.Variants) == 0 {
			continue
		}
		if !slices.Equal(got, golden.Variants) {
			test.Errorf("%s: variants %q, upstream %q", golden.ClassName, got, golden.Variants)
		}
	}
}

// TestStrictOrderMatchesUpstream is upstream's own four cases for `order: "strict"`
// (enforce-consistent-class-order.test.ts at 4.7.0), written and wanted exactly as their jsx case is.
func TestStrictOrderMatchesUpstream(test *testing.T) {
	test.Parallel()
	testCases := []struct {
		name, source, want string
	}{
		{
			name:   "variants grouped together",
			source: "hover:text-black text-black hover:dark:text-black",
			want:   "text-black hover:text-black hover:dark:text-black",
		},
		{
			name:   "arbitrary variants grouped together",
			source: "data-[attr=a]:*:text-black text-black data-[attr=a]:text-black",
			want:   "text-black data-[attr=a]:text-black data-[attr=a]:*:text-black",
		},
		{
			name:   "arbitrary variants last",
			source: "data-[attr=a]:*:text-black data-[attr=a]:text-black text-black md:dark:text-black md:text-black",
			want:   "text-black md:text-black md:dark:text-black data-[attr=a]:text-black data-[attr=a]:*:text-black",
		},
		{
			name:   "the official order within a group",
			source: "data-[attr=a]:*:text-black text-white px-4 block mix-blend-difference py-2 data-[attr=a]:text-black",
			want:   "block px-4 py-2 text-white mix-blend-difference data-[attr=a]:text-black data-[attr=a]:*:text-black",
		},
	}
	for _, testCase := range testCases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runClassOrderFixtureWithOptions(test,
				`export const element = <img className="`+testCase.source+`" />;`,
				EnforceConsistentClassOrderOptions{Order: "strict"})
			rule_testing.ExpectFixedSource(
				test,
				result,
				`export const element = <img className="`+testCase.want+`" />;`+"\n",
			)
		})
	}
}

// TestStrictOrderKeysClassesByName pins what upstream's strict order does with a repeated class: it
// builds its groups as an object keyed by class name, so a repeat collapses into one. Asked of the
// plugin itself (4.7.0, sandboxed): `a b a` under strict becomes `a b ` (its fixer leaves the freed
// slot as a trailing space), and `flex block flex` becomes `block flex `, while official keeps both.
// This rule never reaches it in practice, since a literal holding a repeat waits for
// no-duplicate-classes before it is ordered; both paths end at `a b`.
func TestStrictOrderKeysClassesByName(test *testing.T) {
	test.Parallel()
	if got := strictClassOrder([]string{"a", "b", "a"}, nil); !slices.Equal(got, []string{"a", "b"}) {
		test.Errorf("strict order of a b a: %q, want upstream's [a b]", got)
	}
	rule_testing.ExpectClean(test, runClassOrderFixtureWithOptions(test,
		`export const element = <img className="flex block flex" />;`,
		EnforceConsistentClassOrderOptions{Order: "strict"}))
}

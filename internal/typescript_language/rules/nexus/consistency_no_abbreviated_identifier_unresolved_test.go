package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A literal handed to a value the checker couldn't resolve, a package the tree doesn't hold, has keys that missing
// declaration chose: nested under an unresolved contract it gets no contextual type, and as an argument of an
// unresolved call or `new` only any, and neither says the key is ours (abbreviatedUnderUnresolvedContract, #986p9jm,
// the loom census J-xzwftvx). A literal handed to our own parameter typed any, nested or not, is still ours.
func TestConsistencyNoAbbreviatedIdentifierLeavesKeysAnUnresolvedValueTakes(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         int
	}{
		{
			name:   "a literal nested under an unresolved contract, and an array element",
			source: "const page = { timing: { durationMs: 500 }, steps: [{ durationMs: 1 }] } satisfies PageProps;",
		},
		{name: "an argument of an unresolved constructor", source: "const page = new Page({ durationMs: 500 });"},
		{name: "an argument of an unresolved call", source: "renderPage('/', { durationMs: 500 });"},
		{
			name: "an argument our own any parameter takes, and a literal nested in it",
			source: "function renderPage(options: any): void { void options; }\n" +
				"renderPage({ durationMs: 500, inner: { durationMs: 1 } });",
			want: 2,
		},
	}
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				map[string]string{"subject.ts": row.source},
				"subject.ts",
			)
			if row.want == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			wantIds := make([]string, row.want)
			for index := range wantIds {
				wantIds[index] = "millisecondSuffix"
			}
			rule_testing.ExpectFindings(test, result, wantIds...)
		})
	}
}

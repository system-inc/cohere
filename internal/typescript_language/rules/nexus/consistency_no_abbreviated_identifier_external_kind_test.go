package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// An External kind, a const named `...ExternalKind`, holds another system's spellings, so its keys are that system's
// as an External schema's are, through the parentheses, `satisfies` and `as const` a kind is written with. An
// assertion to a type ends the walk, and a kind of the project's and `ExternalKind` alone are judged.
func TestConsistencyNoAbbreviatedIdentifierLeavesExternalKindKeysAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
	}{
		{"control, a kind of the project's own", `const ItemKind = { itemMs: 'itemMs' } as const;`, []string{"itemMs"}},
		{"an External kind's keys", `const ItemExternalKind = { itemMs: 'itemMs' } as const;`, nil},
		{
			"an External kind in parentheses that satisfies a type",
			`const ItemExternalKind = ({ itemMs: 'itemMs' } as const) satisfies Record<string, string>;`,
			nil,
		},
		{
			"an External kind asserted to a type",
			`const ItemExternalKind = { itemMs: 'itemMs' } as Record<string, string>;`,
			[]string{"itemMs"},
		},
		{"ExternalKind alone", `const ExternalKind = { itemMs: 'itemMs' } as const;`, []string{"itemMs"}},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedExternalContractFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}

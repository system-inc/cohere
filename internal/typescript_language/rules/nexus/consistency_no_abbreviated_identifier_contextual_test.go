package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A literal's key is read against what its contextual type stands for (type_checking.ContextualAlternatives):
// Assert.has types its shape `NoInfer<Value | Matcher | ...>`, so a key the asserted value's type declares, an
// External interface's member or an External Record's entry, is that contract's, and one asserted of an unknown value
// is ours. Where a union's members that declare a key disagree about whose it is, an External interface's and ours,
// the key fails closed and is ours (#wh61c47). Each row names the text every finding covers, in order.
func TestConsistencyNoAbbreviatedIdentifierReadsWhatAContextualTypeStandsFor(test *testing.T) {
	test.Parallel()
	assertion := `interface MatcherInterface { matcher: string } ` +
		`declare function has<Value>(actual: Value, shape: NoInfer<Value | MatcherInterface>): void; `
	cases := []struct {
		name, source string
		want         []string
	}{
		{
			"a key of an asserted shape an External interface declares",
			assertion + `interface SearchExternalInterface { maxResults: number } ` +
				`declare const search: SearchExternalInterface; has(search, { maxResults: 5 });`,
			nil,
		},
		{
			"a key of an asserted shape an External Record gives",
			assertion + `type ConfigTableExternalType = Record<string, number>; ` +
				`declare const table: ConfigTableExternalType; has(table, { cfg: 1 });`,
			nil,
		},
		{
			"control, the same shape asserted of an unknown value",
			assertion + `declare const body: unknown; has(body, { maxResults: 5 });`,
			[]string{"maxResults"},
		},
		{
			"a key an External interface and the project's own both declare is the literal's",
			`interface SearchExternalInterface { maxResults: number } interface SearchShape { maxResults: number } ` +
				`declare function save(value: SearchExternalInterface | SearchShape): void; save({ maxResults: 5 });`,
			[]string{"maxResults", "maxResults"},
		},
	}
	for _, row := range cases {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedExternalContractFiles(row.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if strings.Join(covered, ",") != strings.Join(row.want, ",") {
				test.Fatalf("expected findings at %v, got %v", row.want, covered)
			}
		})
	}
}

package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A key an index signature gives is the project's to name unless an External type says otherwise (#8q4bfg9): a literal
// typed by an External alias of a Record holds the contract's keys, as a lookup table of locale codes or HTML entity
// names does, and so does one whose index signature an External interface declares. The same Record unaliased, an
// alias of a name of the project's own, and a look-alike name are judged as before. Each row names the text every
// finding covers, in order.
func TestConsistencyNoAbbreviatedIdentifierLeavesAnExternalRecordsKeysAlone(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
	}{
		{
			"an External alias of a Record",
			"type EntityTableExternalType = Record<string, string>;\n" +
				"export const entities: EntityTableExternalType = { cfg: 'c', 'msg': 'm' };\n",
			nil,
		},
		{
			"an External alias of a Record, beside undefined",
			"type EntityTableExternalType = Record<string, string>;\n" +
				"export const entities: EntityTableExternalType | undefined = { cfg: 'c' };\n",
			nil,
		},
		{
			"control, the same Record unaliased",
			"export const entities: Record<string, string> = { cfg: 'c', 'msg': 'm' };\n",
			[]string{"cfg", "'msg'"},
		},
		{
			"control, an alias of the project's own name",
			"type EntityTable = Record<string, string>;\nexport const entities: EntityTable = { cfg: 'c' };\n",
			[]string{"cfg"},
		},
		{
			"control, a look-alike alias ending in External",
			"type EntityTableExternal = Record<string, string>;\n" +
				"export const entities: EntityTableExternal = { cfg: 'c' };\n",
			[]string{"cfg"},
		},
		{
			"an index signature an External interface declares",
			"interface EntityTableExternalInterface { [name: string]: string }\n" +
				"export const entities: EntityTableExternalInterface = { cfg: 'c' };\n",
			nil,
		},
		{
			"control, an index signature of the project's own interface",
			"interface EntityTable { [name: string]: string }\nexport const entities: EntityTable = { cfg: 'c' };\n",
			[]string{"cfg"},
		},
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

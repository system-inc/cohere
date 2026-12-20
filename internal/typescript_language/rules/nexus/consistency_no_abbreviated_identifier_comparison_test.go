package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// drizzleStandIn stands in for drizzle-orm's declarations, a package the project does not own, which exports its
// comparisons as `gt`, `gte` and `lt`.
const drizzleStandIn = "export declare function gt(left: unknown, right: unknown): boolean;\n" +
	"export declare function gte(left: unknown, right: unknown): boolean;\n" +
	"export declare function lt(left: unknown, right: unknown): boolean;\n"

// `gt`, `gte` and `lt` are judged in every form, each with its one spelling, `greaterThan`, `greaterThanOrEqual` and
// `lessThan` (#szg7j0g). A query builder's `gt`, `gte` and `lt` imported and called are the dependency's spellings,
// kept through the allowances every word has: an import specifier names the dependency's export, and a call declares
// nothing. A function of the project's own named `gt` is judged at its declaration. Each row names the text every
// finding covers, in order, and the message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierJudgesTheComparisonWordsInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{
			"a local function gt",
			"export function gt(left: number, right: number) { return left > right; }\n",
			[]string{"gt"},
			`Use "greaterThan"`,
		},
		{"gte as the whole name", "export const gte = 1;\n", []string{"gte"}, `Use "greaterThanOrEqual"`},
		{"lt as a prefix", "export const ltValue = 1;\n", []string{"ltValue"}, `Use "lessThanValue".`},
		{"Gte as a suffix", "export const isGte = true;\n", []string{"isGte"}, `Use "isGreaterThanOrEqual".`},
		{
			"Gt as a segment",
			"export class GtCondition {}\n",
			[]string{"GtCondition"},
			`Use "GreaterThanCondition".`,
		},
		{
			"Lt between two words",
			"export const whereLtValue = 1;\n",
			[]string{"whereLtValue"},
			`Use "whereLessThanValue".`,
		},
		// Each form needs a word boundary after the word, and a segment no capital before it, so the full words, the
		// words that only hold the letters, and `lte`, which is no entry, read clean.
		{
			"words that hold the comparison words' letters",
			"export const greaterThan = 1;\nexport const isGreaterThanOrEqual = true;\nexport const lessThan = 2;\n" +
				"export const alternate = 3;\nexport const lightFilter = 4;\nexport const productGtin = 5;\n" +
				"export const ltrDirection = 6;\nexport const lte = 7;\nexport const isLte = false;\n",
			nil,
			"",
		},
		// The dependency's exports imported and called keep its spelling.
		{
			"a dependency's gt imported",
			"import { gt } from 'drizzle-orm';\nexport const comparison = gt;\n",
			nil,
			"",
		},
		{
			"a dependency's gt, gte and lt called",
			"import { gt, gte, lt } from 'drizzle-orm';\ndeclare const column: number;\n" +
				"export const recent = gt(column, 1);\nexport const atLeast = gte(column, 1);\n" +
				"export const below = lt(column, 9);\n",
			nil,
			"",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			files := abbreviatedExternalContractFiles(testCase.source)
			files["node_modules/drizzle-orm/index.d.ts"] = drizzleStandIn
			result := rule_testing.RunTypedFiles(test, ConsistencyNoAbbreviatedIdentifier, files, "subject.ts")
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				covered = append(covered, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
			if testCase.message == "" {
				return
			}
			description := result.Diagnostics[0].Message.Description
			if !strings.Contains(description, testCase.message) {
				test.Errorf("expected the message to contain %q, got %q", testCase.message, description)
			}
		})
	}
}

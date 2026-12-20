package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// `info` is judged in every form, with its one spelling, `information`, as nexus's `Log.information` spells it
// (#p8vappq). A call of `console.info` and a key an External type declares are spellings someone outside the project
// chose, and keep them through the allowances every word has. Each row names the text every finding covers, in order,
// and the message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierJudgesInformationInEveryForm(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{
			"Info as a suffix",
			"export function getPeriodInfo() { return 1; }\n",
			[]string{"getPeriodInfo"},
			`Use "getPeriodInformation".`,
		},
		{"info as the whole name", "export const info = 1;\n", []string{"info"}, `Use "information"`},
		{"a call of console.info", "console.info('ready');\n", nil, ""},
		{
			"an External interface's info key",
			"interface ProbeExternalInterface { info: string } " +
				"export const probe: ProbeExternalInterface = { info: 'ready' };\n",
			nil,
			"",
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

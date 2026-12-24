package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const stutterFile = "/repository/source/Thing.ts"

func TestConsistencyNoStutteringNameFires(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		sourceText string
	}{
		{"result", "export const a = result.result;\n"},
		{"outcome", "export const a = outcome.outcome;\n"},
		{"data", "export const a = data.data;\n"},
		{"value", "export const a = value.value;\n"},
		{"response", "export const a = response.response;\n"},
		// Optional chaining is the same stutter written a different way.
		{"optional chain", "export const a = outcome?.outcome;\n"},
		// Nested in a larger expression, which is where these actually appear.
		{"inside a comparison", "export const a = outcome.outcome === 'Unreadable';\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoStutteringName, stutterFile, testCase.sourceText)
			rule_testing.ExpectFindings(test, result, "stutteringName")
		})
	}
}

func TestConsistencyNoStutteringNameStaysSilent(test *testing.T) {
	test.Parallel()

	// The whole design of this rule is that it stays silent on generic names that are doing their
	// job. The declaration-site version of this idea measured over a thousand hits on a large
	// project and about one in thirty was real, so these cases are the rule's reason for existing
	// rather than incidental coverage.
	cases := []struct {
		name       string
		sourceText string
	}{
		{"generic name with a real field", "export const a = response.json();\n"},
		{"generic name read plainly", "export const a = result.length;\n"},
		{"a real name that repeats", "export const a = user.user;\n"},
		{"different generic names", "export const a = result.value;\n"},
		{"a stutter on a non-generic word", "export const a = session.session;\n"},
		// A computed key is usually a variable, so only the written-out form is provably a stutter.
		{"computed access", "export const a = result['result'];\n"},
		{"deep access that does not stutter", "export const a = outcome.status.code;\n"},
		{"no member access at all", "export const a = 1;\n"},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.Run(test, ConsistencyNoStutteringName, stutterFile, testCase.sourceText)
			rule_testing.ExpectClean(test, result)
		})
	}
}

func TestConsistencyNoStutteringNameRespectsTheGenericNamesOption(test *testing.T) {
	test.Parallel()

	// The option replaces the default set rather than adding to it, so a name on the default list
	// stops being checked once a caller names its own vocabulary.
	options := ConsistencyNoStutteringNameOptions{GenericNames: []string{"payload"}}

	custom := rule_testing.RunWithOptions(test, ConsistencyNoStutteringName, stutterFile,
		"export const a = payload.payload;\n", options)
	rule_testing.ExpectFindings(test, custom, "stutteringName")

	replaced := rule_testing.RunWithOptions(test, ConsistencyNoStutteringName, stutterFile,
		"export const a = result.result;\n", options)
	rule_testing.ExpectClean(test, replaced)
}

func TestConsistencyNoStutteringNameNamesTheWord(test *testing.T) {
	test.Parallel()

	result := rule_testing.Run(test, ConsistencyNoStutteringName, stutterFile, "export const a = outcome.outcome;\n")
	rule_testing.ExpectFindings(test, result, "stutteringName")

	description := result.Diagnostics[0].Message.Description
	if !strings.Contains(description, `"outcome.outcome"`) {
		test.Fatalf("expected the message to name the stutter, got: %s", description)
	}
}

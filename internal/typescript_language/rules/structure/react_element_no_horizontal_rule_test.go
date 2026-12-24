package structure

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

const horizontalRuleImplementationFile = "source/components/layout/HorizontalRule.tsx"

func TestReactNoHorizontalRuleElementFires(test *testing.T) {
	test.Parallel()

	// hr is written self-closing essentially always, so this is the shape that matters most and it
	// is the one a JsxOpeningElement-only listener misses entirely.
	rule_testing.ExpectFindings(test, runWithStructure(test, ReactElementNoHorizontalRule, anchorFile,
		"export function Page() {\n    return <div><hr /></div>;\n}\n"), "noHrElement")

	rule_testing.ExpectFindings(test, runWithStructure(test, ReactElementNoHorizontalRule, anchorFile,
		"export function Page() {\n    return <div><hr /><hr /></div>;\n}\n"), "noHrElement", "noHrElement")
}

func TestReactNoHorizontalRuleElementStaysSilent(test *testing.T) {
	test.Parallel()

	cases := []struct {
		name       string
		fileName   string
		sourceText string
	}{
		{
			"the HorizontalRule component",
			anchorFile,
			"declare function HorizontalRule(): unknown;\n" +
				"export function Page() {\n    return <HorizontalRule />;\n}\n",
		},
		{
			"an hr inside the HorizontalRule implementation",
			horizontalRuleImplementationFile,
			"export function HorizontalRule() {\n    return <hr />;\n}\n",
		},
		// The two rules must not answer for each other. An anchor is not this rule's business, and
		// this fails if the shared helper is handed the wrong tag name.
		{
			"an anchor is not this rule's business",
			anchorFile,
			"export function Page() {\n    return <a href=\"/a\">A</a>;\n}\n",
		},
		{
			"an hr inside the Link implementation is still reported by the other rule only",
			linkImplementationFile,
			"export function Link() {\n    return <a href=\"/a\">A</a>;\n}\n",
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(
				test,
				runWithStructure(test, ReactElementNoHorizontalRule, testCase.fileName, testCase.sourceText),
			)
		})
	}
}

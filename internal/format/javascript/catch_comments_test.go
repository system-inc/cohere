package javascript

import (
	"testing"

	"github.com/system-inc/cohere/internal/testing/format_testing"
)

// A comment between a block's `}` and the `catch` or `finally` after it, or ending the `catch (error) {` line,
// stays where it was written (#nfrvjes). The fork moves it into the next block's first line, where a
// `cohere-disable-next-line` meant for the catch line covers the block's first statement instead. Each fixture
// is written in the standard format, so it formats to itself, and formatting that again changes nothing.
var catchCommentFixtures = []struct {
	name   string
	source string
}{
	{
		name:   "a line comment on its own line before catch",
		source: "try {\n    a();\n}\n// Before catch.\ncatch(error) {\n    b(error);\n}\n",
	},
	{
		name:   "a block comment on its own line before catch",
		source: "try {\n    a();\n}\n/* Before catch. */\ncatch(error) {\n    b(error);\n}\n",
	},
	{
		name:   "a line comment on its own line before finally",
		source: "try {\n    a();\n}\n// Before finally.\nfinally {\n    b();\n}\n",
	},
	{
		name: "a block comment on its own line before finally, after catch",
		source: "try {\n    a();\n}\ncatch(error) {\n    b(error);\n}\n/* Before finally. */\nfinally {\n" +
			"    c();\n}\n",
	},
	{
		name:   "comments before both catch and finally",
		source: "try {\n    a();\n}\n// One.\n// Two.\ncatch {\n    b();\n}\n// Three.\nfinally {\n    c();\n}\n",
	},
	{
		name: "a disable-next-line directive with a reason before catch",
		source: "try {\n    a();\n}\n" +
			"// cohere-disable-next-line typescript/no-unused-vars -- The error is expected and dropped.\n" +
			"catch(error) {\n    b();\n}\n",
	},
	{
		name: "a disable-line directive ending the catch line",
		source: "try {\n    a();\n}\n" +
			"catch(error) { // cohere-disable-line typescript/no-unused-vars -- The error is dropped.\n    b();\n}\n",
	},
	{
		name:   "a comment ending the catch line with no binding",
		source: "try {\n    a();\n}\ncatch { // Nothing to do.\n    b();\n}\n",
	},
	{
		name:   "a comment ending the catch line of an empty catch",
		source: "try {\n    a();\n}\ncatch(error) { // Nothing to do.\n}\n",
	},
	{
		name:   "a comment ending the catch line of an empty catch before finally",
		source: "try {\n    a();\n}\ncatch(error) { // Nothing to do.\n}\nfinally {\n    b();\n}\n",
	},
	{
		name:   "a comment ending the try block's line before catch",
		source: "try {\n    a();\n} // After try.\ncatch(error) {\n    b(error);\n}\n",
	},
	{
		name: "a try nested in a try, each with a comment before catch",
		source: "try {\n    try {\n        a();\n    }\n    // Inner.\n    catch(error) { // Inner line.\n" +
			"        b(error);\n    }\n}\n// Outer.\ncatch(error) {\n    c(error);\n}\n",
	},
	{
		name:   "a comment already inside the catch block",
		source: "try {\n    a();\n}\ncatch(error) {\n    // Inside.\n    b(error);\n}\n",
	},
	{
		name:   "a comment alone inside an empty catch block",
		source: "try {\n    a();\n}\ncatch(error) {\n    // Inside.\n}\n",
	},
}

func TestCatchCommentsStayWhereTheyWereWritten(test *testing.T) {
	test.Parallel()
	for _, fixture := range catchCommentFixtures {
		formatted, formatError := Format("Probe.ts", fixture.source, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil {
			test.Errorf("%s: %v", fixture.name, formatError)
			continue
		}
		if formatted != fixture.source {
			test.Errorf("%s: formatted\n%s\nwant it as written\n%s", fixture.name, formatted, fixture.source)
			continue
		}
		again, formatError := Format("Probe.ts", formatted, format_testing.StandardForPrinterTests(), nil)
		if formatError != nil || again != formatted {
			test.Errorf("%s: a second pass gave %q, %v", fixture.name, again, formatError)
		}
	}
}

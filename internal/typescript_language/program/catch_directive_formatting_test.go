package program_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/format/javascript"
	"github.com/system-inc/cohere/internal/testing/format_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// A directive written for the catch line still covers it once the file is formatted (#nfrvjes): the formatter
// keeps a comment before `catch`, or ending the `catch (error) {` line, where it was written, so the finding a
// rule reports on the catch clause stays suppressed and the directive is not reported unused. Moved into the
// block's first line, the directive would cover the statement there instead, and both would be reported.
func TestCatchDirectiveSuppressesItsFindingAfterFormatting(test *testing.T) {
	test.Parallel()
	catchRule := rule.Rule[rule.NoOptions]{
		Name: "test-catch",
		Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			return rule.Listeners{ast.KindCatchClause: func(node *ast.Node) {
				ruleContext.ReportNode(node, rule.Message{Id: "catch", Description: "catch"})
			}}
		},
	}
	for _, fixture := range []struct{ name, source string }{
		{
			"a disable-next-line directive on its own line before catch",
			"try {\n    a();\n}\n// cohere-disable-next-line test-catch -- The catch is expected.\n" +
				"catch(error) {\n    b(error);\n}\n",
		},
		{
			"a disable-line directive ending the catch line",
			"try {\n    a();\n}\ncatch(error) { // cohere-disable-line test-catch -- The catch is expected.\n" +
				"    b(error);\n}\n",
		},
	} {
		test.Run(fixture.name, func(test *testing.T) {
			test.Parallel()
			formatted, formatError := javascript.Format("main.ts", fixture.source,
				format_testing.StandardForPrinterTests(), nil)
			if formatError != nil {
				test.Fatal(formatError)
			}
			if formatted != fixture.source {
				test.Errorf("formatting moved the directive:\n%s", formatted)
			}
			root := test.TempDir()
			rules := rule_testing.EntriesOf(test, catchRule)
			findings := walkDeadDirectiveFixture(test, deadDirectiveGraph(test, root, formatted), rules).Diagnostics
			if len(findings) != 0 {
				test.Fatalf("want no findings after formatting, got %v", diagnosticKeys(findings))
			}
		})
	}
}

package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The four rules sharing `type_checking.IsUnsafeAssignment` read its empty `new Map()` exemption through
// parentheses, as upstream does on ESTree, which has no parenthesis node (#w5dgeae).
//
// `new Map()` is typed `Map<any, any>`, and the shared predicate excuses it by shape. Before the skip,
// `(new Map())` and `new (Map)()` fell past that shape and reported where the bare form was clean. Each
// rule gets its bare row beside the wrapped ones, and a `new Map<any, any>()` control, bare and
// wrapped, which still reports, so the skip is shown to excuse the empty constructor and nothing else.

// emptyMapSpellings are the spellings of one empty construction, bare first.
var emptyMapSpellings = []string{"new Map()", "(new Map())", "((new Map()))", "new (Map)()", "(new ((Map))())"}

// anyMapSpellings are the control, a construction whose `any` is written down, bare first.
var anyMapSpellings = []string{"new Map<any, any>()", "(new Map<any, any>())", "((new Map<any, any>()))"}

func TestNoUnsafeArgumentLooksThroughParenthesesAroundAnEmptyMap(test *testing.T) {
	test.Parallel()

	const declaration = "declare function acceptsMap(arg: Map<string, string>): void;\n"
	for _, spelling := range emptyMapSpellings {
		test.Run(spelling, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoUnsafeArgument, noUnsafeArgumentFile,
				declaration+"acceptsMap("+spelling+");\n"))
		})
	}
	for _, spelling := range anyMapSpellings {
		test.Run(spelling, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoUnsafeArgument, noUnsafeArgumentFile,
				declaration+"acceptsMap("+spelling+");\n"), "unsafeArgument")
		})
	}
}

func TestNoUnsafeAssignmentLooksThroughParenthesesAroundAnEmptyMap(test *testing.T) {
	test.Parallel()

	for _, spelling := range emptyMapSpellings {
		for _, sourceText := range []string{
			"const x: Map<string, string> = " + spelling + ";\n",
			"let y: Map<string, string>;\ny = " + spelling + ";\n",
		} {
			test.Run(sourceText, func(test *testing.T) {
				test.Parallel()
				rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoUnsafeAssignment,
					noUnsafeAssignmentFileFor(false), sourceText))
			})
		}
	}
	for _, spelling := range anyMapSpellings {
		sourceText := "const x: Map<string, string> = " + spelling + ";\n"
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoUnsafeAssignment,
				noUnsafeAssignmentFileFor(false), sourceText), "unsafeAssignment")
		})
	}
}

// The return statement is the statement position the formatter wraps once a value passes its width.
func TestNoUnsafeReturnLooksThroughParenthesesAroundAnEmptyMap(test *testing.T) {
	test.Parallel()

	for _, spelling := range emptyMapSpellings {
		for _, sourceText := range []string{
			"function test(): Map<string, string> {\n  return " + spelling + ";\n}\n",
			"const test = (): Map<string, string> => " + spelling + ";\n",
		} {
			test.Run(sourceText, func(test *testing.T) {
				test.Parallel()
				rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoUnsafeReturn, noUnsafeReturnFile,
					sourceText))
			})
		}
	}
	for _, spelling := range anyMapSpellings {
		sourceText := "function test(): Map<string, string> {\n  return " + spelling + ";\n}\n"
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoUnsafeReturn, noUnsafeReturnFile,
				sourceText), "unsafeReturnAssignment")
		})
	}
}

func TestNoUnsafeTypeAssertionLooksThroughParenthesesAroundAnEmptyMap(test *testing.T) {
	test.Parallel()

	for _, spelling := range emptyMapSpellings {
		sourceText := "const m = " + spelling + " as Map<string, string>;\n"
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, rule_testing.RunTyped(test, NoUnsafeTypeAssertion,
				noUnsafeTypeAssertionFile, sourceText))
		})
	}
	for _, spelling := range anyMapSpellings {
		sourceText := "const m = " + spelling + " as Map<string, string>;\n"
		test.Run(sourceText, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectFindings(test, rule_testing.RunTyped(test, NoUnsafeTypeAssertion,
				noUnsafeTypeAssertionFile, sourceText), "unsafeOfAnyTypeAssertion")
		})
	}
}

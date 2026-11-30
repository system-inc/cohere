package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestArrayTypeWrapsABareReadonlyArrayArgument pins `typeNeedsParentheses`' one arm that reads a name.
//
// A reference to `ReadonlyArray` as the argument is wrapped by the repair, `(ReadonlyArray)[]`, while
// any other bare name is not. The imported corpus never writes `ReadonlyArray` as an argument, so a
// mutant answering false for the name survived every row and wrote `ReadonlyArray[]`. The last row is
// the control that separates "wrapped this name" from "wrapped every reference".
//
// Every output is what the installed 8.73.0 build's fix wrote for that exact input.
func TestArrayTypeWrapsABareReadonlyArrayArgument(test *testing.T) {
	test.Parallel()

	cases := []struct {
		configuration string
		sourceText    string
		wantId        string
		wantFixed     string
		reason        string
	}{
		{
			configuration: "{\"default\": \"array\"}",
			sourceText:    "let x: Array<ReadonlyArray>;",
			wantId:        "errorStringArray",
			wantFixed:     "let x: (ReadonlyArray)[];",
			reason:        "the name ReadonlyArray as the argument is wrapped",
		},
		{
			configuration: "{\"default\": \"array\"}",
			sourceText:    "let x: ReadonlyArray<ReadonlyArray>;",
			wantId:        "errorStringArray",
			wantFixed:     "let x: readonly (ReadonlyArray)[];",
			reason:        "and inside a readonly rewrite too",
		},
		{
			configuration: "{\"default\": \"array-simple\"}",
			sourceText:    "let x: Array<ReadonlyArray>;",
			wantId:        "errorStringArraySimple",
			wantFixed:     "let x: (ReadonlyArray)[];",
			reason:        "and under array-simple, where the bare name counts as simple",
		},
		{
			configuration: "{\"default\": \"array\"}",
			sourceText:    "let x: Array<Foo>;",
			wantId:        "errorStringArray",
			wantFixed:     "let x: Foo[];",
			reason:        "the control: any other bare name is not wrapped",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, testCase.configuration))
			rule_testing.ExpectFindings(test, result, testCase.wantId)
			rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
		})
	}
}

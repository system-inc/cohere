package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestArrayTypeCountsOnlyTheNullLiteralAsSimple pins both sides of `isSimpleType`'s literal arm.
//
// typescript-go wraps every type-position literal in a literal type, null included, so the one arm
// that sees them has to let null through and nothing else. Upstream lists `TSNullKeyword` and no
// `TSLiteralType`, so `null` is simple while `'a'` and `1` are not.
//
// The `null[]` row was a false positive before the arm existed: null read as not simple, so the
// suffix form reported under `array-simple` where upstream is clean. The string and number rows kill
// a mutant that counts every literal as simple, which no other row separates: each flips both the
// generic spelling, which would start reporting, and the suffix spelling, which would go silent.
//
// Every field is what the installed 8.73.0 build produced for that exact input.
func TestArrayTypeCountsOnlyTheNullLiteralAsSimple(test *testing.T) {
	test.Parallel()

	cases := []struct {
		sourceText string
		wantIds    []string
		wantFixed  string
		reason     string
	}{
		{
			sourceText: "let x: null[];",
			wantIds:    nil,
			wantFixed:  "",
			reason:     "null is simple, so its suffix spelling is clean",
		},
		{
			sourceText: "let x: Array<'a'>;",
			wantIds:    nil,
			wantFixed:  "",
			reason:     "a string literal is not simple, so its generic spelling is clean",
		},
		{
			sourceText: "let x: 'a'[];",
			wantIds:    []string{"errorStringGenericSimple"},
			wantFixed:  "let x: Array<'a'>;",
			reason:     "and its suffix spelling reports",
		},
		{
			sourceText: "let x: Array<1>;",
			wantIds:    nil,
			wantFixed:  "",
			reason:     "a number literal is not simple either, so its generic spelling is clean",
		},
		{
			sourceText: "let x: 1[];",
			wantIds:    []string{"errorStringGenericSimple"},
			wantFixed:  "let x: Array<1>;",
			reason:     "and its suffix spelling reports",
		},
	}
	for index, testCase := range cases {
		test.Run(arrayTypeCaseName(index), func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunGiven(test, ArrayType, arrayTypeFile,
				testCase.sourceText, decodeArrayTypeOptions(test, "{\"default\": \"array-simple\"}"))
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			if len(testCase.wantIds) > 0 {
				rule_testing.ExpectFixedSource(test, result, testCase.wantFixed)
			}
		})
	}
}

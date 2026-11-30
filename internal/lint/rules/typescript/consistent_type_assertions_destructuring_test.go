package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/lint/testing"
)

// TestConsistentTypeAssertionsAllowsADestructuringDefault pins upstream's AssignmentPattern outside a
// parameter list, under allow-as-parameter.
//
// TSESTree spells every default value in a pattern as an AssignmentPattern, and upstream's
// `isAsParameter` exempts that parent wherever it appears: in a parameter, in a declaration's
// destructuring, and in a destructuring assignment. Our tree spells the first two as a parameter or a
// binding element, but a default in an assignment target is an `=` binary expression inside the
// array or object literal, or a shorthand property's initializer, so the exemption has to recognize
// those too.
//
// The boundary rows keep reporting: a plain assignment, an `=` inside an array literal that is an
// argument rather than a target, and an assignment nested inside a default, whose assertion's parent
// is that inner assignment rather than the pattern. The shorthand outside a pattern is a type error,
// but it parses, and upstream is clean on it because TSESTree spells its initializer as an
// AssignmentPattern too.
//
// Every verdict and suggestion is what the installed 8.73.0 build produced for that exact source.
func TestConsistentTypeAssertionsAllowsADestructuringDefault(test *testing.T) {
	test.Parallel()

	const options = "{\"assertionStyle\": \"as\", \"objectLiteralTypeAssertions\": \"allow-as-parameter\"}"
	const prelude = "declare type Foo = {};\ndeclare let a: any;\n"

	cases := []struct {
		name            string
		sourceText      string
		wantIds         []string
		wantSuggestions []string
	}{
		{
			name:       "array-target-default",
			sourceText: prelude + "[a = {} as Foo] = [];\n",
		},
		{
			name:       "shorthand-target-default",
			sourceText: prelude + "({ a = {} as Foo } = {});\n",
		},
		{
			name:       "property-target-default",
			sourceText: prelude + "({ b: a = {} as Foo } = {});\n",
		},
		{
			name:       "nested-array-target-default",
			sourceText: prelude + "[[a = {} as Foo]] = [[]];\n",
		},
		{
			name:       "for-of-array-target-default",
			sourceText: prelude + "declare const xs: any[];\nfor ([a = {} as Foo] of xs) {}\n",
		},
		{
			name:       "for-of-object-target-default",
			sourceText: prelude + "declare const xs: any[];\nfor ({ a = {} as Foo } of xs) {}\n",
		},
		{
			name:       "shorthand-default-outside-a-pattern",
			sourceText: prelude + "declare function f(...values: any[]): void;\nf({ a = {} as Foo });\n",
		},
		{
			name:       "parameter-destructuring-default-control",
			sourceText: "declare type Foo = {};\nfunction g({ a = {} as Foo }: any) {}\n",
		},
		{
			name:            "plain-assignment",
			sourceText:      prelude + "a = {} as Foo;\n",
			wantIds:         []string{"unexpectedObjectTypeAssertion"},
			wantSuggestions: []string{"replaceObjectTypeAssertionWithSatisfies"},
		},
		{
			name:            "array-argument-not-a-target",
			sourceText:      prelude + "declare function f(...values: any[]): void;\nf([a = {} as Foo]);\n",
			wantIds:         []string{"unexpectedObjectTypeAssertion"},
			wantSuggestions: []string{"replaceObjectTypeAssertionWithSatisfies"},
		},
		{
			name:            "assignment-nested-in-a-default",
			sourceText:      prelude + "declare let b: any;\n[a = b = {} as Foo] = [];\n",
			wantIds:         []string{"unexpectedObjectTypeAssertion"},
			wantSuggestions: []string{"replaceObjectTypeAssertionWithSatisfies"},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runConsistentTypeAssertions(test, consistentTypeAssertionsFile,
				testCase.sourceText, options)
			rule_testing.ExpectFindings(test, result, testCase.wantIds...)
			var offered []string
			for _, diagnostic := range result.Diagnostics {
				for _, suggestion := range diagnostic.Suggestions {
					offered = append(offered, suggestion.Message.Id)
				}
			}
			if len(offered) != len(testCase.wantSuggestions) {
				test.Fatalf("offered %v suggestions, wanted %v", offered, testCase.wantSuggestions)
			}
			for index, wanted := range testCase.wantSuggestions {
				if offered[index] != wanted {
					test.Errorf("suggestion %d is %q, wanted %q", index, offered[index], wanted)
				}
			}
		})
	}
}

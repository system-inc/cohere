package nexus

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// abbreviatedCookieLibraryFiles is a typed program around one subject file, with an installed package whose options
// type declares a cookie's `maxAge`, so a subject can write a key a dependency chose.
func abbreviatedCookieLibraryFiles(source string) map[string]string {
	return map[string]string{
		"subject.ts": source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], ` +
			`"moduleDetection": "force", "types": [] }, "include": ["subject.ts"] }`,
		"node_modules/cookie-kit/index.d.ts": "export interface CookieOptions {\n    maxAge?: number;\n}\n" +
			"export declare function setCookie(name: string, value: string, options: CookieOptions): void;\n",
	}
}

// `max` and `min` are judged between two words as well as whole, as a prefix and as a suffix (#p8vappq), `max` with its
// one spelling and `min` with two, a minimum and minutes (#km58hdb). A library's `maxAge` and a call of `Math.max` are
// spellings someone outside the project chose, and keep them through the allowances every word has. Each row names the
// text every finding covers, in order, and the message the first one carries.
func TestConsistencyNoAbbreviatedIdentifierJudgesMaximumAndMinimumBetweenWords(test *testing.T) {
	test.Parallel()
	cases := []struct {
		name, source string
		want         []string
		message      string
	}{
		{
			"Max between two words",
			"export function getMaxAgeInMilliseconds() { return 1; }\n",
			[]string{"getMaxAgeInMilliseconds"},
			`Use "getMaximumAgeInMilliseconds".`,
		},
		{
			"min as a prefix",
			"export function minValueOf(values: number[]) { return values[0]; }\n",
			[]string{"minValueOf"},
			`Use "minimumValueOf" or "minutesValueOf", whichever it means.`,
		},
		{
			"a library's maxAge key",
			"import { setCookie } from 'cookie-kit';\nsetCookie('session', 'value', { maxAge: 60 });\n",
			nil,
			"",
		},
		{"a call of Math.max", "export const largest = Math.max(1, 2);\n", nil, ""},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedCookieLibraryFiles(testCase.source),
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

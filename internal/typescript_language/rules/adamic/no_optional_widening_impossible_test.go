package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// TestNoOptionalWideningPassesOverAMemberNoValueCanBe: a union narrowed by an intersection keeps a member that is two
// literals at once until the checker reduces it, and no value is ever seen through that one. Each quiet row stands
// beside one where the member a value can be hides the key, which is still reported.
func TestNoOptionalWideningPassesOverAMemberNoValueCanBe(test *testing.T) {
	test.Parallel()
	const declared = "type AskType = { outcome: 'Success'; value: number } | " +
		"{ outcome: 'Failure'; message: string; data?: string };\n" +
		"type HidingType = { outcome: 'Success'; value: number } | { outcome: 'Failure'; message: string };\n" +
		"interface Failure { outcome: 'Failure'; message: string; data?: string }\n"
	for name, row := range map[string]struct {
		source     string
		isReported bool
	}{
		"a union narrowed by its outcome": {
			source: "export function seen(failed: AskType & { outcome: 'Failure' }): Failure { return failed; }\n",
		},
		"the same where the failure hides the key": {
			source: "export function seen(failed: HidingType & { outcome: 'Failure' }): Failure " +
				"{ return failed; }\n",
			isReported: true,
		},
		"the same inside a property": {
			source: "export function seen(held: { failed: AskType & { outcome: 'Failure' } }): " +
				"{ failed: Failure } { return held; }\n",
		},
		"inside a property where the failure hides the key": {
			source: "export function seen(held: { failed: HidingType & { outcome: 'Failure' } }): " +
				"{ failed: Failure } { return held; }\n",
			isReported: true,
		},
		"a generic one, asked of a type argument": {
			source: "type FailedType<Result> = Result & { outcome: 'Failure' };\n" +
				"export function seen(failed: FailedType<AskType>): Failure { return failed; }\n",
		},
		"a value that is nothing but impossible": {
			source: "export function seen(both: { kind: 'a' } & { kind: 'b' }): { kind: 'a'; note?: string } " +
				"{ return both; }\n",
		},
		"two members that can both be": {
			source: "export function seen(both: { kind: 'a' } & { size: number }): { kind: 'a'; note?: string } " +
				"{ return both; }\n",
			isReported: true,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := declared + row.source
			expectNoTypeErrors(test, map[string]string{"Case.ts": source})
			result := runAdamic(test, NoOptionalWidening, source)
			if row.isReported {
				rule_testing.ExpectFindings(test, result, "optionalWidening")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}

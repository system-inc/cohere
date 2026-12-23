package nexus

import "testing"

// A member named exactly `value` holds what its container holds, and one that opens with a capital is another
// vocabulary's word. Neither is asked for a question.
func TestConsistencyRequireBooleanNameLeavesValueAndAnotherVocabularysWord(test *testing.T) {
	test.Parallel()
	runFieldNameCases(test, ConsistencyRequireBooleanName, []fieldNameCase{
		{
			name: "value, on a type, a class, a literal and a schema's field",
			source: `export interface JsonBooleanInterface { readonly kind: 'Boolean'; readonly value: boolean }
export class Held { value = true; }
export const node = { value: false };
export const FlagFields = { value: Schema.boolean() };`,
		},
		{
			name: "a longer name that holds value",
			source: `export interface FlagInterface { defaultValue: boolean; values: boolean }
export const FlagFields = { valueHeld: Schema.boolean() };`,
			want: []string{"stateQuestion defaultValue", "stateQuestion values", "fieldQuestion valueHeld"},
		},
		{
			name: "a member that opens with a capital, on a type, a literal and a schema's field",
			source: `export interface ScalarTypesInterface { Text: string; Boolean: boolean }
export const rules = { ArrayUnique: true };
export const RuleFields = { ArrayUnique: Schema.boolean() };`,
		},
		{
			name: "a member of the same word in lower case",
			source: `export interface ScalarTypesInterface { boolean: boolean }
export const rules = { arrayUnique: true };`,
			want: []string{"stateQuestion boolean", "stateQuestion arrayUnique"},
		},
		{
			name:   "an exported const, which the house spells with a capital",
			source: `export const ShouldRun = true;`,
			want:   []string{"refusedWord ShouldRun"},
		},
	})
}

// The time rules leave a member that opens with a capital the same way, and judge an exported const.
func TestConsistencyRequireTimeUnitLeavesAnotherVocabularysWord(test *testing.T) {
	test.Parallel()
	runFieldNameCases(test, ConsistencyRequireTimeUnit, []fieldNameCase{
		{
			name: "a member of a type, a table and a schema's fields",
			source: `export interface StatusInterface { GatewayTimeout: number }
export const StatusKind = { RequestTimeout: 408 } as const;
export const StatusFields = { RequestTimeout: Schema.number() };`,
		},
		{
			name: "the same words in lower case, and an exported const",
			source: `export interface StatusInterface { gatewayTimeout: number }
export const status = { requestTimeout: 408 };
export const RequestTimeout = 408;`,
			want: []string{"duration gatewayTimeout", "duration requestTimeout", "duration RequestTimeout"},
		},
	})
}

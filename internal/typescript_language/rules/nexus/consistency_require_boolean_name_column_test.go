package nexus

import "testing"

// A list's rows share their keys, so a key that is a boolean in one row and something else in another names no state:
// a time or `false`, or a value of the wrong kind given on purpose. A row that lacks the key, or has nothing there,
// leaves it a boolean.
func TestConsistencyRequireBooleanNameReadsAKeyThroughAListsRows(test *testing.T) {
	test.Parallel()
	const cases = "interface RowInterface { name: string }\n" +
		"declare function cases<Row extends RowInterface>(name: string, rows: readonly Row[]): void;\n"
	runFieldNameCasesIn(test, ConsistencyRequireBooleanName, "Subject.ts", []fieldNameCase{
		{
			name: "a number in another row",
			source: cases + `cases('held', [{ name: 'a', asks: 5000 }, { name: 'b', asks: false }]);
export const rows = [{ name: 'a', refresh: false }, { name: 'b', refresh: 250 }];`,
		},
		{
			name: "something else in another row, as const, in parentheses and held to a type",
			source: cases + `cases('held', [({ name: 'a', takes: false } as const), { name: 'b', takes: 'none' }]);
cases('held', [{ name: 'a', keeps: false }, ({ name: 'b', keeps: 5 } as const)]);
export const rows = [{ name: 'a', given: true } satisfies object, { name: 'b', given: {} }];`,
		},
		{
			name: "by a quoted name and a shorthand",
			source: cases + `declare const wait: number;
cases('held', [{ name: 'a', 'wait': false }, { name: 'b', wait }]);`,
		},
		{
			name: "a boolean, nothing or no key at all in the others",
			source: cases + `cases('held', [{ name: 'a', stops: true }, { name: 'b', stops: undefined }]);
cases('held', [{ name: 'a', begins: true }, { name: 'b', begins: null }, { name: 'c' }]);`,
			want: []string{"stateQuestion stops", "stateQuestion begins"},
		},
		{
			name: "something else under another key, in another list, or a level down",
			source: cases + `cases('held', [{ name: 'a', stops: true }, { name: 'b', begins: 5 }]);
export const other = [{ stops: 5 }];
cases('held', [{ name: 'a', inner: { begins: true } }, { name: 'b', inner: { begins: 5 } }]);`,
			want: []string{"stateQuestion stops", "stateQuestion begins"},
		},
	})
}

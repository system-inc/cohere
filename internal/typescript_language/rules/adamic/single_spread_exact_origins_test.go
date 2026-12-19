package adamic

import (
	"testing"
)

// recordBuildPrelude declares the values a key-by-key build writes, and a function whose parameter the `@exact` tag
// declares exact, beside markerPrelude's marked merged.
const recordBuildPrelude = `declare const questions: { readonly id: string; readonly value: number }[];
declare function use(value: unknown): void;
/** @exact shape */
function tagged<Shape extends object>(shape: Shape): Shape { return { ...base, ...shape }; }
`

// TestExactRecordBuiltKeyByKeyIsExactByOrigin (#3b0v08n, form 1): a const initialized with a fresh `{}`, written only by
// indexed assignment under a string or number key before the read, is exact at the read, passed to the marker or the
// tag and spread. A record typed the same but made any other way, or touched any other way before the read, is not:
// the pin is a `Record<string, number>` assigned from an object holding a symbol key, which a spread copies.
func TestExactRecordBuiltKeyByKeyIsExactByOrigin(test *testing.T) {
	test.Parallel()
	runExactRowsAfter(test, markerPrelude+recordBuildPrelude, exactMarkerFiles, map[string]exactRow{
		"built in a loop, passed to the marker": {source: `const fields: Record<string, number> = {};
for (const question of questions) fields[question.id] = question.value;
merged(fields);`},
		"built in a loop, passed to the tag": {source: `const fields: Record<string, number> = {};
for (const question of questions) fields[question.id] = question.value;
tagged(fields);`},
		"built, then spread": {source: `const fields: Record<string, number> = {};
fields['a'] = 1;
const copy = { ...base, ...fields };`},
		"a key of literals": {source: `declare const key: 'a' | 'b';
const fields: Record<string, number> = {};
fields[key] = 1;
merged(fields);`},
		"a number key": {source: `const fields: Record<number, string> = {};
fields[0] = 'first';
merged(fields);`},
		"passed after the read": {source: `const fields: Record<string, number> = {};
fields['a'] = 1;
merged(fields);
use(fields);`},
		"the pin: assigned from an object holding a symbol key": {`declare const hidden: unique symbol;
const wide = { [hidden]: 1, a: 2 };
const fields: Record<string, number> = wide;
const copy = { ...base, ...fields };`, []string{"laterSpread"}, []string{"...fields"}},
		"a literal with members": {`const fields: Record<string, number> = { a: 1 };
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"a let": {`let fields: Record<string, number> = {};
fields['a'] = 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"Object.assign into it": {`const fields: Record<string, number> = {};
Object.assign(fields, { a: 1 });
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"an alias": {`const fields: Record<string, number> = {};
const other = fields;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"put in an object by shorthand": {`const fields: Record<string, number> = {};
const holder = { fields };
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"passed to a call before the read": {`const fields: Record<string, number> = {};
use(fields);
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"written in a closure": {`const fields: Record<string, number> = {};
questions.forEach((question) => { fields[question.id] = question.value; });
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"read in a closure": {`const fields: Record<string, number> = {};
fields['a'] = 1;
const later = (): object => merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"a compound write": {`const fields: Record<string, number> = {};
fields['a'] = 1;
fields['a'] += 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"a key typed any": {`declare const key: any;
const fields: Record<string, number> = {};
fields[key] = 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
		"passed after the read in a loop around it": {`const fields: Record<string, number> = {};
for (const question of questions) {
	merged(fields);
	use(fields);
}`, []string{"inexactArgument"}, []string{"fields"}},
		"a type with a property": {`const fields: { a?: number; [key: string]: number | undefined } = {};
fields['b'] = 1;
merged(fields);`, []string{"inexactArgument"}, []string{"fields"}},
	})
}

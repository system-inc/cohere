package nexus

import "testing"

// madeUpKeyCalls are the ways a parameter declares nothing of what it is handed, and the ways it declares something.
const madeUpKeyCalls = `
interface FrameInterface { kind: string }
interface GuardInterface { isValid(value: unknown): boolean }
declare const guard: GuardInterface;
declare function hold<Value>(value: Value): Value;
declare function holdFrame<Value extends FrameInterface>(value: Value): Value;
declare function holdObject(value: object): void;
declare function send(name: string, ...values: unknown[]): void;
declare function sendFrames(...values: FrameInterface[]): void;
declare function read(this: void, value: unknown, frame: FrameInterface): void;
declare class Holder { constructor(value: unknown); }
`

// A key of a value a test makes up for a parameter that declares nothing of it is the test's data.
func TestConsistencyRequireBooleanNameLeavesATestsMadeUpKey(test *testing.T) {
	test.Parallel()
	runFieldNameCasesIn(test, ConsistencyRequireBooleanName, "Subject.Test.ts", []fieldNameCase{
		{
			name: "handed to unknown, to an unconstrained type parameter, to a rest of unknown and to a constructor",
			source: madeUpKeyCalls + `guard.isValid({ kind: 'tick', extra: true });
hold({ extra: true });
send('tick', { extra: true }, { stray: false });
read({ extra: true }, { kind: 'tick' });
new Holder({ extra: true });`,
		},
		{
			name: "handed to a view of an unconstrained type parameter, as an equality check takes its two sides",
			source: madeUpKeyCalls + `type ViewType<Value, Depth extends readonly unknown[] = []> = Depth['length'] extends 8
    ? Value
    : Value extends Date
      ? Value
      : { readonly [Key in keyof Value]: ViewType<Value[Key], [...Depth, unknown]> };
declare function equal<Value>(actual: ViewType<Value>, expected: ViewType<Value>): void;
declare function seal<Value>(value: Readonly<Value>): void;
equal({ kind: 'tick', extra: guard.isValid(1) }, { kind: 'tick', extra: true });
equal([{ extra: true }], [{ extra: true }]);
seal({ extra: true });`,
		},
		{
			name: "handed to a view of a constrained one, and to a type that holds the parameter in a member",
			source: madeUpKeyCalls + `type ViewType<Value> = { readonly [Key in keyof Value]: Value[Key] };
type BoxType<Value> = { value: Value };
declare function sameFrame<Value extends FrameInterface>(actual: ViewType<Value>): void;
declare function box<Value>(held: BoxType<Value>): void;
sameFrame({ kind: 'tick', extra: true });
box({ value: { stray: true } });`,
			want: []string{"stateQuestion extra", "stateQuestion stray"},
		},
		{
			name: "nested in the value, in a list and in parentheses",
			source: madeUpKeyCalls + `guard.isValid({ settings: { extra: true } });
guard.isValid([1, { extra: true }]);
guard.isValid(({ extra: true }));`,
		},
		{
			name: "handed to any: JSON.stringify's text, by its own name, by one of ours and by a const, and a rest of any",
			source: madeUpKeyCalls + `const serialize = JSON.stringify;
declare function log(...values: any[]): void;
JSON.stringify({ name: 'example', private: true });
serialize({ messages: [{ stream: true }] });
const row = { notNull: true };
JSON.stringify(row);
log('row', { stray: true });`,
		},
		{
			name: "handed to a parameter that declares something of it",
			source: madeUpKeyCalls + `const tick = { kind: 'tick', extra: true };
holdFrame(tick);
holdFrame({ kind: 'tick', stray: true });
holdObject({ loose: true });
sendFrames(tick);`,
			want: []string{"stateQuestion extra", "stateQuestion stray", "stateQuestion loose"},
		},
		{
			name: "in a value given a name and handed whole, untyped or as unknown",
			source: madeUpKeyCalls + `const frame = { kind: 'tick', nested: { extra: true } };
guard.isValid(frame);
const given: unknown = { extra: true };
guard.isValid(given);`,
		},
		{
			name: "in a value given a name, handed whole twice",
			source: madeUpKeyCalls + `const frame = { kind: 'tick', extra: true };
guard.isValid(frame);
new Holder(frame);`,
		},
		{
			name: "in a value given a name, handed whole and then read another way",
			source: madeUpKeyCalls + `const keyed = { extra: true };
guard.isValid(keyed);
hold(keyed.extra);
const spread = { stray: true };
guard.isValid(spread);
hold({ ...spread });
const short = { loose: true };
guard.isValid(short);
hold({ short });
const shaped = { kind: 'tick', spare: true };
guard.isValid(shaped);
holdFrame(shaped);`,
			want: []string{"stateQuestion extra", "stateQuestion stray", "stateQuestion loose", "stateQuestion spare"},
		},
		{
			name: "in a value another file may read",
			source: madeUpKeyCalls + `export const frame = { extra: true };
guard.isValid(frame);
const listed = { stray: true };
guard.isValid(listed);
export { listed };`,
			want: []string{"stateQuestion extra", "stateQuestion stray"},
		},
		{
			name: "in a value given a name that is not handed whole",
			source: madeUpKeyCalls + `const frame = { kind: 'tick', extra: true };
guard.isValid(frame.kind);
guard.isValid({ ...frame });
const unused = { stray: true };
{
	const unused = { kind: 'tick' };
	guard.isValid(unused);
}`,
			want: []string{"stateQuestion extra", "stateQuestion stray"},
		},
		{
			name: "in a variable that can change, and in a const whose type declares the key",
			source: madeUpKeyCalls + `let frame = { extra: true };
guard.isValid(frame);
const typed: { stray: boolean } = { stray: true };
guard.isValid(typed);`,
			want: []string{"stateQuestion extra", "stateQuestion stray"},
		},
		{
			name: "that its test declares, handed to nothing",
			source: madeUpKeyCalls + `export interface RowInterface { extra: boolean }
export const row = { extra: true };`,
			want: []string{"stateQuestion extra", "stateQuestion extra"},
		},
	})
}

// A test's helper and a scenes file are test material, and make values up as a test does.
func TestTheNameRulesLeaveAKeyTestMaterialMakesUp(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"source/tests/Repository.ts", "tests/fixtures/Repository.ts", "Chat.Scenes.ts"} {
		runFieldNameCasesIn(test, ConsistencyRequireBooleanName, fileName, []fieldNameCase{{
			name: "in " + fileName,
			source: `const write = (fields: object) => JSON.stringify({ ...fields, name: 'made', private: true });
export const row = { stray: true };`,
			want: []string{"stateQuestion stray"},
		}})
		runFieldNameCasesIn(test, ConsistencyRequireTimeUnit, fileName, []fieldNameCase{{
			name:   "in " + fileName,
			source: "export const text = JSON.stringify({ timeout: 5 });\nexport const row = { delay: 5 };",
			want:   []string{"duration delay"},
		}})
	}
}

// Outside test material an object sent off as unknown or any is one nobody typed, so its keys are judged. A `tests`
// folder that Next serves as a route is the product's, and so is a folder whose name only holds the word.
func TestConsistencyRequireBooleanNameJudgesAKeyHandedToUnknownOutsideATest(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"subject.ts", "SubjectTest.ts", "contests/Entry.ts", "app/tests/route.ts"} {
		runFieldNameCasesIn(test, ConsistencyRequireBooleanName, fileName, []fieldNameCase{{
			name:   "in " + fileName,
			source: madeUpKeyCalls + `guard.isValid({ extra: true });`,
			want:   []string{"stateQuestion extra"},
		}, {
			name:   "in the JSON text " + fileName + " writes",
			source: `export const text = JSON.stringify({ extra: true });`,
			want:   []string{"stateQuestion extra"},
		}})
	}
}

// The time rule leaves the same keys, by the same reader.
func TestConsistencyRequireTimeUnitLeavesATestsMadeUpKey(test *testing.T) {
	test.Parallel()
	runFieldNameCasesIn(test, ConsistencyRequireTimeUnit, "Subject.Test.ts", []fieldNameCase{
		{
			name: "handed to unknown, straight and by its name",
			source: madeUpKeyCalls + `guard.isValid({ timeout: 5 });
JSON.stringify({ timeout: 5 });
const user = { name: 'Ada', age: 36 };
guard.isValid(user);`,
		},
		{
			name:   "handed to a parameter that declares something of it",
			source: madeUpKeyCalls + `holdFrame({ kind: 'tick', timeout: 5 });`,
			want:   []string{"duration timeout"},
		},
	})
}

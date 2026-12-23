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
			name: "nested in the value, in a list and in parentheses",
			source: madeUpKeyCalls + `guard.isValid({ settings: { extra: true } });
guard.isValid([1, { extra: true }]);
guard.isValid(({ extra: true }));`,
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
			name: "that its test declares, handed to nothing",
			source: madeUpKeyCalls + `export interface RowInterface { extra: boolean }
export const row = { extra: true };`,
			want: []string{"stateQuestion extra", "stateQuestion extra"},
		},
	})
}

// Outside a test an object sent off as unknown is one nobody typed, so its keys are judged.
func TestConsistencyRequireBooleanNameJudgesAKeyHandedToUnknownOutsideATest(test *testing.T) {
	test.Parallel()
	for _, fileName := range []string{"subject.ts", "SubjectTest.ts"} {
		runFieldNameCasesIn(test, ConsistencyRequireBooleanName, fileName, []fieldNameCase{{
			name:   "in " + fileName,
			source: madeUpKeyCalls + `guard.isValid({ extra: true });`,
			want:   []string{"stateQuestion extra"},
		}})
	}
}

// The time rule leaves the same keys, by the same reader.
func TestConsistencyRequireTimeUnitLeavesATestsMadeUpKey(test *testing.T) {
	test.Parallel()
	runFieldNameCasesIn(test, ConsistencyRequireTimeUnit, "Subject.Test.ts", []fieldNameCase{
		{
			name:   "handed to unknown",
			source: madeUpKeyCalls + `guard.isValid({ timeout: 5 });`,
		},
		{
			name:   "handed to a parameter that declares something of it",
			source: madeUpKeyCalls + `holdFrame({ kind: 'tick', timeout: 5 });`,
			want:   []string{"duration timeout"},
		},
	})
}

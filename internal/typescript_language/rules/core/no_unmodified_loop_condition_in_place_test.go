package core

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// inPlaceAmbient declares what the loops below call without showing what it does, and `console` as `@types/node` does
// in a project without the DOM's types.
const inPlaceAmbient = `interface Console { log(...values: unknown[]): void }
declare var console: Console;
interface Box { size: number; valueOf(): number; grow(): number; settle(): number }
declare function log(...values: unknown[]): void;
declare function advance(date: Date): boolean;
declare function addDays(date: Date, count: number): Date;
declare function pause(): Promise<void>;
`

// inPlaceImported is a module whose functions a loop's file can call and not see into, as far as the rule goes.
const inPlaceImported = `export function takeRow(date: Date): string {
    date.setDate(date.getDate() + 1);
    return date.toISOString();
}
export function printDay(date: Date): string { return date.toISOString(); }
`

// inPlaceOpening is what each loop below stands on.
const inPlaceOpening = `import { printDay, takeRow } from './Days';
const start = new Date(0);
const day = new Date(0);
const end = new Date(9);
const nights: string[] = [];
const days: Date[] = [];
declare const box: Box;
declare const limit: Box;
declare const isLate: boolean;
`

// inPlaceReported is the names the rule reports in source, in order.
func inPlaceReported(test *testing.T, source string) []string {
	test.Helper()
	const fileName = "source/Loops.ts"
	result := rule_testing.RunTypedFiles(test, NoUnmodifiedLoopCondition, map[string]string{
		fileName:              inPlaceOpening + source,
		"source/Days.ts":      inPlaceImported,
		"source/ambient.d.ts": inPlaceAmbient,
	}, fileName)
	names := []string{}
	for _, diagnostic := range result.Diagnostics {
		names = append(names, result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	return names
}

// A loop that changes the object its condition compares ends, though it never assigns the name (#d9pafdf). ESLint
// reports each of these.
func TestNoUnmodifiedLoopConditionSeesAnObjectChangeInPlace(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
	}{
		{"a date's own setter", `
const formatDay = (date: Date) => date.toISOString().slice(0, 10);
while(day < end) {
    nights.push(formatDay(day));
    day.setUTCDate(day.getUTCDate() + 1);
}`},
		{"a setter in a for update", `for(; day < end; day.setDate(day.getDate() + 1)) { log(day.getTime()); }`},
		{"a setter through a cast", `while(day < end) { (day as Date).setDate(4); }`},
		{"a setter whose value is read", `while(day < end) { log(day.setDate(day.getDate() + 1)); }`},
		{"the other side of the comparison changes", `while(day < end) { end.setDate(end.getDate() - 1); }`},
		{"a field written", `while(box < limit) { box.size += 1; }`},
		{"a field deleted", `
declare const taken: Record<string, boolean>;
const key: string = 'a';
while(key in taken) { delete taken[key]; }`},
		{"a method of the project's own", `while(box < limit) { box.grow(); }`},
		{"handed to a function", `while(day < end) { advance(day); }`},
		{"handed to a function and awaited", `
async function run() { while(day < end) { await advance(day); await pause(); } }`},
		{"handed over in a for update", `for(; day < end; advance(day)) { log(1); }`},
		{"handed over and its answer dropped", `while(day < end) { void advance(day); }`},
		{"handed over behind a condition", `while(day < end) { isLate && advance(day); }`},
		{"handed over in a branch", `while(day < end) { isLate ? log(1) : advance(day); }`},
		{"handed over beside another update", `for(let index = 0; day < end; advance(day), index++) { log(index); }`},
		{"handed over in a callback nobody reads", `while(day < end) { nights.forEach(() => advance(day)); }`},
		{"a function of this file that changes it and answers", `
function step(date: Date): string { date.setDate(date.getDate() + 1); return date.toISOString(); }
while(day < end) { nights.push(step(day)); }`},
		{"the same as an arrow function", `
const step = (date: Date) => date.setDate(date.getDate() + 1);
while(day < end) { log(step(day)); }`},
		{"a function the loop calls", `
while(day < end) { step(); }
function step(): void { day.setDate(day.getDate() + 1); }`},
		{"a library function that changes what it is handed first", `
while(box < limit) { log(Object.assign(box, { size: box.size + 1 })); }`},
		{"a library function that hands it on", `while(day < end) { advance.call(null, day); }`},
		{"a library function that hands it on in a list", `while(day < end) { Reflect.apply(advance, null, [day]); }`},
		{"a library function that hands it on beside a function", `
while(day < end) { nights.forEach(function(this: Date) { this.setDate(4); }, day); }`},
		{"a method of this file that changes it and answers", `
const calendar = { step(date: Date) { return date.setDate(date.getDate() + 1); } };
while(day < end) { log(calendar.step(day)); }`},
		{"a field holding a function that changes it and answers", `
const calendar = { step: (date: Date) => date.setDate(date.getDate() + 1) };
while(day < end) { log(calendar.step(day)); }`},
		{"a class's field holding a function that changes it and answers", `
class Calendar { step = (date: Date) => date.setDate(date.getDate() + 1); }
const calendar = new Calendar();
while(day < end) { log(calendar.step(day)); }`},
		{"a console of the file's own", `
{
    const console = { log(date: Date): void { date.setDate(date.getDate() + 1); } };
    while(day < end) { console.log(day); }
}`},
		{"read as a number", `while(+day !== +end) { day.setDate(day.getDate() + 1); }`},
		{"read as a number and nothing else", `while(-day) { day.setTime(0); }`},
		{"read as text", "while(`${day}` !== 'x') { day.setDate(day.getDate() + 1); }"},
		{"compared by way of a choice", `while((isLate ? day : start) < end) { day.setDate(day.getDate() + 1); }`},
		{"compared by way of a default", `
declare const chosen: Date | undefined;
while((chosen ?? day) < end) { day.setDate(day.getDate() + 1); }`},
		{"a type that doesn't say", `
declare const cursor: any;
while(cursor < 9) { cursor.next(); }`},
		{"a type parameter of dates", `
function walk<T extends Date>(from: T, to: T): void { while(from < to) { from.setDate(from.getDate() + 1); } }`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if names := inPlaceReported(test, testCase.source); len(names) != 0 {
				test.Errorf("reported %v, want nothing", names)
			}
		})
	}
}

// What a loop that changes nothing looks like, though it touches the object. Each stays reported.
func TestNoUnmodifiedLoopConditionStillReportsAnObjectNothingChanges(test *testing.T) {
	test.Parallel()

	both := []string{"day", "end"}
	for _, testCase := range []struct {
		name    string
		source  string
		reports []string
	}{
		{"nothing touches it", `while(day < end) { log(1); }`, both},
		{"a forgotten step, formatted here", `
const formatDay = (date: Date) => date.toISOString().slice(0, 10);
while(day < end) { nights.push(formatDay(day)); }`, both},
		{"a forgotten step, formatted elsewhere", `while(day < end) { nights.push(printDay(day)); }`, both},
		{"a getter whose value is read", `while(day < end) { log(day.getTime()); }`, both},
		{"a new day nobody uses", `while(day < end) { const next = addDays(day, 1); log(next); }`, both},
		{"a setter called on a copy", `
while(day < end) { const next = new Date(day); next.setDate(next.getDate() + 1); }`, both},
		{"a setter called on a copy in one expression", `while(day < end) { new Date(day).setDate(4); }`, both},
		{"a function that copies its parameter first", `
function following(date: Date): Date { date = new Date(date); date.setDate(date.getDate() + 1); return date; }
while(day < end) { log(following(day)); }`, both},
		{"a function that gathers its parameters", `
function newest(...dates: Date[]): Date | undefined { dates.sort(); return dates[0]; }
while(day < end) { log(newest(day)); }`, both},
		{"a function elsewhere that changes it and answers", `while(day < end) { nights.push(takeRow(day)); }`, both},
		{"a function asked about it", `while(day < end) { if(advance(day)) { log(1); } }`, both},
		{"a function asked about it before another", `while(day < end) { advance(day) && log(1); }`, both},
		{"a function asked about it to choose", `while(day < end) { advance(day) ? log(1) : log(2); }`, both},
		{"a function asked about it in a for condition", `for(; day < end && advance(day);) { log(1); }`, both},
		{"a function whose answer is kept", `
let last = '';
while(day < end) { last = printDay(day); }
log(last);`, both},
		{"a method of the project's own that only begins like a setter", `
while(box < limit) { log(box.settle()); }`, []string{"box", "limit"}},
		{"a callback that answers about it", `while(day < end) { log(days.filter((other) => advance(day))); }`, both},
		{"printed on the console", `while(day < end) { console.log(day); }`, both},
		{"put in a list", `while(day < end) { days.push(day); }`, both},
		{"copied from, by a library function", `
declare const other: Box;
while(box < limit) { Object.assign(other, box); }`, []string{"box", "limit"}},
		{"a field read", `while(box < limit) { log(box.size); }`, []string{"box", "limit"}},
		{"changed before the loop", `day.setDate(4); while(day < end) { log(1); }`, both},
		{"changed in a for initializer", `for(day.setDate(4); day < end;) { log(1); }`, both},
		{"a number handed to a function", `
const count: number = 0;
const most: number = 9;
while(count < most) { log(count); }`, []string{"count", "most"}},
		{"a number with a brand", `
declare const count: number & { unit: 'Day' };
while(count < 9) { log(count); }`, []string{"count"}},
		{"a number a type parameter stands for", `
function count<T extends number>(from: T): void { while(from < 9) { log(from); } }`, []string{"from"}},
		{"a list asked whether it is there", `while(days) { days.pop(); }`, []string{"days"}},
		{"a list asked whether it isn't", `
declare const waiting: Box | undefined;
while(!waiting) { log(waiting); }`, []string{"waiting"}},
		{"which object it is", `while(box !== limit) { box.grow(); }`, []string{"box", "limit"}},
		{"which object it is, loosely", `while(box != limit) { box.grow(); }`, []string{"box", "limit"}},
		{"what kind of object it is", `while(day instanceof Date) { day.setDate(4); }`, []string{"day"}},
		{"a date that only chooses", `while((day ? 1 : 0) < 9) { day.setDate(4); }`, []string{"day"}},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if names := inPlaceReported(test, testCase.source); !slices.Equal(names, testCase.reports) {
				test.Errorf("reported %v, want %v", names, testCase.reports)
			}
		})
	}
}

// A comparison that reads a member is dropped whole, whatever the loop does, as ESLint drops it.
func TestNoUnmodifiedLoopConditionLeavesAMemberReadAlone(test *testing.T) {
	test.Parallel()

	for _, source := range []string{
		`while(box.size < 9) { log(1); }`,
		`while(day.getTime() < end.getTime()) { log(1); }`,
	} {
		if names := inPlaceReported(test, source); len(names) != 0 {
			test.Errorf("%s reported %v, want nothing", source, names)
		}
	}
}

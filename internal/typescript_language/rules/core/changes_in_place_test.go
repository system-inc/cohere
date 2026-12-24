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
		{"handed over in a callback", `while(day < end) { nights.forEach(() => { advance(day); }); }`},
		{"a function of this file that changes it and answers", `
function step(date: Date): string { date.setDate(date.getDate() + 1); return date.toISOString(); }
while(day < end) { nights.push(step(day)); }`},
		{"the same as an arrow function", `
const step = (date: Date) => date.setDate(date.getDate() + 1);
while(day < end) { log(step(day)); }`},
		{"handed over inside an object", `
declare function travel(stay: { day: Date; nights: number }): void;
while(day < end) { travel({ day, nights: 2 }); }`},
		{"handed over in a named field", `
declare function travel(stay: { from: Date }): void;
while(day < end) { travel({ from: day }); }`},
		{"handed over in an object in an object", `
declare function travel(trip: { stay: { day: Date } }): void;
while(day < end) { travel({ stay: { day } }); }`},
		{"handed by a short callback to a function of this file that changes it", `
function serve(night: string, date: Date): void { log(night); date.setDate(date.getDate() + 1); }
while(day < end) { nights.forEach((night) => serve(night, day)); }`},
		{"a function the loop calls", `
while(day < end) { step(); }
function step(): void { day.setDate(day.getDate() + 1); }`},
		{"an arrow function in a const that the loop calls", `
const step = () => { day.setDate(day.getDate() + 1); };
while(day < end) { step(); }`},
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
		{"a function that takes another date for its parameter out of an object first", `
declare function copyOf(date: Date): { date: Date };
function following(date: Date): Date { ({ date } = copyOf(date)); date.setDate(date.getDate() + 1); return date; }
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
		{"a function asked, that asks the box's own method", `
function ask(given: Box): number { return given.grow(); }
while(box < limit) { log(ask(box)); }`, []string{"box", "limit"}},
		{"a function asked, that uses arguments", `
function ask(date: Date): number { return arguments.length + date.getHours(); }
while(day < end) { log(ask(day)); }`, both},
		{"another name for it", `while(day < end) { const next = day; log(next.getTime()); }`, both},
		{"a method of the project's own that only begins like a setter", `
while(box < limit) { log(box.settle()); }`, []string{"box", "limit"}},
		{"a callback that answers about it", `while(day < end) { log(days.filter((other) => advance(day))); }`, both},
		{"printed on the console", `while(day < end) { console.log(day); }`, both},
		{"put in a list", `while(day < end) { days.push(day); }`, both},
		{"an arrow function that the loop calls only prints it", `
const print = () => { console.log(day); };
while(day < end) { print(); }`, both},
		{"an arrow function that steps is called before the loop", `
const step = () => { day.setDate(day.getDate() + 1); };
step();
while(day < end) { log(1); }`, both},
		{"a short arrow function that the loop calls gives back what another answers", `
const step = () => advance(day);
while(day < end) { step(); }`, both},
		{"a function declaration that the loop calls gives back what another answers", `
function step(): boolean { return advance(day); }
while(day < end) { step(); }`, both},
		{"put in a list inside an object", `
const visits: { day: Date }[] = [];
while(day < end) { visits.push({ day }); }`, both},
		{"a function asked about an object it is in", `
declare function titleOf(stay: { day: Date }): string;
while(day < end) { log(titleOf({ day })); }`, both},
		{"handed by a short callback to a function that can't be read", `
while(day < end) { nights.forEach(() => advance(day)); }`, both},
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

// A function of this file is read where nobody reads what a call of it gives back. It is a step when its body changes
// the object, and stays a possible one where the body loses sight of it or another body may run. Each loop is quiet.
func TestNoUnmodifiedLoopConditionReadsAFunctionThatMayStep(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
	}{
		{"it changes the date", `
function step(date: Date): void { date.setDate(date.getDate() + 1); }
while(day < end) { step(day); }`},
		{"it hands the date to another that changes it", `
function step(date: Date): void { move(date); }
function move(date: Date): void { date.setDate(date.getDate() + 1); }
while(day < end) { step(day); }`},
		{"it hands the date to one that can't be read", `
function step(date: Date): void { advance(date); }
while(day < end) { step(day); }`},
		{"it calls itself and changes the date", `
function step(date: Date, times: number): void { if(times > 0) { step(date, times - 1); date.setDate(4); } }
while(day < end) { step(day, 2); }`},
		{"it gives back what the box's own method answers", `
function step(given: Box): number { return given.grow(); }
while(box < limit) { step(box); }`},
		{"a short arrow function gives it back", `
const step = (given: Box) => given.grow();
while(box < limit) { step(box); }`},
		{"it is asked once and called once", `
function step(given: Box): number { return given.grow(); }
while(box < limit) { log(step(box)); step(box); }`},
		{"it gathers its parameters", `
function step(...dates: Date[]): void { dates[0]?.setDate(4); }
while(day < end) { step(day); }`},
		{"it takes its parameter apart", `
declare const tray: { parts: number[]; valueOf(): number };
function fill({ parts }: { parts: number[] }): void { parts.push(1); }
while(tray < limit) { fill(tray); }`},
		{"it uses arguments", `
function step(date: Date): void { (arguments[0] as Date).setDate(4); }
while(day < end) { step(day); }`},
		{"it names no parameter", `
const step: (date: Date) => void = function() { (arguments[0] as Date).setDate(4); };
while(day < end) { step(day); }`},
		{"it is handed a list first", `
declare const pair: [number, number];
function step(first: number, second: number, date: Date): void { date.setDate(first + second); }
while(day < end) { step(...pair, day); }`},
		{"it says what this is", `
function step(this: void, date: Date): void { date.setDate(4); }
while(day < end) { step(day); }`},
		{"it changes the date and then names another", `
function step(date: Date): void { date.setDate(4); date = new Date(date); log(date.getTime()); }
while(day < end) { step(day); }`},
		{"it changes the date by another name", `
function step(date: Date): void { const next = date; next.setDate(4); }
while(day < end) { step(day); }`},
		{"it changes the date by another name given later", `
function step(date: Date): void { let next; next = date; next.setDate(4); }
while(day < end) { step(day); }`},
		{"it changes the date by a name it may have", `
function step(date: Date): void { const next = isLate ? date : start; next.setDate(4); }
while(day < end) { step(day); }`},
		{"it changes the date by a name that falls back on it", `
declare const chosen: Date | undefined;
function step(date: Date): void { const next = chosen ?? date; next.setDate(4); }
while(day < end) { step(day); }`},
		{"it changes the date by a name given after a comma", `
function step(date: Date): void { const next = (log(1), date); next.setDate(4); }
while(day < end) { step(day); }`},
		{"it is handed the date in a list", `
function step(dates: Date[]): void { dates[0]?.setDate(4); }
while(day < end) { step([day]); }`},
		{"it asks one that is handed the date inside an object", `
function step(date: Date): void { log(move({ date })); }
function move(given: { date: Date }): number { return given.date.setDate(4); }
while(day < end) { step(day); }`},
		{"it asks one that the library hands the date inside an object", `
function step(date: Date): void { log(move.call(null, { date })); }
function move(given: { date: Date }): number { return given.date.setDate(4); }
while(day < end) { step(day); }`},
		{"it may give its parameter another date before it changes one", `
function step(date: Date): void { if(isLate) { date = new Date(date); } date.setDate(4); }
while(day < end) { step(day); }`},
		{"it changes the date by a default's name", `
function step(date: Date, next = date): void { next.setDate(4); }
while(day < end) { step(day); }`},
		{"it changes the date inside an object", `
function step(date: Date): void { const held = { date }; held.date.setDate(4); }
while(day < end) { step(day); }`},
		{"it hands the date on inside an object", `
function step(date: Date): void { move({ date }); }
function move(given: { date: Date }): void { given.date.setDate(4); }
while(day < end) { step(day); }`},
		{"it hands the date on inside a named field", `
function step(date: Date): void { move({ held: date }); }
function move(given: { held: Date }): void { given.held.setDate(4); }
while(day < end) { step(day); }`},
		{"a function inside it gives the date back", `
function step(date: Date): void { const held = () => date; held().setDate(4); }
while(day < end) { step(day); }`},
		{"it hands the date to a template's function", `
function step(date: Date): void { move` + "`${date}`" + `; }
function move(_texts: TemplateStringsArray, date: Date): void { date.setDate(4); }
while(day < end) { step(day); }`},
		{"it gives the loop's name another date", `
let night = new Date(0);
const step = (from: Date): void => { move(from); };
const move = (from: Date): void => { night = addDays(from, 1); };
while(night < end) { step(night); }`},
		{"it counts up by the loop's name", `
let cursor: any = 0;
const step = (from: any): void => { move(from); };
const move = (from: any): void => { ++cursor; };
while(cursor < 9) { step(cursor); }`},
		{"it changes the date by the loop's name", `
const step = (from: Date): void => { move(from); };
const move = (from: Date): void => { day.setDate(from.getDate() + 1); };
while(day < end) { step(day); }`},
		{"a private method", `
class Walk {
    run(): void { while(day < end) { this.step(day); } }
    private step(date: Date): void { date.setDate(4); }
}`},
		{"a method a subclass can override", `
class Walk {
    run(): void { while(day < end) { this.step(day); } }
    protected step(date: Date): void { log(date.getTime()); }
}`},
		{"a field that can hold another function", `
class Walk {
    run(): void { while(day < end) { this.step(day); } }
    private step = (date: Date): void => { log(date.getTime()); };
}`},
		{"a private getter that gives a function", `
class Walk {
    run(): void { while(day < end) { this.step(day); } }
    private get step(): (date: Date) => boolean { return advance; }
}`},
		{"an object's method, which can be given another", `
const calendar = { step(date: Date): void { log(date.getTime()); } };
while(day < end) { calendar.step(day); }`},
		{"a let, which can be given another function", `
let step = (date: Date): void => { log(date.getTime()); };
step = (date) => { date.setDate(4); };
while(day < end) { step(day); }`},
		{"a const that is given a function by its name", `
const step = advance;
while(day < end) { step(day); }`},
		{"a parameter", `
function run(step: (date: Date) => void): void { while(day < end) { step(day); } }`},
		{"an imported function", `while(day < end) { takeRow(day); }`},
		{"a function that is only declared here", `
declare function move(date: Date): void;
while(day < end) { move(day); }`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if names := inPlaceReported(test, testCase.source); len(names) != 0 {
				test.Errorf("reported %v, want nothing", names)
			}
		})
	}
}

// A loop whose step is forgotten, with only a call left in it that nobody reads. The function is in the same file and
// changes nothing, so the loop is reported.
func TestNoUnmodifiedLoopConditionReadsAFunctionThatDoesNotStep(test *testing.T) {
	test.Parallel()

	for _, testCase := range []struct {
		name   string
		source string
	}{
		{"it reads the date", `
function printHours(date: Date): void { log(date.getHours()); }
while(day < end) { printHours(day); }`},
		{"it is written after the loop", `
while(day < end) { printHours(day); }
export function printHours(date: Date): void { log(date.getHours()); }`},
		{"an arrow function prints the date", `
const print = (date: Date) => console.log(date);
while(day < end) { print(day); }`},
		{"an async function is awaited", `
async function print(date: Date): Promise<void> { await pause(); log(date.getHours()); }
async function run(): Promise<void> { while(day < end) { await print(day); } }`},
		{"it hands the date to another that reads it", `
function print(date: Date): void { printHours(date); }
function printHours(date: Date): void { log(date.getHours()); }
while(day < end) { print(day); }`},
		{"it calls itself and reads the date", `
const print = function again(date: Date, times: number): void { if(times > 0) { again(date, times - 1); } };
while(day < end) { print(day, 2); }`},
		{"two that call each other", `
function print(date: Date, times: number): void { if(times > 0) { printAgain(date, times); } }
function printAgain(date: Date, times: number): void { print(date, times - 1); }
while(day < end) { print(day, 2); }`},
		{"it has a value of its own to fall back on", `
function print(date: Date = start): void { log(date.getHours()); }
while(day < end) { print(day); }`},
		{"it says what this is", `
function print(this: void, date: Date, other: Date): void { other.setDate(date.getDate()); }
while(day < end) { print(day, start); }`},
		{"it only gives its parameter another date", `
function skip(date: Date, days: number): void { date = new Date(date.getTime() + days); }
while(day < end) { skip(day, 10); }`},
		{"it only gives its parameter what another answers", `
function skip(date: Date): void { date = addDays(date, 1); log(date.getTime()); }
while(day < end) { skip(day); }`},
		{"it only takes another date for its parameter out of an object", `
declare function following(date: Date): { date: Date };
function skip(date: Date): void { ({ date } = following(date)); }
while(day < end) { skip(day); }`},
		{"it changes the other one", `
function copy(from: Date, to: Date): void { to.setTime(from.getTime()); }
while(day < end) { copy(day, start); }`},
		{"it has two ways to be called", `
function print(): void;
function print(date: Date): void;
function print(date?: Date): void { log(date?.getHours()); }
while(day < end) { print(day); }`},
		{"it puts something else in an object", `
declare const command: { arguments: string[] };
function print(date: Date): void { const hours = date.getHours(); const row = { hours }; log(row, command.arguments); }
while(day < end) { print(day); }`},
		{"a function inside it answers about the date", `
function print(date: Date): void { log(nights.map(() => date.getHours())); }
while(day < end) { print(day); }`},
		{"it puts the date in a list", `
const visits: { date: Date; at: Date }[] = [];
function keep(date: Date): void { visits.push({ date, at: date }); console.log([date]); }
while(day < end) { keep(day); }`},
		{"it compares the date", `
function print(date: Date | undefined): void {
    if(!date) { return; }
    if(date) { log(1); }
    if(isLate && date > start) { log(typeof date, ` + "`${date}`" + `, date ? 1 : 2); }
}
while(day < end) { print(day); }`},
		{"it gives the date back", `
function print(date: Date): Date { log(date.getHours()); return date; }
while(day < end) { print(day); }`},
		{"it gives back what another answers about the date", `
function print(date: Date): string { return format(date); }
function format(date: Date): string { return String(date.getHours()); }
while(day < end) { print(day); }`},
		{"a private method", `
class Walk {
    run(): void { while(day < end) { this.print(day); } }
    private print(date: Date): void { log(date.getHours()); }
}`},
		{"a method with a private name", `
class Walk {
    run(): void { while(day < end) { this.#print(day); } }
    #print(date: Date): void { log(date.getHours()); }
}`},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			if names := inPlaceReported(test, testCase.source); !slices.Equal(names, []string{"day", "end"}) {
				test.Errorf("reported %v, want day and end", names)
			}
		})
	}
}

// A comparison that reads a member is dropped whole, whatever the loop does, as ESLint drops it.
func TestNoUnmodifiedLoopConditionLeavesAMemberReadAlone(test *testing.T) {
	test.Parallel()

	for _, source := range []string{
		`while(box.size < 9) { log(1); }`,
		`while(box.grow()) { log(1); }`,
		`while(day.getTime() < end.getTime()) { log(1); }`,
	} {
		if names := inPlaceReported(test, source); len(names) != 0 {
			test.Errorf("%s reported %v, want nothing", source, names)
		}
	}
}

// Beside `&&` or `||`, only the part that reads a member or calls something is dropped. The other is judged.
func TestNoUnmodifiedLoopConditionJudgesWhatStandsBesideAMemberRead(test *testing.T) {
	test.Parallel()

	for _, source := range []string{
		`while(day < end && box.grow()) { log(1); }`,
		`while(day < end || box.grow()) { log(1); }`,
		`while(box.size < 9 && day < end) { log(1); }`,
		`while(box.size < 9 || day < end) { log(1); }`,
	} {
		if names := inPlaceReported(test, source); !slices.Equal(names, []string{"day", "end"}) {
			test.Errorf("%s reported %v, want day and end", source, names)
		}
	}
}

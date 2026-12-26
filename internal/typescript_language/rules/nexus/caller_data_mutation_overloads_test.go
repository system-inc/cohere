package nexus

import "testing"

// A helper with overloads is judged at its calls as one with a single signature is. The name in a signature is a
// declaration's own and hands the function to nobody. Each quiet row stands beside its twin that's handed a caller's.
func TestAHelperWithOverloadsIsJudgedAtItsCalls(test *testing.T) {
	test.Parallel()

	const add = "function add(lines: string[]): string[]; function add(lines: string[], line: string): string[]; " +
		"function add(lines: string[], line = 'end'): string[] { lines.push(line); return lines; }"
	const mark = "function mark(entry: EntryInterface): string; " +
		"function mark(entry: EntryInterface, status: string): string; " +
		"function mark(entry: EntryInterface, status = 'new'): string { entry.status = status; return status; }"
	const strip = "function strip(entry: EntryInterface): void; " +
		"function strip(entry: EntryInterface, at: number): void; " +
		"function strip(entry: EntryInterface, at = 0): void { entry.position = at; }"
	const read = "interface CursorInterface { text: string; at: number } " +
		"function read(cursor: CursorInterface): string; " +
		"function read(cursor: CursorInterface, count: number): string; " +
		"function read(cursor: CursorInterface, count = 1): string { " +
		"const part = cursor.text.slice(cursor.at, cursor.at + count); cursor.at += count; return part; }"
	const ended = "export function ended(): string[] { return add(add([]), 'b'); }"
	written := []string{"lines.push"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a function, handed a new list", []string{add, ended}, nil},
		{"a function, handed the caller's", []string{
			add, "export function endedBy(lines: string[]): string[] { return add(lines, 'b'); }",
		}, []string{"call add(lines, 'b')"}},
		{"a function that writes a property, handed a copy", []string{
			mark, "export function marked(entry: EntryInterface): string { return mark({ ...entry }); }",
		}, nil},
		{"a function that writes a property, handed the caller's", []string{
			mark, "export function marked(entry: EntryInterface): string { return mark(entry, 'old'); }",
		}, []string{"call mark(entry, 'old')"}},
		{"a cursor the calling function made", []string{
			read, "export function split(text: string): string[] { " +
				"const cursor = { text, at: 0 }; const parts: string[] = []; " +
				"while(cursor.at < text.length) parts.push(read(cursor, 2)); return parts; }",
		}, nil},
		{"a cursor the calling function was handed", []string{
			read, "export function next(cursor: CursorInterface): string { return read(cursor); }",
		}, []string{"call read(cursor)"}},
		{"a function inside another, handed a new list", []string{
			"export function ended(): string[] { " + add + " return add([]); }",
		}, nil},
		{"a function inside another, handed the caller's", []string{
			"export function ended(own: string[]): string[] { " + add + " return add(own); }",
		}, []string{"call add(own)"}},
		{"through a second helper with overloads", []string{
			add, "function shown(lines: string[]): number; function shown(lines: string[], line: string): number; " +
				"function shown(lines: string[], line = ''): number { return add(lines, line).length; }",
			"export function count(lines: string[]): number { return shown([]) + shown(lines); }",
		}, []string{"call shown(lines)"}},
		{"a signature that takes a list its implementation has a new one for, left out", []string{
			"function put(line: string): string[]; function put(line: string, into: string[]): string[]; " +
				"function put(line: string, into: string[] = []): string[] { into.push(line); return into; }",
			"export function made(): string[] { return put('a'); }",
		}, nil},
		{"a signature that takes a list its implementation has a new one for, handed the caller's", []string{
			"function put(line: string): string[]; function put(line: string, into: string[]): string[]; " +
				"function put(line: string, into: string[] = []): string[] { into.push(line); return into; }",
			"export function made(into: string[]): string[] { return put('a', into); }",
		}, []string{"call put('a', into)"}},
		{"run by a method, over a new list", []string{
			strip, "export function stripped(entries: EntryInterface[]): EntryInterface[] { " +
				"const copies = entries.map((entry) => ({ ...entry })); copies.forEach(strip); return copies; }",
		}, nil},
		{"run by a method, over the caller's", []string{
			strip, "export function stripped(entries: EntryInterface[]): EntryInterface[] { " +
				"entries.forEach(strip); return entries; }",
		}, []string{"call entries.forEach(strip)"}},

		{"exported, and it answers", []string{
			"export function add(lines: string[]): string[]; " +
				"export function add(lines: string[], line: string): string[]; " +
				"export function add(lines: string[], line = 'end'): string[] { lines.push(line); return lines; }",
			ended,
		}, written},
		{"exported further down, and it answers", []string{add, ended, "export { add };"}, written},
		{"exported, and it's there for the change", []string{
			strip, "export { strip };", "export function clean(entry: EntryInterface): void { strip({ ...entry }); }",
		}, nil},
		{"exported, there for the change, and called by one that answers", []string{
			strip, "export { strip };",
			"export function clean(entry: EntryInterface): EntryInterface { strip(entry, 1); return entry; }",
		}, []string{"call strip(entry, 1)"}},
		{"handed on", []string{add, ended, "use(add);"}, written},
		{"handed on under another name", []string{add, ended, "export const more = add;"}, written},
		{"handed on in an object", []string{add, ended, "export const tools = { add };"}, written},
		{"named in a type, which hands it to nobody", []string{
			add, ended, "export type AddType = typeof add;",
		}, nil},
	})
}

// A method's overloads are its own too, `private` or `#`. One that others can call or override is judged where it
// writes, unless it's there for the change.
func TestAMethodWithOverloadsIsJudgedAtItsCalls(test *testing.T) {
	test.Parallel()

	// printer is a class whose method, spelled as it's named, has overloads and is handed what is given.
	printer := func(modifier string, name string, given string) string {
		signature := modifier + name + "(lines: string[]"
		return "export class Printer { print(own: string[]): string { return this." + name + "(" + given +
			").join(own.join()); } " + signature + "): string[]; " + signature + ", line: string): string[]; " +
			signature + ", line = 'end'): string[] { lines.push(line); return lines; } }"
	}
	const shelf = "export class Shelf { settle(entry: EntryInterface): void; " +
		"settle(entry: EntryInterface, at: number): void; " +
		"settle(entry: EntryInterface, at = 0): void { entry.position = at; } "
	const tall = "export class Tall extends Shelf { override settle(entry: EntryInterface): void; " +
		"override settle(entry: EntryInterface, at: number): void; " +
		"override settle(entry: EntryInterface, at = 1): void { entry.position = at + 1; } }"
	written := []string{"lines.push"}
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a `private` one, handed a new list", []string{printer("private ", "add", "[], 'a'")}, nil},
		{"a `private` one, handed the caller's", []string{printer("private ", "add", "own")},
			[]string{"call this.add(own)"}},
		{"a `#` one, handed a new list", []string{printer("", "#add", "[], 'a'")}, nil},
		{"a `#` one, handed the caller's", []string{printer("", "#add", "own, 'a'")},
			[]string{"call this.#add(own, 'a')"}},
		{"a `private static` one, handed a new list", []string{
			"export class Printer { static print(): string[] { return Printer.add([]); } " +
				"private static add(lines: string[]): string[]; " +
				"private static add(lines: string[], line: string): string[]; " +
				"private static add(lines: string[], line = 'end'): string[] { lines.push(line); return lines; } }",
		}, nil},
		{"a `private` one that's handed on", []string{
			"export class Printer { private add(lines: string[]): string[]; " +
				"private add(lines: string[], line: string): string[]; " +
				"private add(lines: string[], line = 'end'): string[] { lines.push(line); return lines; } " +
				"listen(): void { use(this.add); } }",
		}, written},
		{"one that others can call, and it answers", []string{printer("", "add", "[]")}, written},
		{"a `protected` one, which a subclass can call", []string{printer("protected ", "add", "[]")}, written},
		{"one a subclass overrides, there for the change, handed a copy", []string{
			shelf + "clean(entry: EntryInterface): EntryInterface { " +
				"const own = { ...entry }; this.settle(own); return own; } }",
			tall,
		}, nil},
		{"one a subclass overrides, there for the change, handed the caller's", []string{
			shelf + "clean(entry: EntryInterface): EntryInterface { this.settle(entry); return entry; } }", tall,
		}, []string{"call this.settle(entry)"}},
		{"one a subclass overrides, and both answer", []string{
			printer("protected ", "add", "[]"),
			"export class Late extends Printer { protected override add(lines: string[]): string[]; " +
				"protected override add(lines: string[], line: string): string[]; " +
				"protected override add(lines: string[], line = 'late'): string[] { lines.unshift(line); return lines; } }",
		}, []string{"lines.push", "lines.unshift"}},
	})
}

// A constructor's overloads have no name to be handed on by. An interface that adds to its class has the class's.
func TestAConstructorWithOverloadsIsJudgedAtEachNew(test *testing.T) {
	test.Parallel()

	const queue = "class Queue { size: number; constructor(jobs: string[]); constructor(jobs: string[], at: number); " +
		"constructor(jobs: string[], at = 0) { jobs.sort(); this.size = jobs.length - at; } }"
	const sizeOf = "export function sizeOf(jobs: string[]): number { return new Queue(jobs, 1).size; }"
	const sizeOfCopy = "export function sizeOfCopy(jobs: string[]): number { return new Queue([...jobs]).size; }"
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"handed a new list", []string{queue, sizeOfCopy}, nil},
		{"handed the caller's", []string{queue, sizeOf, sizeOfCopy}, []string{"call new Queue(jobs, 1)"}},
		{"of an exported class", []string{"export " + queue, sizeOfCopy}, []string{"jobs.sort"}},
		{"of a class that is handed on", []string{queue, sizeOfCopy, "use(Queue);"}, []string{"jobs.sort"}},
		{"of a class an interface adds to, handed a new list", []string{
			"interface Queue { note?: string }", queue, sizeOfCopy,
		}, nil},
		{"of a class an interface adds to, handed the caller's", []string{
			"interface Queue { note?: string }", queue, sizeOf,
		}, []string{"call new Queue(jobs, 1)"}},
	})
}

// What stands in a signature alone isn't read: the implementation says what the function does and what it's handed.
func TestTheImplementationSpeaksForItsOverloads(test *testing.T) {
	test.Parallel()

	const answer = "export function add(lines: string[], line: string): string[]; "
	callerDataMutationRunRows(test, []callerDataMutationRow{
		{"a signature that gives nothing back, over an implementation that answers", []string{
			"export function add(lines: string[]): void; " + answer +
				"export function add(lines: string[], line = 'end'): string[] { lines.push(line); return lines; }",
		}, []string{"lines.push"}},
		{"an implementation marked, and its signatures not", []string{
			"export function add(lines: string[]): string[]; " + answer +
				"export function add(lines: MutatedType<string[]>, line = 'end'): string[] { lines.push(line); return lines; }",
		}, nil},
		{"a signature marked, and its implementation not", []string{
			"export function add(lines: MutatedType<string[]>): string[]; " + answer +
				"export function add(lines: string[], line = 'end'): string[] { lines.push(line); return lines; }",
		}, []string{"lines.push"}},
	})
}

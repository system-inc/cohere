package typescript

import (
	"strings"
	"testing"
)

// TestNoUnsafeReturnTakesACheckedList: `Array.isArray` makes an `any[]` of an `unknown`, and returning that as an
// `unknown[]` is safe however the function and the list are written (#emes4g6). Each row is run twice. With `unknown`
// in the place of % it's quiet, and with `string` it's reported, since nobody has checked what is in the list.
func TestNoUnsafeReturnTakesACheckedList(test *testing.T) {
	test.Parallel()
	const statement = "return data;"
	const list = "Array.isArray(given) ? given : []"
	const body = "{ const data = given; if (!Array.isArray(data)) throw new Error('no list'); " + statement + " }"
	const callback = "{ if (!Array.isArray(data)) throw new Error('no list'); " + statement + " }"
	for name, row := range map[string]struct{ source, reported string }{
		"a function":                         {"function load(): %[] " + body, statement},
		"an async function":                  {"async function load(): Promise<%[]> " + body, statement},
		"an async arrow":                     {"const load = async (): Promise<%[]> => " + list + ";", list},
		"an async arrow in a typed variable": {"const load: () => Promise<%[]> = async () => " + list + ";", list},
		"an async arrow handed over": {
			"declare function want(make: () => Promise<%[]>): void; want(async () => " + list + ");", list,
		},
		"an async arrow handed over where nothing will do too": {
			"declare function want(make: () => void | Promise<%[]>): void; want(async () => " + list + ");", list,
		},
		"an arrow in a property": {
			"const store: { load: () => %[] } = { load: () => " + list + " };", list,
		},
		"an object's method":        {"const store: { load(): %[] } = { load() " + body + " };", statement},
		"an async function in one":  {"const load = async function (): Promise<%[]> " + body + ";", statement},
		"a class's async method":    {"class Store { async load(): Promise<%[]> " + body + " }", statement},
		"a getter":                  {"class Store { get all(): %[] " + body + " }", statement},
		"a generator, at its end":   {"function* load(): Generator<number, %[]> " + body, statement},
		"an async generator's end":  {"async function* load(): AsyncGenerator<number, %[]> " + body, statement},
		"a list or null":            {"function load(): %[] | null " + body, statement},
		"a list or null, async":     {"async function load(): Promise<%[] | null> " + body, statement},
		"a list or a promise of it": {"function load(): %[] | PromiseLike<%[]> " + body, statement},
		"a list to read, async":     {"async function load(): Promise<readonly %[]> " + body, statement},
		"a function called at once": {"const all: %[] = (() => " + list + ")();", list},
		"an arrow that says it, handed to then": {
			"const all = reply.json().then((data: unknown): %[] => " + callback + ");", statement,
		},
		"an async arrow that says it, handed to then": {
			"const all = reply.json().then(async (data: unknown): Promise<%[]> => " + callback + ");", statement,
		},
		"an arrow that says it, where any list is promised": {
			"function load(): Promise<any[]> { return reply.json().then((data: unknown): %[] => " + callback + "); }",
			statement,
		},
		"an arrow that says it, where its place would take null": {
			"declare function want(make: () => %[] | null): void; want((): %[] => " + list + ");", list,
		},
	} {
		runUnsafeReturnPromiseRows(test, map[string]unsafeReturnPromiseRow{
			name: {"declare const given: unknown;\n" + strings.ReplaceAll(row.source, "%", "unknown"), nil},
			name + ", of a type nobody checked": {
				"declare const given: unknown;\n" + strings.ReplaceAll(row.source, "%", "string"),
				[]string{row.reported},
			},
		})
	}
}

// TestNoUnsafeReturnLeavesOnlyWhatIsTakenAsUnknown: an `any` of each kind is quiet where `unknown` itself is wanted,
// by whatever road, and reported where nobody has said it (#emes4g6).
func TestNoUnsafeReturnLeavesOnlyWhatIsTakenAsUnknown(test *testing.T) {
	test.Parallel()
	const loose = "declare const loose: any[]; "
	runUnsafeReturnPromiseRows(test, map[string]unsafeReturnPromiseRow{
		"a list where the place wants unknown": {loose + "const load: () => unknown = () => loose;", nil},
		"a list where the place wants a promise of unknown": {
			loose + "const load: () => Promise<unknown> = async () => loose;", nil,
		},
		"an any in a property that wants unknown": {
			"const store: { load: (event: any) => unknown } = { load: (event) => event.name };", nil,
		},
		"an any where the place wants a promise of unknown": {
			"const load: (event: any) => Promise<unknown> = async (event) => event.name;", nil,
		},
		"a promise of any where the place wants one of unknown": {
			"const load: () => Promise<unknown> = async () => reply.json();", nil,
		},

		"a list with nothing said of it": {loose + "function load() { return loose; }", []string{"return loose;"}},
		"a list with nothing said of it, handed to then": {
			"const all = reply.json().then((data: unknown) => Array.isArray(data) ? data : []);",
			[]string{"Array.isArray(data) ? data : []"},
		},
		"a list where the place wants any": {
			loose + "declare function on(run: () => any): void; on(() => loose);", []string{"loose"},
		},
		"an any in a property that wants any": {
			"const store: { load: (event: any) => any } = { load: (event) => event.name };", []string{"event.name"},
		},
		"an any where a list of unknown is wanted": {
			"function load(event: { all: any }): unknown[] { return event.all; }", []string{"return event.all;"},
		},
		"an any where a promise of a list of unknown is wanted": {
			"async function load(event: { all: any }): Promise<unknown[]> { return event.all; }",
			[]string{"return event.all;"},
		},
		"a promise of any where a list of unknown is wanted": {
			"async function load(): Promise<unknown[]> { return reply.json(); }", []string{"return reply.json();"},
		},
		"a list now, where only the promised one is unknown": {
			loose + "function load(): string[] | PromiseLike<unknown[]> { return loose; }", []string{"return loose;"},
		},

		"an any in a body that says unknown, under overloads": {
			"declare const given: any; function load(name: string): string; function load(id: number): number; " +
				"function load(_: unknown): unknown { return given; }", []string{"return given;"},
		},
		"a promise of any in a body that says unknown, under overloads": {
			"function load(name: string): Promise<string>; function load(id: number): Promise<number>; " +
				"function load(_: unknown): Promise<unknown> { return reply.json(); }",
			[]string{"return reply.json();"},
		},
		"a body that says unknown, under a function's overloads": {
			loose + "function load(name: string): string[]; function load(id: number): number[]; " +
				"function load(_: unknown): unknown[] { return loose; }", []string{"return loose;"},
		},
		"a body that says unknown, under a method's overloads": {
			loose + "class Store { load(name: string): string[]; load(id: number): number[]; " +
				"load(_: unknown): unknown[] { return loose; } }", []string{"return loose;"},
		},
	})
}

package typescript

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unsafeReturnPromiseDeclarations is what the programs below read and hand functions to.
const unsafeReturnPromiseDeclarations = `interface Person { name: string }
interface Reply { json(): Promise<any>; text(): Promise<string> }
declare const reply: Reply;
declare function get(url: string): Promise<Reply>;
declare function parse(value: unknown): Person;
declare function run(job: () => Promise<Person>): void;
declare function query<Data>(options: { load: () => Promise<Data> }): Data;
interface Repository { load(url: string): Promise<Person>; readonly read: (url: string) => Promise<Person> }
`

// unsafeReturnPromiseRow is a program and the text of each finding the rule makes of it, in order.
type unsafeReturnPromiseRow struct {
	source   string
	reported []string
}

func runUnsafeReturnPromiseRows(test *testing.T, rows map[string]unsafeReturnPromiseRow) {
	test.Helper()
	for name, row := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := unsafeReturnPromiseDeclarations + row.source
			result := rule_testing.RunTyped(test, NoUnsafeReturn, "file.ts", source)
			text := rule_testing.FixtureText(source)
			var reported []string
			for _, diagnostic := range result.Diagnostics {
				reported = append(reported, text[diagnostic.Range.Pos():diagnostic.Range.End()])
				said := diagnostic.Message.Description
				saysWhatToDo := strings.Contains(said, "TypeScript can't say what it resolves to")
				if saysWhatToDo != strings.Contains(said, "`Promise<any>`") {
					test.Errorf("a promise's finding says what to do about it, and no other: %s", said)
				}
				if strings.Contains(said, "async") {
					test.Errorf("the finding names async, which only moves the loss: %s", said)
				}
			}
			if got, want := strings.Join(reported, "\n"), strings.Join(row.reported, "\n"); got != want {
				test.Errorf("reported\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// TestNoUnsafeReturnReadsAPromiseWithoutAsync: a `Promise<any>` returned where a type is promised is reported in a
// function that isn't async, as it is in one that is (#yc7pnyb). The promise is the function's own annotation or the
// type wanted where it is handed over, and each quiet row differs from a loud one in what is promised or returned.
func TestNoUnsafeReturnReadsAPromiseWithoutAsync(test *testing.T) {
	test.Parallel()
	statement := []string{"return reply.json();"}
	arrow := []string{"reply.json()"}
	runUnsafeReturnPromiseRows(test, map[string]unsafeReturnPromiseRow{
		"a function": {`function load(): Promise<Person> { return reply.json(); }`, statement},
		"an async function, which says the same": {
			`async function load(): Promise<Person> { return reply.json(); }`, statement,
		},
		"an arrow": {`const load = (): Promise<Person> => reply.json();`, arrow},
		"a method": {`class Store { load(): Promise<Person> { return reply.json(); } }`, statement},
		"a getter": {`class Store { get first(): Promise<Person> { return reply.json(); } }`, statement},
		"whatever type is asked for": {
			`function load<Data>(): Promise<Data> { return reply.json(); }`, statement,
		},
		"a PromiseLike": {
			`function load(value: PromiseLike<any>): PromiseLike<Person> { return value; }`,
			[]string{"return value;"},
		},
		"a promise or the value itself": {
			`function load(late: boolean): Promise<Person> | Person { return late ? reply.json() : parse(1); }`,
			[]string{"return late ? reply.json() : parse(1);"},
		},
		"two signatures, a type promised by each": {`function load(url: string): Promise<Person>;
function load(id: number): Promise<Person[]>;
function load(_: unknown): Promise<Person | Person[]> { return reply.json(); }`, statement},
		"handed to a function":           {`run(() => reply.json());`, arrow},
		"handed over in a property":      {`query<Person>({ load: () => reply.json() });`, arrow},
		"kept in a variable with a type": {`const load: () => Promise<Person> = () => reply.json();`, arrow},
		"kept in a field with a type": {
			`class Store { load: () => Promise<Person> = () => reply.json(); }`, arrow,
		},
		"returned where a function is promised": {
			`function make(): () => Promise<Person> { return () => reply.json(); }`, arrow,
		},
		"an object's method and property": {
			`const people: Repository = { load() { return reply.json(); }, read: () => reply.json() };`,
			[]string{"return reply.json();", "reply.json()"},
		},
		"an answer promised, or nothing": {`declare function ask(done: () => void | Promise<boolean | void>): void;
ask(() => reply.json());`, arrow},

		"nothing promised": {`function load() { return reply.json(); }`, nil},
		"nothing promised by an object": {
			`const store = { load: () => reply.json(), read() { return reply.json(); } };`, nil,
		},
		"nothing promised by a getter":   {`class Store { get first() { return reply.json(); } }`, nil},
		"a promise of any":               {`function load(): Promise<any> { return reply.json(); }`, nil},
		"a promise of unknown":           {`function load(): Promise<unknown> { return reply.json(); }`, nil},
		"a type inferred from the reply": {`const data = query({ load: () => reply.json() });`, nil},
		"two signatures, unknown promised by one": {`function load(url: string): Promise<Person>;
function load(id: number): Promise<unknown>;
function load(_: unknown): Promise<unknown> { return reply.json(); }`, nil},
		"a promise of nothing": {`declare function wait(done: () => Promise<void>): void;
wait(() => reply.json());`, nil},
		"a promise of nothing, or nothing": {`declare function on(done: () => void | Promise<void | undefined>): void;
on(() => reply.json());`, nil},
		"an object that isn't a promise": {`function load(): object { return reply.json(); }`, nil},
		"a function that takes any function": {`declare function register(callback: (...values: any[]) => any): void;
register((): Promise<Person> => reply.json());`, nil},

		"unknown returned as it is": {
			`function load(value: Promise<unknown>): Promise<unknown> { return value; }`, nil,
		},
		"checked before it's returned": {
			`function load(): Promise<Person> { return reply.json().then((value) => parse(value)); }`, nil,
		},
		"checked by a function given by name": {
			`function load(): Promise<Person> { return reply.json().then(parse); }`, nil,
		},
		"checked by the check it was given": {
			`function load<Body>(decode: (value: unknown) => Body): Promise<Body> { return reply.json().then(decode); }`,
			nil,
		},
		"checked by the check its class was made with": {`class Client<Body> {
	constructor(private readonly decode: (value: unknown) => Body) {}
	load(): Promise<Body> { return reply.json().then((value) => this.decode(value)); }
}`, nil},
		"requests shared by their key, in a map for each kind of result": {`function onceFor<Result>() {
	const running = new Map<string, Promise<Result>>();
	return function(key: string, load: () => Promise<Result>): Promise<Result> {
		const known = running.get(key);
		if (known) return known;
		const loading = load().finally(() => running.delete(key));
		running.set(key, loading);
		return loading;
	};
}`, nil},
		"requests shared by their key, in one map for all": {`const running = new Map<string, Promise<any>>();
function once<Result>(key: string, load: () => Promise<Result>): Promise<Result> {
	const known = running.get(key);
	if (known) return known;
	return load();
}`, []string{"return known;"}},
		"a typed client's own promise": {`declare const client: { get<Data>(url: string): Promise<Data> };
function load(): Promise<Person> { return client.get<Person>('/person'); }`, nil},
		"a cast the author wrote": {
			`function load(): Promise<Person> { return reply.json() as Promise<Person>; }`, nil,
		},
	})
}

// TestNoUnsafeReturnSaysWhoCanCheck: code that promises a type of its own choosing is told to check the data, and code
// that promises whatever whoever uses it asks for, which it can't check against, to be given the check (#yc7pnyb). A
// function, a class and one that was given a check and doesn't use it are told so in the same words.
func TestNoUnsafeReturnSaysWhoCanCheck(test *testing.T) {
	test.Parallel()
	// chosen is what code is told whose user chooses Body, and promised what it's to return.
	chosen := func(promised string) string {
		return "Unsafe return of a value of type `Promise<any>`. TypeScript can't say what it resolves to, and " +
			"neither can this code, since whoever uses it chooses `Body`. Check it with a " +
			"`decode: (value: unknown) => " + promised + "` that they give you, or promise `unknown`."
	}
	for name, row := range map[string]struct{ source, says string }{
		"a type of its own": {
			`function load(): Promise<Person> { return reply.json(); }`, unsafeReturnOfPromise("Person"),
		},
		"a type of its own, in a function that takes any key": {
			`function load<Key>(key: Key): Promise<Person> { console.log(key); return reply.json(); }`,
			unsafeReturnOfPromise("Person"),
		},
		"a type of its own, in a class that holds any type": {
			`class Client<Body> { load(): Promise<Person> { return reply.json(); } }`, unsafeReturnOfPromise("Person"),
		},
		"a type whose method takes any type": {
			`interface Box { map<Next>(change: (value: string) => Next): Next }
function load(): Promise<Box> { return reply.json(); }`, unsafeReturnOfPromise("Box"),
		},
		"the class itself": {
			`class Client { load(): Promise<this> { return reply.json(); } }`, unsafeReturnOfPromise("this"),
		},

		"the caller's type": {
			`function load<Body>(): Promise<Body> { return reply.json(); }`, chosen("Body"),
		},
		"the type its class was made with": {
			`class Client<Body> { load(): Promise<Body> { return reply.json(); } }`, chosen("Body"),
		},
		"the caller's type, given a check it doesn't use": {
			`function load<Body>(decode: (value: unknown) => Body): Promise<Body> { return reply.json(); }`,
			chosen("Body"),
		},
		"the caller's type, async": {
			`async function load<Body>(): Promise<Body> { return reply.json(); }`, chosen("Body"),
		},
		"the caller's type, unknown unless they say": {
			`function load<Body = unknown>(): Promise<Body> { return reply.json(); }`, chosen("Body"),
		},
		"a list of the caller's type": {
			`function load<Body>(): Promise<Body[]> { return reply.json(); }`, chosen("Body[]"),
		},
		"the caller's type or nothing": {
			`function load<Body>(): Promise<Body | undefined> { return reply.json(); }`, chosen("Body | undefined"),
		},
		"a part of the caller's type": {
			`function load<Body, Name extends keyof Body>(name: Name): Promise<Body[Name]> { return reply.json(); }`,
			chosen("Body[Name]"),
		},
		"the caller's type in an object": {
			`function load<Body>(): Promise<{ data: Body; total: number }> { return reply.json(); }`,
			chosen("{ data: Body; total: number; }"),
		},
		"the caller's type in a named one": {
			`interface Page<Item> { items: Item[] }
function load<Body>(): Promise<Page<Body>> { return reply.json(); }`, chosen("Page<Body>"),
		},
		"the caller's type through an alias": {
			`function load<Body>(): Promise<Partial<Body>> { return reply.json(); }`, chosen("Partial<Body>"),
		},
		"the caller's type, wanted inside": {
			`function load<Body>(): Body { return query<Body>({ load: () => reply.json() }); }`, chosen("Body"),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUnsafeReturn, "file.ts", unsafeReturnPromiseDeclarations+row.source)
			rule_testing.ExpectFindings(test, result, "unsafeReturn")
			if said := result.Diagnostics[0].Message.Description; said != row.says {
				test.Errorf("it says\n%s\nwant\n%s", said, row.says)
			}
		})
	}
}

// TestNoUnsafeReturnSaysOneLossOnce: a chain of callbacks has two functions that could each speak of one loss, and one
// does (#yc7pnyb). A callback that returns `any` itself is reported where it is, so the return that hands on its
// promise is quiet. One that hands on `reply.json()`, or a function given by name, is not reported, so the return is.
func TestNoUnsafeReturnSaysOneLossOnce(test *testing.T) {
	test.Parallel()
	const handsOn = "get(url).then((r) => r.json())"
	const saysIt = "get(url).then((r) => r.json()).then((data) => data.person)"
	// loads is a function that returns chain, whose own finding is itself where said is empty.
	loads := func(chain string, said ...string) unsafeReturnPromiseRow {
		reported := said
		if len(said) == 0 {
			reported = []string{"return " + chain + ";"}
		}
		return unsafeReturnPromiseRow{
			"function load(url: string): Promise<Person> { return " + chain + "; }", reported,
		}
	}
	runUnsafeReturnPromiseRows(test, map[string]unsafeReturnPromiseRow{
		"the callback hands the promise on":     loads(handsOn),
		"the callback hands it on from a block": loads("get(url).then((r) => { return r.json(); })"),
		"a function given by name":              loads("get(url).then((r) => r.text()).then(JSON.parse)"),
		"both annotated":                        loads("get(url).then((r): Promise<Person> => r.json())", "r.json()"),
		"the type given to then":                loads("get(url).then<Person>((r) => r.json())", "r.json()"),

		"the callback says it": loads(saysIt, "data.person"),
		"the callback says it from a block": loads(
			"get(url).then((r) => r.text()).then((text) => { return JSON.parse(text); })", "return JSON.parse(text);"),
		"an async callback says it": loads(
			"get(url).then(async (r) => { const data = await r.json(); return data; })", "return data;"),
		"in parentheses":          loads("("+saysIt+")", "data.person"),
		"with a catch after it":   loads(saysIt+".catch(() => parse(1))", "data.person"),
		"with a finally after it": loads(saysIt+".finally(() => undefined)", "data.person"),
		"by the catch":            loads("get(url).then(parse).catch((error) => error.person)", "error.person"),
		"kept in a constant first": {
			"function load(url: string): Promise<Person> { const person = " + saysIt + "; return person; }",
			[]string{"data.person"},
		},

		"a callback's own chain says it": loads(
			"get(url).then((r) => r.json().then((data) => data.person))", "data.person"),
		"a callback's own chain says it from a block": loads(
			"get(url).then((r) => { return r.json().then((data) => { return data.person; }); })",
			"return data.person;"),
		"a chain inside a callback's own chain says it": loads(
			"get(url).then((r) => r.text().then((next) => get(next).then((s) => s.json().then((data) => data.person))))",
			"data.person"),
		"a callback's own chain hands it on": loads("get(url).then((r) => r.text().then((next) => reply.json()))"),

		// tsc refuses the first, and the rule still has to come back from each.
		"a constant that reads itself": {
			"function load(): Promise<Person> { const own: Promise<any> = own.finally(() => 1); return own; }",
			[]string{"return own;"},
		},
		"a constant that waits for itself": {
			"function load(): Promise<Person> { const own: Promise<any> = reply.text().then(() => own); return own; }",
			[]string{"return own;"},
		},
		"a constant that waits for itself, promised a type": {
			`function load(): Promise<Person> {
	const own: Promise<any> = reply.json().then((_: unknown): Promise<Person> => own);
	return own;
}`, []string{"own"},
		},
		"a catch after the promise is handed on": loads(handsOn + ".catch(() => parse(1))"),
		"a finally whose own any goes nowhere": loads(handsOn+".finally(() => JSON.parse(url))",
			"return "+handsOn+".finally(() => JSON.parse(url));", "JSON.parse(url)"),
		"an any said earlier in the chain, and lost again after it": loads(
			"get(url).then(() => JSON.parse(url)).then((_: unknown) => reply.json())",
			"return get(url).then(() => JSON.parse(url)).then((_: unknown) => reply.json());", "JSON.parse(url)"),
	})
}

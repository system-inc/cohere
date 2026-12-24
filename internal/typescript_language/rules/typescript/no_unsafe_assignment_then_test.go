package typescript

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unsafeThenDeclarations is what the programs below read and hand functions to.
const unsafeThenDeclarations = `interface Person { name: string }
interface Order { id: number }
interface Answer { data: Person; next?: string }
interface Reply { json(): Promise<any>; text(): Promise<string> }
declare const reply: Reply;
declare const maybe: Reply | undefined;
declare const people: Promise<any[]>;
declare const both: Promise<[any, any]>;
declare const fallback: Person;
declare function get(url: string): Promise<Reply>;
declare function show(value: unknown): void;
`

// unsafeThenRow is a program and the text of each finding the rule makes of it, in order.
type unsafeThenRow struct {
	source   string
	reported []string
}

func runUnsafeThenRows(test *testing.T, rows map[string]unsafeThenRow) {
	test.Helper()
	for name, row := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := unsafeThenDeclarations + row.source
			result := rule_testing.RunTyped(test, NoUnsafeAssignment, "file.ts", source)
			text := rule_testing.FixtureText(source)
			var reported []string
			for _, diagnostic := range result.Diagnostics {
				reported = append(reported, text[diagnostic.Range.Pos():diagnostic.Range.End()])
			}
			if got, want := strings.Join(reported, "\n"), strings.Join(row.reported, "\n"); got != want {
				test.Errorf("reported\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// TestNoUnsafeAssignmentReportsATypeWrittenOverWhatAPromiseResolvesTo: the type on the parameter of `.then`'s callback
// is taken on trust where the promise resolves to `any`, as the one on a `const` is, and is reported once (#99wss7f).
func TestNoUnsafeAssignmentReportsATypeWrittenOverWhatAPromiseResolvesTo(test *testing.T) {
	test.Parallel()
	person := []string{"data: Person"}
	runUnsafeThenRows(test, map[string]unsafeThenRow{
		"an arrow":                {`reply.json().then((data: Person) => show(data.name));`, person},
		"a function expression":   {`reply.json().then(function (data: Person) { show(data.name); });`, person},
		"an async callback":       {`reply.json().then(async (data: Person) => show(data.name));`, person},
		"a callback in brackets":  {`reply.json().then(((data: Person) => show(data.name)));`, person},
		"through optional chains": {`maybe?.json().then((data: Person) => show(data.name));`, person},
		"an optional parameter":   {`reply.json().then((data?: Person) => show(data));`, []string{"data?: Person"}},
		"after this": {
			`reply.json().then(function (this: void, data: Person) { show(data.name); });`, person,
		},
		"after a reply": {
			`get('/').then((answer) => answer.json()).then((data: Person) => show(data));`, person,
		},
		"a promise in a constant": {
			`const loading = reply.json(); loading.then((data: Person) => show(data));`, person,
		},
		"a promise of its own kind": {
			`declare class Loading extends Promise<any> {}
declare const loading: Loading;
loading.then((data: Person) => show(data));`, person,
		},
		"a pattern, once": {
			`reply.json().then(({ data, next }: Answer) => show([data.name, next]));`,
			[]string{"{ data, next }: Answer"},
		},
		"a default, once": {`reply.json().then((data: Person = fallback) => show(data.name));`, person},
		"a default that is any, once": {
			`declare const loose: any; reply.json().then((data: Person = loose) => show(data.name));`, person,
		},
		"given back where a type is promised, once": {
			`function load(): Promise<Person> { return reply.json().then((data: Person) => data); }`, person,
		},
		"a list of any": {`people.then((list: Person[]) => show(list));`, []string{"list: Person[]"}},
		"a tuple of any": {
			`both.then(([first, second]: [Person, Order]) => show([first.name, second.id]));`,
			[]string{"[first, second]: [Person, Order]"},
		},
		"two replies together": {
			`Promise.all([reply.json(), reply.json()])
	.then(([first, second]: [Person[], Order[]]) => show([first, second]));`,
			[]string{"[first, second]: [Person[], Order[]]"},
		},
		"unknown inside a list": {`reply.json().then((list: unknown[]) => show(list));`, []string{"list: unknown[]"}},

		"unknown":               {`reply.json().then((data: unknown) => show(data));`, nil},
		"any":                   {`reply.json().then((data: any) => show(data));`, nil},
		"no type":               {`reply.json().then((data) => show(data));`, nil},
		"a list of unknown":     {`people.then((list: unknown[]) => show(list));`, nil},
		"a promise with a type": {`reply.text().then((text: string) => show(text));`, nil},
		"the second argument":   {`reply.json().then(show, (error: Error) => show(error));`, nil},
		"a catch":               {`reply.json().catch((error: Error) => show(error));`, nil},
		"a second parameter": {
			`declare const kept: Promise<any> & { then(use: (data: any, name: string) => void): void };
kept.then((data, name: string) => show(name));`, nil,
		},
		"a then of our own": {
			`declare const kept: { then(use: (data: any) => void): void };
kept.then((data: Person) => show(data));`, nil,
		},
		"a thenable that is no Promise": {
			`declare const late: PromiseLike<any>; late.then((data: Person) => show(data));`, nil,
		},
		"a method by another name": {
			`declare const kept: Promise<any> & { tap(use: (data: any) => void): void };
kept.tap((data: Person) => show(data));`, nil,
		},
		"a stream's chunk": {
			`declare const request: { on(event: string, use: (chunk: any) => void): void };
request.on('data', (chunk: Person) => show(chunk));`, nil,
		},
		"a row of a list": {`declare const rows: any[]; show(rows.map((row: Order) => row.id));`, nil},
		"any inside an object": {
			`declare const held: Promise<{ data: any }>; held.then((answer: Answer) => show(answer));`, nil,
		},
		"a function given by name": {
			`declare function greet(data: Person): void; reply.json().then(greet);`, nil,
		},
		"a function inside the callback": {
			`reply.json().then((data) => (person: Person) => show([data, person]));`, nil,
		},
		"a type on the callback's this": {
			`reply.json().then(function (this: Person) { show(this.name); });`, nil,
		},
		"every argument as a list": {`reply.json().then((...all: any[]) => show(all));`, nil},
	})
}

// TestNoUnsafeAssignmentSaysWhatToDoAboutWhatAPromiseResolvesTo: the finding names the type written and leads to taking
// the data as `unknown`, after the rule's own first sentence for the loss it found.
func TestNoUnsafeAssignmentSaysWhatToDoAboutWhatAPromiseResolvesTo(test *testing.T) {
	test.Parallel()
	const advice = " TypeScript can't check what the promise resolves to, and takes your word that it's `Person`. " +
		"Take it as `unknown` and check it before you use it."
	for name, row := range map[string]struct{ source, identifier, said string }{
		"any": {
			`reply.json().then((data: Person) => show(data));`, "anyAssignment",
			"Unsafe assignment of an `any` value." + advice,
		},
		"a list of any": {
			`people.then((list: Person[]) => show(list));`, "unsafeAssignment",
			"Unsafe assignment of type `any[]` to a variable of type `Person[]`." +
				strings.Replace(advice, "`Person`", "`Person[]`", 1),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUnsafeAssignment, "file.ts", unsafeThenDeclarations+row.source)
			rule_testing.ExpectFindings(test, result, row.identifier)
			for _, diagnostic := range result.Diagnostics {
				if diagnostic.Message.Description != row.said {
					test.Errorf("said\n%s\nwant\n%s", diagnostic.Message.Description, row.said)
				}
			}
		})
	}
}

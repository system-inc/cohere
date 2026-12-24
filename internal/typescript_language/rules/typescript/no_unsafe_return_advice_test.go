package typescript

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// unsafeReturnAdviceDeclarations is what the programs below read, beside unsafeReturnPromiseDeclarations: a typed
// promise, and handlers that lose its type and keep it.
const unsafeReturnAdviceDeclarations = unsafeReturnPromiseDeclarations + `
declare function find(): Promise<Person>;
declare function handleError(error: any): Promise<any>;
declare function fallback(error: unknown): any;
declare function reject(error: unknown): Promise<never>;
declare function stranger(error: unknown): Promise<Person>;
declare function handlerFor(name: string): (error: unknown) => Promise<any>;
declare const log: { readonly fail: (error: unknown) => Promise<any> };
`

// runUnsafeReturnAdvice runs each program and wants the one finding it gets to say what's given, or none for "".
func runUnsafeReturnAdvice(test *testing.T, rows map[string]struct{ source, says string }) {
	test.Helper()
	for name, row := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTyped(test, NoUnsafeReturn, "file.ts", unsafeReturnAdviceDeclarations+row.source)
			if row.says == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "unsafeReturn")
			if said := result.Diagnostics[0].Message.Description; said != row.says {
				test.Errorf("it says\n%s\nwant\n%s", said, row.says)
			}
		})
	}
}

// TestNoUnsafeReturnNamesTheHandlerThatLosesTheType: a rejection handler that returns `any` turns a typed promise into
// one of `any`, so the finding names it, since checking the data would lead nowhere (#yc7pnyb). It's named only where
// the promise had a type before it, and what it's told to declare leaves nothing to report.
func TestNoUnsafeReturnNamesTheHandlerThatLosesTheType(test *testing.T) {
	test.Parallel()
	ordinary := unsafeReturnOfPromise("Person")
	named := func(handler string) string {
		return "Unsafe return of a value of type `Promise<any>`. TypeScript can't say what it resolves to, and " +
			"whoever awaits it is told it's `Person`. The `any` comes from " + handler +
			". Declare what that returns, or `Promise<never>` if it always throws or rejects."
	}
	loads := func(chain string) string { return "function load(): Promise<Person> { return " + chain + "; }" }
	runUnsafeReturnAdvice(test, map[string]struct{ source, says string }{
		"a handler that rejects":      {loads("find().catch(handleError)"), named("`handleError`")},
		"a handler that gives any":    {loads("find().catch(fallback)"), named("`fallback`")},
		"a handler kept in an object": {loads("find().catch(log.fail)"), named("`log.fail`")},
		"a method": {
			`class Store {
	load(): Promise<Person> { return find().catch(this.handleError); }
	private handleError(error: any): Promise<any> { return Promise.reject(error); }
}`, named("`this.handleError`"),
		},
		"a handler made on the spot": {
			loads("find().catch(handlerFor('load'))"), named("the handler given to `catch`"),
		},
		"the second argument of then": {
			loads("find().then((person) => person, handleError)"), named("`handleError`"),
		},
		"the second of two, and nothing for the first": {
			loads("find().then(null, handleError)"), named("`handleError`"),
		},
		"made on the spot, for then": {
			loads("find().then((person) => person, handlerFor('load'))"), named("the handler given to `then`"),
		},
		"in an async function": {
			"async function load(): Promise<Person> { return find().catch(handleError); }", named("`handleError`"),
		},
		"with a finally after it": {
			loads("find().catch(handleError).finally(() => undefined)"), named("`handleError`"),
		},
		"with a handler that keeps the type after it": {
			loads("find().catch(handleError).catch(stranger)"), named("`handleError`"),
		},
		"kept in a constant first": {
			"function load(): Promise<Person> { const person = find().catch(handleError); return person; }",
			named("`handleError`"),
		},
		"where the caller chooses the type": {
			"function load<Body>(find: () => Promise<Body>): Promise<Body> { return find().catch(handleError); }",
			"Unsafe return of a value of type `Promise<any>`. TypeScript can't say what it resolves to, and whoever " +
				"awaits it is told it's `Body`. The `any` comes from `handleError`. Declare what that returns, or " +
				"`Promise<never>` if it always throws or rejects.",
		},

		"data that was unchecked before it":                  {loads("reply.json().catch(handleError)"), ordinary},
		"data that was unchecked before then":                {loads("reply.json().then(null, handleError)"), ordinary},
		"data that the first argument of then lost":          {loads("find().then(fallback, handleError)"), ordinary},
		"a handler written in place that hands a promise on": {loads("find().catch(() => reply.json())"), ordinary},
		"a promise raced against one of any": {
			loads("Promise.race([find(), handleError(1)])"), ordinary,
		},

		"a handler that promises never":         {loads("find().catch(reject)"), ""},
		"a handler that declares what it gives": {loads("find().catch(stranger)"), ""},
		"never, for then":                       {loads("find().then((person) => person, reject)"), ""},
	})
}

// TestNoUnsafeReturnSaysHowToReturnWhatHoldsAny: a check of what's promised as `any[]` gives an `any[]`, which the rule
// reports, so there the finding says to return it as `unknown[]` (#yc7pnyb).
func TestNoUnsafeReturnSaysHowToReturnWhatHoldsAny(test *testing.T) {
	test.Parallel()
	closed := func(promised string, returned string) string {
		return "Unsafe return of a value of type `Promise<any>`. TypeScript can't say what it resolves to, and " +
			"whoever awaits it is told it's `" + promised + "`. Take the data as `unknown`, check it, and return " +
			"it as `" + returned + "`."
	}
	runUnsafeReturnAdvice(test, map[string]struct{ source, says string }{
		"a list of any": {
			"function rows(): Promise<any[]> { return reply.json(); }", closed("any[]", "unknown[]"),
		},
		"a record of any": {
			"function settings(): Promise<Record<string, any>> { return reply.json(); }",
			closed("Record<string, any>", "Record<string, unknown>"),
		},
		"more than one": {
			"function pair(): Promise<[any, any, number]> { return reply.json(); }",
			closed("[any, any, number]", "[unknown, unknown, number]"),
		},
		"a property of any": {
			"function item(): Promise<{ id: any }> { return reply.json(); }",
			closed("{ id: any; }", "{ id: unknown; }"),
		},
		"a property and a word called any": {
			"function item(): Promise<{ any: 'any'; many: string }> { return reply.json(); }",
			unsafeReturnOfPromise(`{ any: "any"; many: string; }`),
		},
		"a list returned as it says": {
			`function toList(data: unknown): unknown[] { if (Array.isArray(data)) return data; throw new Error(); }
function rows(): Promise<any[]> { return reply.json().then(toList); }`, "",
		},
		"a list returned as it says, by a constant": {
			`function rows(): Promise<any[]> {
	return reply.json().then((data: unknown) => {
		if (!Array.isArray(data)) throw new Error();
		const list: unknown[] = data;
		return list;
	});
}`, "",
		},
		"a record returned as it says": {
			`function settings(): Promise<Record<string, any>> {
	return reply.json().then((data: unknown): Record<string, unknown> => ({ data }));
}`, "",
		},
	})
}

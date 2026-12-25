package caught_promise_test

import (
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/caught_promise"
)

// caughtPromiseLibrary is what the rows import: React's hook, another package's of the same name, and a function
// written somewhere else. Node's own `process` is declared the way Node declares it, and what `await using` closes the
// way TypeScript does in a library the rows aren't given. A type that isn't there is `any`, which is reported by
// itself.
const caughtPromiseLibrary = `interface SymbolConstructor { readonly asyncDispose: unique symbol }
interface AsyncDisposable { [Symbol.asyncDispose](): PromiseLike<void> }
declare namespace NodeJS {
	interface Process { exit(code?: number): never; abort(): never; fail(): never }
	interface Domain { exit(): never }
}
declare var domain: NodeJS.Domain;
declare var process: NodeJS.Process;
declare module 'node:process' { export = process }
declare module 'jobs' { export interface Process { exit(): never } export const worker: Process; export function exit(): never }
declare module 'react' {
	export function useCallback<Callback extends Function>(callback: Callback, dependencies: unknown[]): Callback;
	const React: { useCallback: typeof useCallback };
	export default React;
}
declare module 'hooks' {
	export function useCallback<Callback extends Function>(callback: Callback, dependencies: unknown[]): Callback;
	export function useList(): { loadMore: () => Promise<void> };
}
declare module 'elsewhere' { export function sync(): Promise<void> }
`

// caughtPromiseDeclarations is what every row reads. A row hands its function to judge.
const caughtPromiseDeclarations = `import React, { useCallback } from 'react';
import { useCallback as useOther, useList } from 'hooks';
import { sync } from 'elsewhere';
declare function judge(given: unknown): void;
declare function load(): Promise<string>;
declare function save(text: string): Promise<void>;
declare function report(error: unknown): Promise<void>;
declare function show(text: unknown): void;
declare function read(): string;
declare function fail(error: unknown): never;
declare function loose(): any;
declare function open(): AsyncDisposable;
declare const text: string;
declare const ready: boolean;
declare const lines: AsyncIterable<string>;
class URL { constructor(readonly text: string) {} }
async function store(given: string): Promise<void> {
	try { await save(given); } catch (error) { show(error); }
}
async function risky(): Promise<void> { await save('a'); }
`

// caughtPromiseProbe reports what is handed to judge, under the fate of its failures. One that is caught but for what
// the functions it hands on let out is HandedOn.
var caughtPromiseProbe = rule.Rule[rule.NoOptions]{
	Name:             "test-caught-promise",
	NeedsTypeChecker: true,
	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		return rule.Listeners{ast.KindCallExpression: func(node *ast.Node) {
			if !ast.IsIdentifier(node.Expression()) || node.Expression().Text() != "judge" {
				return
			}
			answer, handedOn := caught_promise.FateOf(ruleContext, node.Arguments()[0])
			fate := string(answer)
			if answer == caught_promise.Caught && len(handedOn) > 0 {
				fate = "HandedOn"
			}
			ruleContext.ReportNode(node, rule.Message{Id: fate, Description: fate})
		}}
	},
}

func runCaughtPromiseRows(test *testing.T, want string, rows map[string]string) {
	test.Helper()
	for name, program := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, caughtPromiseProbe, map[string]string{
				"file.ts":      caughtPromiseDeclarations + program,
				"library.d.ts": caughtPromiseLibrary,
			}, "file.ts")
			rule_testing.ExpectFindings(test, result, want)
		})
	}
}

// TestNothingGetsOutOfWhatCatchesItself: each usual way to write a function that catches everything is seen, so the
// rows of what gets out differ from one of these in the one thing that lets it.
func TestNothingGetsOutOfWhatCatchesItself(test *testing.T) {
	test.Parallel()
	runCaughtPromiseRows(test, "Caught", map[string]string{
		"one try":                       `judge(async () => { try { await save(text); } catch (error) { show(error); } });`,
		"one try, no name":              `judge(async () => { try { await save(text); } catch { show('failed'); } });`,
		"a caught one let go":           `judge(async () => { try { void store(text); } catch { show(''); } });`,
		"one try, silent":               `judge(async () => { try { await save(text); } catch {} });`,
		"a function's":                  `judge(async function () { try { await save(text); } catch (error) { show(error); } });`,
		"with a finally":                `judge(async () => { try { await save(text); } catch (error) { show(error); } finally { show(''); } });`,
		"a throw it hears":              `judge(async () => { try { await save(text); throw new Error('a'); } catch (error) { show(error); } });`,
		"plain work before":             `judge(async () => { show('saving'); const now = read(); try { await save(now); } catch { show(now); } });`,
		"an early way out":              `judge(async () => { if (!ready) return; try { await save(text); } catch { show(''); } });`,
		"a file that closes in the try": `judge(async () => { try { await using file = open(); show(file); } catch { show(''); } });`,
		"a wait in the try":             `judge(async () => { try { return await save(text); } catch (error) { show(error); } });`,
		"a loop in the try":             `judge(async () => { try { for await (const line of lines) show(line); } catch { show(''); } });`,
		"a throw in a function of its own": `judge(async () => {
	const stop = () => { throw new Error('a'); };
	try { await save(text); show(stop); } catch { show(''); }
});`,
		"plain parameters":                 `judge(async ({ id, name = 'none' }: { id: string; name?: string }) => { try { await save(id + name); } catch { show(''); } });`,
		"a catch at the end":               `judge(() => save(text).catch((error) => { show(error); }));`,
		"a catch by name":                  `judge(() => save(text).catch(show));`,
		"a catch by one of two":            `declare const tell: (error: unknown) => void; judge(() => save(text).catch(ready ? show : tell));`,
		"a catch from outside":             `declare const given: { onError: (error: unknown) => void }; judge(() => save(text).catch(given.onError));`,
		"a catch, or another":              `declare const given: { onError?: (error: unknown) => void }; judge(() => save(text).catch(given.onError ?? show));`,
		"a catch that ends the program":    `judge(async () => { try { await save(text); } catch (error) { show(error); process.exit(1); } });`,
		"a catch that aborts it":           `judge(async () => { try { await save(text); } catch { process.abort(); } });`,
		"a finally that ends it":           `judge(async () => { try { await save(text); } catch (error) { show(error); } finally { process.exit(); } });`,
		"the program ended after":          `judge(async () => { try { await save(text); } catch (error) { show(error); } process.exit(); });`,
		"a .catch that ends it":            `judge(() => save(text).catch(() => process.exit(1)));`,
		"a .catch that ends it, in braces": `judge(() => save(text).catch((error) => { show(error); process.exit(1); }));`,
		"a .finally that ends it":          `judge(() => save(text).catch(show).finally(() => process.exit()));`,
		"a catch that ends by an import":   `import { exit as leave } from 'node:process'; judge(async () => { try { await save(text); } catch { leave(1); } });`,
		"a handler that says why, short":   `judge(() => save(text).catch(() => undefined /* tried again in a second */));`,
		"one that says why ahead":          `judge(() => save(text).catch(() => /* tried again in a second */ void 0));`,
		"one that says why, and returns":   `judge(() => save(text).catch(() => { return; /* tried again in a second */ }));`,
		"a catch that asks":                `declare const given: { onError?: (error: unknown) => void }; judge(() => save(text).catch((error) => given.onError?.(error)));`,
		"a .finally left out":              `declare const given: { onDone?: () => void }; judge(() => save(text).catch(show).finally(given.onDone));`,
		"a catch and a finally":            `judge(() => save(text).catch(show).finally(() => show('')));`,
		"a catch after a then":             `judge(() => load().then((loaded) => save(loaded)).catch(show));`,
		"a catch that is caught":           `judge(() => save(text).catch(() => store('failed')));`,
		"a catch that is async":            `judge(() => save(text).catch(async (error) => { try { await report(error); } catch { show(''); } }));`,
		"a call of one":                    `judge(() => store(text));`,
		"a call of one, waited":            `judge(async () => await store(text));`,
		"a call in braces":                 `judge(async () => { await store(text); });`,
		"given back in braces":             `judge(() => { return store(text); });`,
		"by name":                          `judge(store);`,
		"a constant by name":               `const tick = async () => { try { await save(text); } catch { show(''); } }; judge(tick);`,
		"a variable never written again": `let tick = async () => { try { await save(text); } catch { show(''); } };
judge(tick);`,
		"useCallback":                                  `const tick = useCallback(async () => { try { await save(text); } catch { show(''); } }, []); judge(tick);`,
		"React.useCallback":                            `const tick = React.useCallback(async () => { try { await save(text); } catch { show(''); } }, []); judge(() => tick());`,
		"useCallback in place":                         `judge(useCallback(async () => { try { await save(text); } catch { show(''); } }, []));`,
		"a caught wait in a catch":                     `judge(async () => { try { await save(text); } catch { await store('failed'); } });`,
		"plain work after":                             `judge(async () => { try { await save(text); } catch { show(''); } show('done'); });`,
		"a caught wait after":                          `judge(async () => { try { await save(text); } catch { show(''); } await store('done'); });`,
		"an empty handler that says why":               `judge(() => save(text).catch(() => { /* tried again in a second */ }));`,
		"a handler that gives nothing of what it does": `judge(() => save(text).catch((error) => void show(error)));`,
		"a handler that gives something":               `judge(() => save(text).catch(() => 'failed'));`,
		"a null that says why":                         `judge(async () => { await save(text).catch(() => null /* tried again in a second */); });`,
		"a null read in a catch":                       `judge(async () => { try { await save(text); } catch { const old = await load().catch(() => null); show(old); } });`,
		"a null read after the try":                    `judge(async () => { try { await save(text); } catch { show(''); } show(await load().catch(() => null)); });`,
		"a null given back in a catch":                 `judge(async () => { try { await save(text); } catch { return load().catch(() => null); } });`,
		"an empty .finally":                            `judge(() => save(text).catch(show).finally(() => {}));`,
		"a caught wait in a finally": `judge(async () => {
	try { await save(text); } catch { show(''); } finally { await save('').catch(show); }
});`,
		"one that starts itself over": `async function poll(): Promise<void> {
	try { await save(text); } catch { await poll(); }
}
judge(poll);`,
	})
}

// TestAnEmptyCatchAtTheEndIsUnheard: a function that would be caught, but for a `.catch` at its end that holds nothing,
// however that is written and wherever the end is found.
func TestAnEmptyCatchAtTheEndIsUnheard(test *testing.T) {
	test.Parallel()
	runCaughtPromiseRows(test, "Unheard", map[string]string{
		"a short function":         `judge(() => save(text).catch(() => {}));`,
		"a function":               `judge(() => save(text).catch(function () {}));`,
		"one that takes it":        `judge(() => save(text).catch((error) => {}));`,
		"one of ours":              `const ignore = () => {}; judge(() => save(text).catch(ignore));`,
		"waited for":               `judge(async () => { await save(text).catch(() => {}); });`,
		"before a .finally":        `judge(() => save(text).catch(() => {}).finally(() => show('')));`,
		"undefined":                `judge(() => save(text).catch(() => undefined));`,
		"undefined in brackets":    `judge(() => save(text).catch(() => (undefined)));`,
		"void 0":                   `judge(() => save(text).catch(() => void 0));`,
		"a return":                 `judge(() => save(text).catch(() => { return; }));`,
		"a return of undefined":    `judge(() => save(text).catch(() => { return undefined; }));`,
		"a return of void 0":       `judge(() => save(text).catch(function () { return void 0; }));`,
		"a reason after the call":  "judge(() => save(text).catch(() => {})); // tried again",
		"a reason beside the call": `judge(() => /* tried again */ save(text).catch(() => undefined));`,
		"in a function called":     `const tick = () => save(text).catch(() => {}); judge(() => tick());`,
		"null":                     `judge(() => save(text).catch(() => null));`,
		"null in brackets":         `judge(() => save(text).catch(() => (null)));`,
		"a return of null":         `judge(() => save(text).catch(() => { return null; }));`,
		"null, waited for":         `judge(async () => { await save(text).catch(() => null); });`,
		"null before a .finally":   `judge(async () => { await save(text).catch(() => null).finally(() => show('')); });`,
		"null of what was loaded":  `judge(async () => { await load().catch(() => null); });`,
	})
}

// TestSomethingGetsOutOfTheRest: every way for a failure to get past a `try` or a `.catch` that the design names, and
// what can't be seen in the file.
func TestSomethingGetsOutOfTheRest(test *testing.T) {
	test.Parallel()
	runCaughtPromiseRows(test, "GetsOut", map[string]string{
		"nothing at all":     `judge(async () => {});`,
		"nothing catches":    `judge(async () => { await save(text); });`,
		"a try and no catch": `judge(async () => { try { await save(text); } finally { show(''); } });`,

		// A `catch` that throws again.
		"a catch that throws":         `judge(async () => { try { await save(text); } catch (error) { show(error); throw error; } });`,
		"a catch that may throw":      `judge(async () => { try { await save(text); } catch (error) { if (ready) { throw error; } } });`,
		"a catch that calls to throw": `judge(async () => { try { await save(text); } catch (error) { fail(error); } });`,
		"a finally that throws":       `judge(async () => { try { await save(text); } catch { show(''); } finally { if (ready) throw new Error('a'); } });`,

		// A `catch` or a `finally` that waits for a promise, or gives one back.
		"a catch that waits":                 `judge(async () => { try { await save(text); } catch (error) { await report(error); } });`,
		"a catch that gives one":             `judge(async () => { try { await save(text); } catch (error) { return report(error); } });`,
		"a catch that waits for one of ours": `judge(async () => { try { await save(text); } catch { await risky(); } });`,
		"a finally that waits":               `judge(async () => { try { await save(text); } catch { show(''); } finally { await save(''); } });`,
		"a catch that waits in a loop":       `judge(async () => { try { await save(text); } catch { for await (const line of lines) show(line); } });`,
		"a catch that closes at its end":     `judge(async () => { try { await save(text); } catch { await using file = open(); show(file); } });`,

		// A `.catch` that hands on.
		"a .catch that hands on":            `judge(() => save(text).catch((error) => report(error)));`,
		"a .catch that hands on, in braces": `judge(() => save(text).catch((error) => { return report(error); }));`,
		"a .catch that hands on by name":    `judge(() => save(text).catch(report));`,
		"a .catch that throws":              `judge(() => save(text).catch((error) => { throw error; }));`,
		"a .catch that never comes back":    `judge(() => save(text).catch(fail));`,
		"a .catch of ours that throws":      `function again(error: unknown) { throw error; } judge(() => save(text).catch(again));`,
		"a .catch that is async":            `judge(() => save(text).catch(async (error) => { await report(error); }));`,
		"a .catch with a default":           `judge(() => save(text).catch((error, now = read()) => { show(now); }));`,
		"a .catch of nothing":               `judge(() => save(text).catch(undefined));`,
		"a .catch with empty brackets":      `judge(() => save(text).catch());`,
		"a .catch of whatever":              `judge(() => save(text).catch(loose()));`,
		"a .catch of any":                   `declare const onError: any; judge(() => save(text).catch(onError));`,
		"a .catch that may be left out":     `declare const given: { onError?: (error: unknown) => void }; judge(() => save(text).catch(given.onError));`,
		"a .catch of one or nothing":        `judge(() => save(text).catch(ready ? show : undefined));`,
		"a .catch out of a map":             `declare const handlers: Map<string, (error: unknown) => void>; judge(() => save(text).catch(handlers.get('a')));`,
		"a .finally that throws":            `judge(() => save(text).catch(show).finally(() => fail('')));`,
		"a .catch that calls to throw":      `judge(() => save(text).catch((error) => fail(error)));`,
		"a .catch by the program's end":     `judge(() => save(text).catch(process.exit));`,
		"a finally that calls to throw":     `judge(async () => { try { await save(text); } catch { show(''); } finally { fail(''); } });`,
		"an exit of ours": `declare const program: { exit(code: number): never };
judge(async () => { try { await save(text); } catch { program.exit(1); } });`,
		"a process of ours": `const process = { exit(code: number): never { throw new Error(String(code)); } };
judge(async () => { try { await save(text); } catch { process.exit(1); } });`,
		"a process of a library's":  `import { worker } from 'jobs'; judge(async () => { try { await save(text); } catch { worker.exit(); } });`,
		"another package's exit":    `import { exit } from 'jobs'; judge(async () => { try { await save(text); } catch { exit(); } });`,
		"an exit of Node's domain":  `judge(async () => { try { await save(text); } catch { domain.exit(); } });`,
		"another way out of Node's": `judge(async () => { try { await save(text); } catch { process.fail(); } });`,
		"a Node's exit we add to": `declare global { namespace NodeJS { interface Process { exit(reason: string): never } } }
judge(async () => { try { await save(text); } catch { process.exit('a'); } });`,
		"a .catch of one or null":       `declare const onError: ((error: unknown) => void) | null; judge(() => save(text).catch(onError));`,
		"a .catch waited for, left out": `export function start(onError?: (error: unknown) => void) { judge(async () => { await save(text).catch(onError); }); }`,
		"a .finally that fails":         `judge(() => save(text).catch(show).finally(() => report('')));`,
		"a .finally and no .catch":      `judge(() => save(text).finally(() => show('')));`,
		"a .then after the .catch":      `judge(() => save(text).catch(show).then(() => save('')));`,
		"a .then with two":              `judge(() => load().then((loaded) => save(loaded), show));`,
		"a catch of something else":     `declare const net: { catch(use: (text: string) => void): Promise<void> }; judge(() => net.catch(show));`,

		// Before the `try`.
		"a wait before":           `judge(async () => { const now = await load(); try { await save(now); } catch { show(''); } });`,
		"a parse before":          `judge(async () => { const now = JSON.parse(text); try { await save(now); } catch { show(''); } });`,
		"an address before":       `judge(async () => { const now = new URL(text); try { await save(now.text); } catch { show(''); } });`,
		"a throw before":          `judge(async () => { if (!ready) throw new Error('a'); try { await save(text); } catch { show(''); } });`,
		"a promise before":        `judge(async () => { if (!ready) return save(''); try { await save(text); } catch { show(''); } });`,
		"a parse handed over":     `judge(() => store(JSON.parse(text)));`,
		"a parse before a .catch": `judge(async () => save(JSON.parse(text)).catch(show));`,

		// As the function takes what it is given.
		"a default that calls":        `judge(async (now = read()) => { try { await save(now); } catch { show(''); } });`,
		"a default inside that calls": `judge(async ({ now = read() }: { now?: string }) => { try { await save(now); } catch { show(''); } });`,
		"a default that is tagged":    "judge(async (now = String.raw`a`) => { try { await save(now); } catch { show(''); } });",
		"a default that makes":        `judge(async (now = new URL(text)) => { try { await save(now.text); } catch { show(''); } });`,

		// In and after the `try`.
		"no wait in the try": `judge(async () => { try { return save(text); } catch { show(''); } });`,
		"a wait after":       `judge(async () => { try { await save(text); } catch { show(''); } await save(''); });`,
		"a parse after":      `judge(async () => { try { await save(text); } catch { show(''); } show(JSON.parse(text)); });`,
		"a throw after":      `judge(async () => { try { await save(text); } catch { show(''); } if (ready) throw new Error('a'); });`,
		"a promise after":    `judge(async () => { try { await save(text); } catch { show(''); } return save(''); });`,

		// What `await using` opens outside the `try` closes outside it, and the closing may fail.
		"a file that closes after the try": `judge(async () => { await using file = open(); try { await save(text); } catch { show(file); } });`,

		// A request handled with no try around its work.
		"a caught wait, then work, and no try": `judge(async () => {
	const body = await load().catch(() => null);
	if (body === null) { show('unreadable'); return; }
	await save(body);
	show('done');
});`,

		// An empty `.catch` that isn't all there is to say.
		"an empty .catch, and a parse": `judge(() => save(JSON.parse(text)).catch(() => {}));`,
		"an empty .catch in a catch": `judge(async () => {
	try { await save(text); } catch (error) { show(error); await report(error).catch(() => {}); }
});`,
		"an empty .catch of a call in a catch": `const tell = () => save(text).catch(() => {});
judge(async () => { try { await save(text); } catch (error) { show(error); await tell(); } });`,
		"an empty .catch that is async": `judge(() => save(text).catch(async () => {}));`,
		"a null nobody reads in a catch": `judge(async () => {
	try { await save(text); } catch (error) { show(error); await report(error).catch(() => null); }
});`,
		"a null nobody reads, in brackets": `judge(async () => {
	try { await save(text); } catch (error) { show(error); (await (report(error).catch(() => null))); }
});`,
		"a null dropped by void": `judge(async () => { try { void save(text).catch(() => null); } catch { show(''); } });`,

		// What can't be seen, and what isn't what it looks like.
		"from another file":        `judge(sync);`,
		"a call of another file's": `judge(() => sync());`,
		"a parameter":              `export function start(run: () => Promise<void>) { judge(run); }`,
		"a method":                 `declare const store2: { save(): Promise<void> }; judge(() => store2.save());`,
		"out of a hook's result":   `const { loadMore } = useList(); judge(() => loadMore());`,
		"another useCallback":      `const tick = useOther(async () => { try { await save(text); } catch { show(''); } }, []); judge(tick);`,
		"useCallback of a name":    `const tick = useCallback(sync, []); judge(tick);`,
		"written over":             `let tick = async () => { try { await save(text); } catch { show(''); } }; tick = risky; judge(tick);`,
		"a function written over": `async function tick(): Promise<void> { try { await save(text); } catch { show(''); } }
tick = risky; judge(tick);`,
		"let go in the try":        `judge(async () => { try { void save(text); } catch { show(''); } });`,
		"let go in the catch":      `judge(async () => { try { await save(text); } catch (error) { void report(error); } });`,
		"let go before":            `judge(async () => { void save(''); try { await save(text); } catch { show(''); } });`,
		"a generator":              `judge(async function* () { try { await save(text); } catch { show(''); } });`,
		"a choice of two":          `judge(() => (ready ? store(text) : save(text)));`,
		"a call of one that fails": `judge(() => risky());`,
	})
}

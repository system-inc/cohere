package rules

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// unwaitedCallsAmbient is what the rows import by a package's name: React's hooks, and Node's test runner the way
// @types/node 26 writes it, where one function has two names and the module gives `test` itself.
const unwaitedCallsAmbient = `declare module 'react' {
	export function useEffect(effect: () => void | (() => void), dependencies?: unknown[]): void;
	export function useCallback<Callback extends Function>(callback: Callback, dependencies: unknown[]): Callback;
	export function useRef<Value>(initial: Value): { current: Value };
}
declare module 'node:test' {
	function test(name?: string, fn?: test.TestFn): Promise<void>;
	namespace test {
		export { test };
		export { suite as describe, test as it };
	}
	namespace test {
		function suite(name?: string, fn?: SuiteFn): Promise<void>;
		function skip(name?: string, fn?: TestFn): Promise<void>;
		function beforeEach(fn?: () => void | Promise<void>): void;
		interface TestContext { test: typeof test }
		type TestFn = (context: TestContext) => void | Promise<void>;
		type SuiteFn = () => void | Promise<void>;
	}
	export = test;
}
declare module 'vitest' {
	export function test(name: string, run: () => void | Promise<void>): Promise<void>;
}
declare module 'elsewhere' { export function sync(): Promise<void> }
`

// unwaitedCallsLibrary is a package with places that take a function, beside those of promiseNobodyWaitsForLibrary.
const unwaitedCallsLibrary = promiseNobodyWaitsForLibrary + `
export declare function Panel(given: { children: () => void }): JSX.Element;
export declare function subscribe(run: () => void | Promise<void>): void;
export declare function watch(change: () => void): () => void;
export declare function open(name: string): Promise<{ close(): void }>;
export declare class Watcher { constructor(changed: () => void) }
export declare namespace later { class Promise { constructor(run: () => void) } }
`

// unwaitedCallsDeclarations is what every row reads. refresh, take and store catch everything themselves and have
// nothing to tell. Each of the others lacks one of the two.
const unwaitedCallsDeclarations = `import { useCallback, useEffect, useRef } from 'react';
import { sync } from 'elsewhere';
import {
	button, Component, createServer, emitter, later as laterOn, open, Panel, start, subscribe, watch, Watcher,
} from './library';
declare const ready: boolean;
declare const names: string[];
declare function show(given: unknown): void;
declare function later(run: () => void): void;
declare function load(): Promise<string>;
declare function upload(name: string): Promise<void>;
declare function Dialog(given: { onConfirm: () => void }): JSX.Element;
async function refresh(): Promise<void> {
	try { show(await load()); } catch (error) { show(error); }
}
async function take(given: Promise<string> | string | (() => void)): Promise<void> {
	try { show(given); await load(); } catch (error) { show(error); }
}
async function risky(): Promise<void> { await load(); }
async function send(): Promise<boolean> {
	try { await load(); return true; } catch { return false; }
}
const ignore = () => upload('a').catch(() => {});
`

// runUnwaitedCallsRows holds how many findings no-floating-promises has of each row, run with no options.
func runUnwaitedCallsRows(test *testing.T, want int, rows map[string]string) {
	test.Helper()
	for name, source := range rows {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			contents := unwaitedCallsDeclarations + source
			result := rule_testing.RunTypedFilesGuarded(test, typescript.NoFloatingPromises, map[string]string{
				"file.tsx": contents, "library.d.ts": unwaitedCallsLibrary, "ambient.d.ts": unwaitedCallsAmbient,
			}, "file.tsx", rule.Given[typescript.NoFloatingPromisesOptions]{}, rule_testing.Guards{})
			if len(result.Diagnostics) != want {
				test.Errorf("no-floating-promises reported %q, want %d",
					reportedTexts(result.Diagnostics, rule_testing.FixtureText(contents)), want)
			}
		})
	}
}

// TestACallNobodyCanWaitForIsLeftAlone: a call of a function that catches everything itself and has nothing to tell is
// left alone where `await` can't be written and only a library calls the function around it (#qfr228d).
func TestACallNobodyCanWaitForIsLeftAlone(test *testing.T) {
	test.Parallel()
	runUnwaitedCallsRows(test, 0, map[string]string{
		"in an effect":                  `useEffect(() => { refresh(); }, []);`,
		"in an effect that cleans up":   `useEffect(() => { refresh(); return watch(() => { refresh(); }); }, []);`,
		"in a function's effect":        `useEffect(function () { refresh(); }, []);`,
		"in brackets":                   `useEffect(() => { (refresh()); }, []);`,
		"if ready":                      `useEffect(() => { if (ready) refresh(); }, []);`,
		"for each in turn":              `useEffect(() => { for (const name of names) take(name); }, []);`,
		"in a timer":                    `setInterval(() => { refresh(); }, 20);`,
		"in a listener":                 `emitter.on('paid', () => { refresh(); });`,
		"in an observer":                `new Watcher(() => { refresh(); });`,
		"in a server":                   `createServer((path, reply) => { take(path); reply(''); });`,
		"in an element's handler":       `<button onClick={() => { refresh(); }} />;`,
		"in a property of its options":  `start({ onDone: () => { refresh(); } });`,
		"in a property written to":      `button.onpress = () => { refresh(); };`,
		"in a listener on window":       `window.listen('open', () => { refresh(); });`,
		"in a timer on window":          `window.wait(() => { refresh(); }, 20);`,
		"with a plain argument":         `useEffect(() => { take('a'); }, []);`,
		"with a function handed over":   `useEffect(() => { take(() => { show('a'); }); }, []);`,
		"with a caught promise to take": `useEffect(() => { take(load().catch(() => 'none')); }, []);`,
		"written and called there": `useEffect(() => {
	(async () => { try { await load(); } catch (error) { show(error); } })();
}, []);`,
		"written there, called by name": `useEffect(() => {
	async function begin() { try { await load(); } catch (error) { show(error); } }
	begin();
}, []);`,
		// A race, and no failure: the page says that these are let go.
		"cleaned up before it has begun": `useEffect(() => {
	let stop = () => {};
	async function begin() { try { await load(); stop = watch(() => {}); } catch (error) { show(error); } }
	begin();
	return () => stop();
}, []);`,
		"an older answer after a newer one": `export function useName(id: string, setName: (name: string) => void) {
	useEffect(() => {
		async function read() { try { setName(await load()); } catch (error) { show(error); } }
		read();
	}, [id]);
}`,
	})
}

// TestACallThatMayLoseSomethingIsStillReported: each thing that makes a call harmless missing by itself.
func TestACallThatMayLoseSomethingIsStillReported(test *testing.T) {
	test.Parallel()
	runUnwaitedCallsRows(test, 1, map[string]string{
		// What the call gives.
		"something gets out":          `useEffect(() => { risky(); }, []);`,
		"it has an answer":            `useEffect(() => { send(); }, []);`,
		"an empty .catch in it":       `useEffect(() => { ignore(); }, []);`,
		"from another file":           `useEffect(() => { sync(); }, []);`,
		"a prop":                      `export function Row({ save }: { save: () => Promise<void> }) { useEffect(() => { save(); }, []); }`,
		"a method":                    `declare const store: { save(): Promise<void> }; useEffect(() => { store.save(); }, []);`,
		"a promise made to hand over": `useEffect(() => { take(load()); }, []);`,
		"more said after it":          `useEffect(() => { refresh().then(() => { show('a'); }); }, []);`,
		"a .finally after it":         `useEffect(() => { refresh().finally(() => { show('a'); }); }, []);`,
		"beside a condition":          `useEffect(() => { ready && refresh(); }, []);`,
		"what it opened is left open": `useEffect(() => {
	let opened: Promise<{ close(): void }> | undefined;
	async function begin() { try { await load(); opened = open('a'); } catch (error) { show(error); } }
	begin();
	return () => { void opened?.then((file) => file.close()); };
}, []);`,

		// Where an await can be written.
		"in an async function":  `emitter.on('paid', async () => { refresh(); });`,
		"at the top":            `refresh();`,
		"in a block at the top": `if (ready) { refresh(); }`,

		// Where our own code may need the work done.
		"in a function of ours":         `export function begin() { refresh(); }`,
		"in a constant of ours":         `export const begin = () => { refresh(); };`,
		"handed over by its name":       `const tick = () => { refresh(); }; setInterval(tick, 20);`,
		"in a hook's kept function":     `export const tick = useCallback(() => { refresh(); }, []);`,
		"in a ref":                      `const tick = useRef<() => void>(() => {}); tick.current = () => { refresh(); };`,
		"in a method":                   `class Page extends Component { mounted() { refresh(); } }`,
		"in a class's property":         `class Page extends Component { mounted = () => { refresh(); }; }`,
		"in a method of its options":    `start({ onDone() { refresh(); } });`,
		"in a constructor":              `class Store { constructor() { refresh(); } }`,
		"in a getter":                   `export const store = { get name() { refresh(); return 'a'; } };`,
		"in a static block":             `setInterval(() => { class Store { static { refresh(); } } show(Store); }, 20);`,
		"handed to a function of ours":  `later(() => { refresh(); });`,
		"handed to a component of ours": `<Dialog onConfirm={() => { refresh(); }} />;`,
		"in a new promise":              `export const done = new Promise<void>((resolve) => { refresh(); resolve(); });`,
		"in a new promise, named whole": `export const done = new globalThis.Promise<void>((resolve) => { refresh(); resolve(); });`,
		"in a promise of a library's":   `new laterOn.Promise(() => { refresh(); });`,
		"in what takes anything":        `declare const run: any; run(() => { refresh(); });`,
		"in forEach":                    `names.forEach((name) => { take(name); });`,
		"in some":                       `names.some((name) => { take(name); return true; });`,
		"in map":                        `names.map((name) => { take(name); return name; });`,
		"where a promise is taken too":  `subscribe(() => { refresh(); });`,
		"in brackets in its place":      `setInterval((() => { refresh(); }), 20);`,
		"called where it is written":    `(() => { refresh(); })();`,
		"in what a component shows":     `<Panel>{() => { refresh(); }}</Panel>;`,
		"where there may be another":    `export const press = button.onpress || (() => { refresh(); });`,
	})
}

// TestATestNodeWaitsForIsLeftAlone: Node's runner waits for a test at the top of a file and in the body of a `describe`
// or a `suite`, by whatever name it's imported, and reports its failure.
func TestATestNodeWaitsForIsLeftAlone(test *testing.T) {
	test.Parallel()
	runUnwaitedCallsRows(test, 0, map[string]string{
		"at the top":              `import { test } from 'node:test'; test('a', async () => { await load(); });`,
		"it":                      `import { it } from 'node:test'; it('a', async () => { await load(); });`,
		"describe":                `import { describe } from 'node:test'; describe('a', () => {});`,
		"suite":                   `import { suite } from 'node:test'; suite('a', () => {});`,
		"by another name":         `import { test as check } from 'node:test'; check('a', async () => { await load(); });`,
		"the module's own":        `import check from 'node:test'; check('a', async () => { await load(); });`,
		"out of the whole module": `import * as runner from 'node:test'; runner.it('a', async () => { await load(); });`,
		"in a loop at the top":    `import { test } from 'node:test'; for (const name of names) { test(name, () => {}); }`,
		"in a describe":           `import { describe, it } from 'node:test'; describe('a', () => { it('b', async () => { await load(); }); });`,
		"in a suite":              `import { suite, test } from 'node:test'; suite('a', function () { test('b', () => {}); });`,
		"in one inside another": `import { describe, it } from 'node:test';
describe('a', () => { describe('b', () => { if (ready) { it('c', () => {}); } }); });`,
		"in one that waits first": `import { describe, it } from 'node:test'; describe('a', async () => { await load(); it('b', () => {}); });`,
	})
}

// TestATestNodeMayNotWaitForIsStillReported: Node 22 cancels a test inside another as that one ends, and nothing says
// which Node runs it. Nor is a test run by a function of ours seen to be in the right place.
func TestATestNodeMayNotWaitForIsStillReported(test *testing.T) {
	test.Parallel()
	runUnwaitedCallsRows(test, 1, map[string]string{
		"by the test around it":    `import { test } from 'node:test'; test('a', (context) => { context.test('b', () => {}); });`,
		"imported, in a test":      `import { it, test } from 'node:test'; test('a', () => { it('b', () => {}); });`,
		"a describe in a test":     `import { describe, test } from 'node:test'; test('a', () => { describe('b', () => {}); });`,
		"in a function of ours":    `import { test } from 'node:test'; export function checkAll() { test('a', () => {}); }`,
		"in forEach in a describe": `import { describe, it } from 'node:test'; describe('a', () => { names.forEach((name) => { it(name, () => {}); }); });`,
		"in what runs before each": `import { beforeEach, it } from 'node:test'; beforeEach(() => { it('a', () => {}); });`,
		"in a describe of ours": `import { it } from 'node:test'; declare function describe(name: string, run: () => void): void;
describe('a', () => { it('b', () => {}); });`,
		"another package's":  `import { test } from 'vitest'; test('a', () => {});`,
		"a test of our own":  `declare function test(name: string, run: () => void): Promise<void>; test('a', () => {});`,
		"one that's skipped": `import { test } from 'node:test'; test.skip('a', () => {});`,
	})
}

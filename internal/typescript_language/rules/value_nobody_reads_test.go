package rules

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/core"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// valueNobodyReadsLibrary is a package's types, which say what a call gives back and not what it is for.
const valueNobodyReadsLibrary = `export interface Emitter {
	emit(event: string): boolean;
	on(event: string, listener: (...given: any[]) => void): this;
	once(event: string, listener: (value: string) => void): this;
}
export interface Response { write(text: string): boolean }
export interface Server { listen(port: number, done?: () => void): this; close(): this }
export interface Mock { (): void; mockClear(): this }
export interface EventsByName { opened: [name: string]; closed: [] }
export interface NamedEmitter<Events> {
	on<Name extends keyof Events>(
		name: Name, listener: Events[Name] extends unknown[] ? (...given: Events[Name]) => void : never): this;
}
export interface Lamp { issue(): boolean }
export interface Clock { setTimeout(run: Function): void }
export declare const emitter: Emitter;
export declare const named: NamedEmitter<EventsByName>;
export declare const response: Response;
export declare const server: Server;
export declare const mocks: Mock[];
export declare const lamp: Lamp;
export declare const clock: Clock;
export declare function isEmail(text: string): boolean;
export declare function matches(text: string, pattern: string): boolean;
export declare function track(name: string): boolean;
export declare function existsSync(path: string): boolean;
export declare function timingSafeEqual(first: string, second: string): boolean;
export declare function query<Result>(options: { load: () => Result; done: () => void }): Result;
`

// valueNobodyReadsDeclarations is what every row below reads and hands functions to.
const valueNobodyReadsDeclarations = `/// <reference lib="dom" />
import {
	clock, emitter, existsSync, isEmail, lamp, matches, mocks, named, query, response, server, timingSafeEqual, track,
} from './library';
interface Item { valid: boolean; name: string }
declare const items: Item[];
declare const names: string[];
declare const seen: Set<string>;
declare const waiting: unknown[];
declare const work: Promise<string>;
declare let total: number;
declare let ready: boolean;
declare let kept: unknown;
declare function later(run: () => void): void;
declare function every(run: () => void, wait: number): number;
declare function choose(use: (open: boolean) => void): void;
declare function count(): number;
declare function save(): boolean;
declare function isLate(name: string): boolean;
declare function overdue(name: string): boolean;
declare function find(name: string): { id: number } | undefined;
declare function select(name: string): () => void;
declare function steps(): Generator<number>;
declare function load(): Promise<string>;
declare function upload(name: string): Promise<void>;
declare function measure(name: string): number;
declare const maybe: string[] | undefined;
declare function loose(): any;
declare function hidden(): unknown;
declare function log(text: unknown): void;
declare function read(): string;
`

// valueNobodyReadsMark is a stretch of a row's program that is reported, `later(() => «total»)`.
var valueNobodyReadsMark = regexp.MustCompile(`«([^»]*)»`)

// runValueNobodyReadsRows runs the three rules over each program and wants speaks, the end of a rule's name, to report
// what the program marks, in that order, and the other two nothing.
func runValueNobodyReadsRows(test *testing.T, speaks string, rows map[string]string) {
	test.Helper()
	for name, program := range rows {
		var want []string
		for _, mark := range valueNobodyReadsMark.FindAllStringSubmatch(program, -1) {
			want = append(want, speaks+": "+mark[1])
		}
		runValueNobodyReadsRow(test, name, valueNobodyReadsMark.ReplaceAllString(program, "$1"), want...)
	}
}

func runValueNobodyReadsRow(test *testing.T, name string, source string, want ...string) {
	test.Helper()
	test.Run(name, func(test *testing.T) {
		test.Parallel()
		got := slices.Concat(
			valueNobodyReadsFindings(test, typescript.StrictVoidReturn, source, rule_testing.GuardOnEverywhere),
			valueNobodyReadsFindings(test, typescript.NoConfusingVoidExpression, source, ""),
			valueNobodyReadsFindings(test, core.NoPromiseExecutorReturn, source, ""),
		)
		if !slices.Equal(got, want) {
			test.Errorf("reported\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
	})
}

// valueNobodyReadsFindings is what subject reports of source, each as the rule's name and the text it points at. A rule
// that crashes fails the test here, since the harness doesn't recover, so none passes for quiet. executor is how
// no-promise-executor-return is set beside it, and empty for a rule that doesn't ask. no-misused-promises is off, so
// strict-void-return speaks of promises too: which of the two speaks where is TestOnePlaceHasOneFinding's.
func valueNobodyReadsFindings[Options any](
	test *testing.T,
	subject rule.Rule[Options],
	source string,
	executor rule_testing.GuardSetting,
) []string {
	test.Helper()
	guards := rule_testing.Guards{}
	if executor != "" {
		guards["no-promise-executor-return"] = executor
		guards["@typescript-eslint/no-misused-promises"] = rule_testing.GuardOffHere
	}
	contents := valueNobodyReadsDeclarations + source
	fileName := "file.ts"
	if strings.Contains(source, "/>") {
		fileName = "file.tsx"
	}
	result := rule_testing.RunTypedFilesGuarded(test, subject,
		map[string]string{fileName: contents, "library.d.ts": valueNobodyReadsLibrary}, fileName,
		rule.Given[Options]{}, guards)
	text := rule_testing.FixtureText(contents)
	name := subject.Name[strings.LastIndex(subject.Name, "/")+1:]
	var reported []string
	for _, diagnostic := range result.Diagnostics {
		reported = append(reported, name+": "+text[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	return reported
}

// TestAValueNobodyReadsIsJudgedAsAStatement: a short body where `void` is wanted is quiet where the statement it stands
// for is, and reported where the statement does nothing or the value may be missed (#f3b03hs). Each quiet row stands
// beside a reported one that differs in the one thing that decides.
func TestAValueNobodyReadsIsJudgedAsAStatement(test *testing.T) {
	test.Parallel()
	runValueNobodyReadsRows(test, "strict-void-return", map[string]string{
		// What the body does.
		"a call":                            `later(() => count());`,
		"a property read":                   `items.forEach((item) => «item.valid»);`,
		"a method that changes something":   `items.forEach((item) => names.push(item.name));`,
		"a method that changes nothing":     `names.forEach((name) => «name.trim()»);`,
		"a counter":                         `later(() => total++);`,
		"a sum":                             `later(() => «total + 1»);`,
		"an assignment of a boolean":        `choose((open) => (ready = open));`,
		"an assignment of a promise":        `later(() => (kept = load()));`,
		"an assignment of any":              `later(() => (kept = loose()));`,
		"an assignment where none was yet":  `let first: Promise<string> | undefined; later(() => (first ??= load()));`,
		"a comparison":                      `choose((open) => «ready === open»);`,
		"a call where something holds":      `later(() => ready && count());`,
		"two conditions":                    `items.forEach((item) => «item.valid && total < 5»);`,
		"one call or another":               `later(() => (ready ? count() : names.push('a')));`,
		"a call or nothing done":            `later(() => («ready ? count() : total»));`,
		"nothing done or a call":            `later(() => («ready ? total : count()»));`,
		"an object":                         `items.forEach((item) => («{ ...item, valid: true }»));`,
		"an object that is made":            `names.forEach((name) => «new Date(name)»);`,
		"another function":                  `names.forEach((name) => «() => name.length»);`,
		"a value written out with a return": `later(() => { «return» count(); });`,
		"a deletion":                        `const box: { a?: string } = {}; later(() => delete box.a);`,
		"a call through an assertion":       `later(() => count() as unknown as number);`,
		"a property read through one":       `items.forEach((item) => «item.valid as unknown»);`,

		// What a call gives back.
		"a list of promises":         `later(() => «names.map(upload)»);`,
		"a list of numbers":          `later(() => names.map(measure));`,
		"a list made flat":           `later(() => «names.flatMap((name) => [upload(name)])»);`,
		"a list of numbers, flat":    `later(() => names.flatMap((name) => [measure(name)]));`,
		"a list made from another":   `later(() => «Array.from(seen, upload)»);`,
		"a list of lengths":          `later(() => Array.from(seen, measure));`,
		"a pair with a promise":      `declare function open(): [number, Promise<string>]; later(() => «open()»);`,
		"a pair of numbers":          `declare function open(): [number, number]; later(() => open());`,
		"a list of them, or nothing": `later(() => «maybe?.map(upload)»);`,
		"a promise":                  `later(() => «load()»);`,
		"any":                        `later(() => «loose()»);`,
		"unknown":                    `later(() => «hidden()»);`,
		"whatever type is asked for": `function run<Value>(make: () => Value) { later(() => «make()»); }`,
		"a function nobody calls":    `later(() => «select('a')»);`,
		"what the call was made on":  `mocks.forEach((mock) => mock.mockClear());`,
		"a generator nobody starts":  `later(() => «steps()»);`,
		"an object, or nothing":      `names.forEach((name) => find(name));`,

		// Whether a boolean is an answer.
		"our own question":                    `names.forEach((name) => «isLate(name)»);`,
		"our own, by a name that doesn't ask": `names.forEach((name) => «overdue(name)»);`,
		"our own that says how it went":       `later(() => «save()»);`,
		"a library's emit":                    `later(() => emitter.emit('done'));`,
		"a library's write":                   `names.forEach((name) => response.write(name));`,
		"a library's function":                `names.forEach((name) => track(name));`,
		"a library's question":                `names.forEach((name) => «isEmail(name)»);`,
		"a library's question, by the list":   `names.forEach((name) => «matches(name, 'a')»);`,
		"whether a file is there":             `names.forEach((name) => «existsSync(name)»);`,
		"whether two are the same":            `later(() => «timingSafeEqual('a', 'b')»);`,
		"the browser's confirm":               `later(() => «confirm('Sure?')»);`,
		"the browser's checkValidity":         `later(() => «document.forms[0]!.checkValidity()»);`,
		"the browser's reportValidity":        `later(() => document.forms[0]!.reportValidity());`,
		"a name that only begins like one":    `later(() => lamp.issue());`,
		"the browser's toggle":                `later(() => document.body.classList.toggle('open'));`,
		"the browser's dispatchEvent":         `later(() => document.body.dispatchEvent(new Event('change')));`,
		"the browser's sendBeacon":            `later(() => navigator.sendBeacon('/left'));`,
		"the language's delete":               `names.forEach((name) => seen.delete(name));`,
		"the language's set":                  `later(() => Reflect.set({}, 'a', 1));`,
		"the language's has":                  `names.forEach((name) => «seen.has(name)»);`,
		"the language's test":                 `names.forEach((name) => «/a/u.test(name)»);`,
		"the language's some":                 `names.forEach((name) => «names.some((other) => other === name)»);`,

		// The same, handed over by name or in another place.
		"by name":                       `later(count);`,
		"by name, a boolean":            `later(«save»);`,
		"by name, a promise":            `later(«load»);`,
		"by name, a list of promises":   `const all = () => names.map(upload); later(«all»);`,
		"by name, a list of numbers":    `const all = () => names.map(measure); later(all);`,
		"by name, a function":           `names.forEach(«select»);`,
		"by a call, which has no name":  `declare function make(): () => number; later(«make()»);`,
		"in a variable with a type":     `const run: () => void = () => count();`,
		"in an object with a type":      `const store: { stop: () => void } = { stop: () => seen.delete('a') };`,
		"in an object, a property read": `const store: { stop: () => void } = { stop: () => «total» };`,
		"given back as a function":      `function make(): () => void { return () => seen.delete('a'); }`,
		"in a class whose base says so": `class Panel { open = () => {}; }
class Door extends Panel { open = () => count(); }`,
		"in such a class, a promise": `class Panel { open = () => {}; }
class Door extends Panel { open = () => «load()»; }`,
	})
}

// TestAPlainLossIsStillReported: the shapes of fifteen programs that each lose a plain value a callback gives back,
// written by somebody who knew no design. Every one some rule spoke of still is. Two have no row here: a promise nobody
// keeps is no-floating-promises' to report, and a check that takes `() => unknown` is reported by none.
func TestAPlainLossIsStillReported(test *testing.T) {
	test.Parallel()
	runValueNobodyReadsRows(test, "strict-void-return", map[string]string{
		"forEach for filter": `items.forEach((item) => «item.valid && item.name.length < 5»);`,
		"a comparator's return inside forEach": `names.sort((first, second) => {
	[0, 1].forEach((at) => { if (first[at] !== second[at]) { «return» at; } });
	return 0;
});`,
		"a new object where one was to change": `names.forEach((name) => («{ [name]: total + 1 }»));`,
		"return false to stop a forEach": `names.forEach((name) => {
	if (!isLate(name)) { log(name); «return» false; }
});`,
		"a listener's answer": `emitter.on('before', (item: Item) => «!item.valid»);`,
		"return false to stop a timer": `every(() => {
	if (total === 0) { «return» false; }
	total -= 1;
	«return» true;
}, 20);`,
		"finally for catch": `work.finally(() => «total»);`,
		"a value in place of an answer": `declare function serve(answer: (path: string) => void): void;
serve((path) => {
	if (path === '/') { log(path); return; }
	«return» JSON.stringify(path);
});`,
		"settings given back to a reader": `declare function open(done: (failed: boolean, text: string) => void): void;
open((failed, text) => {
	if (failed) { «return» names; }
	«return» [...names, text];
});`,
		"a new page where one was to change": `const plugin: { before: (item: Item) => void } = {
	before: (item) => («{ ...item, name: 'a' }»),
};`,
		"a handler that makes the handler": `later(() => «select('basic')»);`,
		"a clean-up given back to a timer": `every(() => {
	emitter.on('a', log);
	«return» () => emitter.emit('off');
}, 300);`,
	})
	runValueNobodyReadsRows(test, "no-promise-executor-return", map[string]string{
		"a value in place of resolve": `new Promise((resolve, reject) => {
	if (!ready) { reject(new Error('none')); return; }
	«return read();»
});`,
	})
}

// TestAVoidExpressionIsLeftAloneWhereNobodyReads: a call that gives nothing back may be an arrow's short body where the
// place declares `void`. Where the checker works `void` out from the arrow itself the value goes on somewhere, and it
// is reported.
func TestAVoidExpressionIsLeftAloneWhereNobodyReads(test *testing.T) {
	test.Parallel()
	runValueNobodyReadsRows(test, "no-confusing-void-expression", map[string]string{
		"forEach":                 `names.forEach((name) => log(name));`,
		"map":                     `names.map((name) => «log(name)»);`,
		"filter":                  `names.filter((name) => «log(name)»);`,
		"finally":                 `work.finally(() => log('a'));`,
		"catch":                   `work.catch((failed: unknown) => «log(failed)»);`,
		"then":                    `work.then((text) => «log(text)»);`,
		"a reviver, typed any":    `JSON.parse('{}', (key, value) => «log(value)»);`,
		"a listener":              `emitter.on('closed', () => log('a'));`,
		"a listener by its event": `named.on('closed', () => log('a'));`,
		"a listener in a list of them": `interface Listeners { opened: (name: string) => void; closed: () => void }
declare function on<Name extends keyof Listeners>(name: Name, listener: Listeners[Name]): void;
on('closed', () => log('a'));`,
		"another way to call it": `declare function ask(run: () => void, wait: number): void;
declare function ask(run: () => unknown): void;
ask(() => «log('a')»);`,
		"one way to call it": `declare function ask(run: () => unknown): void;
declare function ask(run: () => void, wait: number): void;
ask(() => log('a'), 1);`,
		"void or a boolean": `declare function ask(run: () => void | boolean): void; ask(() => log('a'));`,
		"void or a promise": `declare function ask(run: () => void | Promise<void>): void; ask(() => log('a'));`,
		"unknown":           `declare function ask(run: () => unknown): void; ask(() => «log('a')»);`,

		"a property that wants void": `query({ load: () => 1, done: () => log('a') });`,
		"a property of any result":   `query({ load: () => «log('a')», done: () => {} });`,
		"given back in an object":    `function make(): { stop: () => void } { return { stop: () => log('a') }; }`,
		"given back, of no type":     `function make() { return { stop: () => «log('a')» }; }`,
		"given back for any result":  `declare function keep<Kept>(make: () => Kept): Kept; keep(() => () => «log('a')»);`,
		"returned for any result":    `declare function keep<Kept>(make: () => Kept): Kept; keep(() => { return () => «log('a')»; });`,
		"returned for a function":    `declare function run(make: () => () => void): void; run(() => { return () => log('a'); });`,
		"an arrow with a type":       `const stop: () => void = () => log('a');`,
		"an arrow with no type":      `const stop = () => «log('a')»;`,
		"where something holds":      `later(() => ready && log('a'));`,
		"in a constant":              `const nothing = «log('a')»;`,
		"written out with a return":  `later(() => { return «log('a')»; });`,

		"the browser's setTimeout":    `setTimeout(() => log('a'), 100);`,
		"the browser's setInterval":   `setInterval(() => log('a'), 100);`,
		"another that takes Function": `declare function defer(run: Function): void; defer(() => «log('a')»);`,
		"a method of the same name":   `clock.setTimeout(() => «log('a')»);`,
		"a setTimeout of our own": `function wait(setTimeout: (run: Function) => void) {
	setTimeout(() => «log('a')»);
}`,
	})
}

// TestAPromisesSetupFunctionForgetsNothing: the language throws away what it gives back, so what counts is whether
// `resolve` is called or handed on. One rule speaks of the place, no-promise-executor-return.
func TestAPromisesSetupFunctionForgetsNothing(test *testing.T) {
	test.Parallel()
	runValueNobodyReadsRows(test, "no-promise-executor-return", map[string]string{
		"the usual wait":            `new Promise((resolve) => setTimeout(resolve, 10));`,
		"a wait that calls it":      `new Promise<void>((resolve) => setTimeout(() => resolve(), 10));`,
		"a wait that only names it": `new Promise((resolve) => «setTimeout(() => resolve, 10)»);`,
		"a server that listens":     `new Promise<void>((resolve) => server.listen(0, resolve));`,
		"kept in a list":            `new Promise((resolve) => waiting.push(resolve));`,
		"kept in an object":         `new Promise((resolve, reject) => waiting.push({ resolve, reject }));`,
		"kept in a list of its own": `new Promise((resolve) => waiting.push([resolve]));`,
		"kept under another name":   `new Promise((resolve) => waiting.push({ done: resolve }));`,
		"kept in a variable":        `new Promise((resolve) => (kept = resolve));`,
		"with its value in place":   `new Promise((resolve) => setTimeout(resolve.bind(undefined, 'a'), 10));`,
		"with it, and dropped":      `new Promise((resolve) => «resolve.bind(undefined, 'a')»);`,
		"asked for its name":        `new Promise((resolve) => «setTimeout(log, resolve.length)»);`,
		"given to a component": `declare global { namespace JSX { interface Element {} interface IntrinsicElements {} } }
declare function Dialog(given: { onDone: (answer: string) => void }): JSX.Element;
declare function show(element: JSX.Element): number;
new Promise<string>((resolve) => show(<Dialog onDone={resolve} />));`,
		"written over":              `new Promise((resolve) => («resolve = read»));`,
		"one of two":                `new Promise((resolve, reject) => setTimeout(ready ? resolve : reject, 10));`,
		"asked about":               `new Promise((resolve) => «read() + typeof resolve»);`,
		"nothing done with it":      `new Promise((resolve) => «read()»);`,
		"nothing taken":             `new Promise(() => «read()»);`,
		"given back":                `new Promise((resolve) => «resolve»);`,
		"only reject handed on":     `new Promise((resolve, reject) => «emitter.once('error', reject)»);`,
		"only reject, on purpose":   `new Promise<never>((_, reject) => setTimeout(() => { reject('late'); }, 10));`,
		"on purpose, and forgotten": `new Promise<never>((_, reject) => «setTimeout(() => {}, 10)»);`,
		"settled at once":           `new Promise((resolve) => resolve(read()));`,
		"settled one way or another": `new Promise((resolve, reject) => (
	ready ? resolve('a') : reject(new Error('b'))));`,
		"an early way out": `new Promise<string>((resolve) => {
	if (ready) return resolve('a');
	emitter.once('a', resolve);
});`,
		"an early way out by reject": `new Promise<string>((resolve, reject) => {
	if (!ready) return reject(new Error('a'));
	resolve('b');
});`,
		"a value on the way out": `new Promise<string>((resolve) => {
	if (ready) «return read();»
	emitter.once('a', resolve);
});`,
	})
}

// TestTwoRulesSpeakOfTwoThings: what is no plain value is reported by every rule that has something to say of it.
func TestTwoRulesSpeakOfTwoThings(test *testing.T) {
	test.Parallel()
	runValueNobodyReadsRow(test, "a promise in a setup function, which may fail",
		`new Promise((resolve) => load().then(resolve));`,
		"strict-void-return: load().then(resolve)", "no-promise-executor-return: load().then(resolve)")
	runValueNobodyReadsRow(test, "an async arrow", `later(async () => log('a'));`,
		"strict-void-return: async ()", "no-confusing-void-expression: log('a')")
	runValueNobodyReadsRow(test, "a resolve that isn't the promise's", `declare function resolve(text: string): void;
new Promise<string>((done) => {
	if (ready) return resolve('a');
	emitter.once('a', done);
});`, "no-confusing-void-expression: resolve('a')", "no-promise-executor-return: return resolve('a');")
}

// TestStrictVoidReturnSpeaksOfASetupFunctionWhereTheOtherRuleDoesNot: one place has one finding only while the rule
// that makes it is on and as severe. Where it is off or only warns, strict-void-return judges the value itself.
func TestStrictVoidReturnSpeaksOfASetupFunctionWhereTheOtherRuleDoesNot(test *testing.T) {
	test.Parallel()
	const forgotten = `new Promise((resolve) => total);`
	for name, row := range map[string]struct {
		setting rule_testing.GuardSetting
		source  string
		want    string
	}{
		"on":                    {rule_testing.GuardOnEverywhere, forgotten, ""},
		"off":                   {rule_testing.GuardOffHere, forgotten, "strict-void-return: total"},
		"a warning":             {rule_testing.GuardWarnsHere, forgotten, "strict-void-return: total"},
		"off, for a statement":  {rule_testing.GuardOffHere, `new Promise((resolve) => setTimeout(resolve, 10));`, ""},
		"on, for a written-out": {rule_testing.GuardOnEverywhere, `new Promise((resolve) => { return total; });`, ""},
		"off, for a written-out": {
			rule_testing.GuardOffHere, `new Promise((resolve) => { return total; });`, "strict-void-return: return",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			got := strings.Join(
				valueNobodyReadsFindings(test, typescript.StrictVoidReturn, row.source, row.setting), "\n")
			if got != row.want {
				test.Errorf("reported %q, want %q", got, row.want)
			}
		})
	}
}

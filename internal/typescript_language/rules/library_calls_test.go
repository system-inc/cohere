package rules

import (
	"cmp"
	"maps"
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// libraryCallsNodeTypes is a few of Node's own types, as its package declares them.
const libraryCallsNodeTypes = `declare module 'node:events' {
	export class EventEmitter {
		on(name: string, listener: (...given: any[]) => void): this;
		off(name: string, listener: (...given: any[]) => void): this;
		removeListener(name: string, listener: (...given: any[]) => void): this;
		listenerCount(name: string, listener?: (...given: any[]) => void): number;
	}
}
declare module 'node:diagnostics_channel' {
	type ChannelListener = (message: unknown, name: string) => void;
	export interface Channel {
		subscribe(onMessage: ChannelListener): void;
		unsubscribe(onMessage: ChannelListener): void;
	}
	export function channel(name: string): Channel;
	export function unsubscribe(name: string, onMessage: ChannelListener): boolean;
}
declare module 'node:fs' {
	export function watchFile(name: string, listener: (now: string, before: string) => void): void;
	export function unwatchFile(name: string, listener?: (now: string, before: string) => void): void;
}
declare module 'node:http' { export function get(url: string, answer: (reply: string) => void): void }
declare module 'node:stream' {
	export class Readable { compose(stream: Readable | ((source: any) => void)): Readable }
}
declare module 'node:worker_threads' {
	export interface MessagePort {
		off(name: string, listener: (value: any) => void): this;
		removeEventListener(name: string, listener: (event: unknown) => void): void;
	}
}
declare namespace NodeJS { interface Process { off(name: string, listener: (...given: any[]) => void): this } }
declare var process: NodeJS.Process;
`

// libraryCallsFiles is a project with the DOM and Node's types, another package with an emitter, one with a doorbell,
// whose type says that nothing is wanted back, and a declaration file of the project's own.
var libraryCallsFiles = map[string]string{
	"tsconfig.json": `{
	"compilerOptions": {
		"strict": true, "target": "ES2022", "lib": ["ES2022", "DOM"], "moduleDetection": "force", "types": ["node"]
	},
	"include": ["*.ts"]
}`,
	"node_modules/@types/node/package.json":   `{ "name": "@types/node", "version": "26.6.12", "types": "index.d.ts" }`,
	"node_modules/@types/node/index.d.ts":     libraryCallsNodeTypes,
	"node_modules/other-emitter/package.json": `{ "name": "other-emitter", "version": "1.0.0", "types": "index.d.ts" }`,
	"node_modules/other-emitter/index.d.ts": `export declare class OtherEmitter {
	off(name: string, listener: () => void): void;
}
`,
	"node_modules/doorbell/package.json": `{ "name": "doorbell", "version": "1.0.0", "types": "index.d.ts" }`,
	"node_modules/doorbell/index.d.ts": `export declare const doorbell: { onpress: (() => void) | null };
`,
	"hub.d.ts": `export declare const hub: { off(name: string, listener: () => void): void };
`,
}

// libraryCallsDeclarations is what the rows below read: two functions that give back a promise, and emitters of the
// project's own.
const libraryCallsDeclarations = `import { channel, unsubscribe } from 'node:diagnostics_channel';
import { EventEmitter } from 'node:events';
import { unwatchFile } from 'node:fs';
import { get } from 'node:http';
import { Readable } from 'node:stream';
import { MessagePort } from 'node:worker_threads';
import { OtherEmitter } from 'other-emitter';
import { hub } from './hub';
declare const ready: boolean;
declare const names: string[];
declare function load(): Promise<string>;
declare function loose(): any;
declare function show(what: unknown): void;
declare function later(run: () => void): void;
declare const save: () => Promise<void>;
declare const button: HTMLButtonElement;
declare const emitter: EventEmitter;
declare const port: MessagePort;
declare const source: Readable;
class Bus extends EventEmitter {}
class Own extends EventEmitter { override off(name: string, listener: () => void): this { listener(); return this; } }
declare const own: Own;
declare class Job { finally(run: () => void): void; delete(run: () => void): void }
async function tidy(): Promise<void> { try { await save(); } catch (error) { show(error); } }
`

// libraryCallsReported is what each rule that speaks of a promise reports, by the text it points at.
type libraryCallsReported struct {
	promises []string
	voids    []string
	floating []string
}

// floatingRuleName is the rule that reports a promise nobody takes.
const floatingRuleName = "@typescript-eslint/no-floating-promises"

// libraryCallsSettings is how no-misused-promises and no-floating-promises are set, each on where it says nothing, and
// the options of each as JSON.
type libraryCallsSettings struct {
	promises        rule_testing.GuardSetting
	promisesOptions string
	floating        rule_testing.GuardSetting
	floatingOptions string
}

// runLibraryCallsRow holds what is reported of source under settings.
func runLibraryCallsRow(
	test *testing.T,
	source string,
	settings libraryCallsSettings,
	want libraryCallsReported,
) {
	test.Helper()
	files := maps.Clone(libraryCallsFiles)
	files["file.ts"] = libraryCallsDeclarations + source
	text := rule_testing.FixtureText(files["file.ts"])
	given := rule.Given[typescript.NoFloatingPromisesOptions]{}
	if settings.floatingOptions != "" {
		decoded, decodeError := typescript.DecodeNoFloatingPromisesOptions([]byte(settings.floatingOptions))
		if decodeError != nil {
			test.Fatal(decodeError)
		}
		given = rule.Configured(decoded)
	}
	givenPromises := rule.Given[typescript.NoMisusedPromisesOptions]{}
	if settings.promisesOptions != "" {
		decoded, decodeError := rule.DecodeOptionsInto[typescript.NoMisusedPromisesOptions]()(
			[]byte(settings.promisesOptions))
		if decodeError != nil {
			test.Fatal(decodeError)
		}
		givenPromises = rule.Configured(decoded)
	}
	guards := rule_testing.Guards{
		"no-promise-executor-return": rule_testing.GuardOffHere,
		promiseRuleName:              cmp.Or(settings.promises, rule_testing.GuardOnEverywhere),
		floatingRuleName:             cmp.Or(settings.floating, rule_testing.GuardOnEverywhere),
	}
	options := rule_testing.GuardOptions{
		promiseRuleName:  rule.Bind(typescript.NoMisusedPromises, givenPromises),
		floatingRuleName: rule.Bind(typescript.NoFloatingPromises, given),
	}
	var promises []string
	var floating []string
	if guards[promiseRuleName] != rule_testing.GuardOffHere {
		promises = reportedTexts(rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.NoMisusedPromises,
			files, "file.ts", givenPromises, guards, options).Diagnostics, text)
	}
	if guards[floatingRuleName] != rule_testing.GuardOffHere {
		floating = reportedTexts(rule_testing.RunTypedFilesGiven(test, typescript.NoFloatingPromises,
			files, "file.ts", given).Diagnostics, text)
	}
	voids := reportedTexts(rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.StrictVoidReturn, files,
		"file.ts", rule.Given[typescript.StrictVoidReturnOptions]{}, guards, options).Diagnostics, text)
	if !slices.Equal(promises, want.promises) {
		test.Errorf("no-misused-promises reported %q, want %q", promises, want.promises)
	}
	if !slices.Equal(voids, want.voids) {
		test.Errorf("strict-void-return reported %q, want %q", voids, want.voids)
	}
	if !slices.Equal(floating, want.floating) {
		test.Errorf("no-floating-promises reported %q, want %q", floating, want.floating)
	}
}

// losslessCalls is calls whose library waits for the function it's handed, or never runs it.
var losslessCalls = map[string]string{
	"finally":                   `await load().finally(async () => { await save(); });`,
	"finally, by name":          `await load().finally(save);`,
	"finally, in brackets":      `await load().finally((async () => { await save(); }));`,
	"finally, and a type given": `await load().finally((): Promise<void> => { return save(); });`,
	"finally, short":            `await load().finally(() => save());`,
	"finally, where there may be none": `declare const loading: Promise<string> | undefined;
await loading?.finally(save);`,
	"finally of several":             `await Promise.all([load(), load()]).finally(save);`,
	"a stream's compose":             `source.compose(save);`,
	"an element's listener":          `button.removeEventListener('click', save);`,
	"an event of any name":           `button.removeEventListener('other', save);`,
	"a method in brackets":           `button['removeEventListener']('click', save);`,
	"window's listener":              `window.removeEventListener('click', save);`,
	"a listener with nothing before": `removeEventListener('click', save);`,
	"a signal's listener":            `new AbortController().signal.removeEventListener('abort', save);`,
	"an emitter's off":               `emitter.off('a', save);`,
	"an emitter's removeListener":    `emitter.removeListener('a', save);`,
	"an emitter's listenerCount":     `emitter.listenerCount('a', save);`,
	"an emitter that may be none":    `declare const maybe: EventEmitter | undefined; maybe?.off('a', save);`,
	"an emitter of ours, extended":   `new Bus().off('a', save);`,
	"off, taken out of its emitter":  `const { off } = emitter; off('a', save);`,
	"process's off":                  `process.off('exit', save);`,
	"a port's off":                   `port.off('message', save);`,
	"a port's listener":              `port.removeEventListener('message', save);`,
	"a channel's unsubscribe":        `channel('a').unsubscribe(save);`,
	"unsubscribe by a name":          `unsubscribe('a', save);`,
	"a file no longer watched":       `unwatchFile('a', save);`,
	"a set":                          `const all = new Set<() => void>(); all.has(save); all.delete(save);`,
	"a map": `const all = new Map<() => void, number>();
all.has(save); all.get(save); all.delete(save);`,
	"a list": `const all: (() => void)[] = [];
all.includes(save); all.indexOf(save); all.lastIndexOf(save);`,
	"either of two that lose none": `declare const either: EventEmitter | MessagePort; either.off('a', save);`,
}

// TestACallThatLosesNoPromiseIsLeftAlone: a function that gives back a promise is reported by nobody where the library
// waits for it or never runs it.
func TestACallThatLosesNoPromiseIsLeftAlone(test *testing.T) {
	test.Parallel()
	for name, source := range losslessCalls {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, source, libraryCallsSettings{}, libraryCallsReported{})
		})
	}
}

// TestACallThatLosesNoPromiseIsLeftAloneByEither: with no-misused-promises off, strict-void-return doesn't take the
// finding over. It sees for itself that no promise is lost.
func TestACallThatLosesNoPromiseIsLeftAloneByEither(test *testing.T) {
	test.Parallel()
	for name, source := range losslessCalls {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, source,
				libraryCallsSettings{promises: rule_testing.GuardOffHere}, libraryCallsReported{})
		})
	}
}

// TestACallThatMayLoseAPromiseIsStillReported: who declares what is called decides, and not its name.
func TestACallThatMayLoseAPromiseIsStillReported(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a listener put on":                         `button.addEventListener('click', save);`,
		"an emitter's on":                           `emitter.on('a', save);`,
		"a channel's subscribe":                     `channel('a').subscribe(save);`,
		"http's get, and not a map's":               `get('a', save);`,
		"a set's add":                               `new Set<() => void>().add(save);`,
		"an off of ours":                            `own.off('a', save);`,
		"a finally of ours":                         `declare const job: Job; job.finally(save);`,
		"a finally of ours, and awaited":            `declare const job: Job; await job.finally(save);`,
		"a delete of ours":                          `declare const job: Job; job.delete(save);`,
		"an off of ours, in a file of declarations": `hub.off('a', save);`,
		"an off of another package":                 `new OtherEmitter().off('a', save);`,
		"either of two, one ours":                   `declare const either: EventEmitter | Own; either.off('a', save);`,
		"either of two, ours first":                 `declare const either: Own | EventEmitter; either.off('a', save);`,
		"either of two, by its bounds": `const all = new Set<() => void>();
all.has(() => {});
type Has = (typeof all)['has'] | ((run: () => void) => boolean);
export function ask<Given extends Has>(pick: () => Given): void { pick()(save); }`,
		"a function half ours": `declare const off: EventEmitter['off'] & ((run: () => void) => string);
off('a', save);`,
		"a type of ours for it": `const off: (name: string, run: () => void) => void = (name, run) => {
	emitter.off(name, run);
};
off('a', save);`,
		"a method of ours named in brackets": `declare const table: { ['off'](run: () => void): void };
table.off(save);`,
		"a method of ours named by a text": `declare const table: { 'off'(run: () => void): void };
table.off(save);`,
		"an overload of ours beside the library's": `declare global {
	interface Set<T> { has(value: T, run: () => void): boolean }
}
new Set<() => void>().has(save);`,
		"a function in an object": `button.removeEventListener('click', { handleEvent: save });`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, source, libraryCallsSettings{},
				libraryCallsReported{promises: []string{"save"}})
		})
	}
}

// TestWhatGoesWrongBesideALosslessCallIsStillReported: the promise `finally` gives is somebody's to take, a promise let
// go inside its function is lost, and it waits for no list and wants no plain value.
func TestWhatGoesWrongBesideALosslessCallIsStillReported(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		want   libraryCallsReported
	}{
		"a finally whose promise nobody takes": {
			`load().finally(save);`, libraryCallsReported{floating: []string{`load().finally(save);`}},
		},
		"a promise let go inside a finally": {
			`await load().finally(() => { save(); });`, libraryCallsReported{floating: []string{`save();`}},
		},
		"a list of promises for a finally": {
			`await load().finally(() => names.map(load));`, libraryCallsReported{voids: []string{"names.map(load)"}},
		},
		"a plain value for a finally": {
			`await load().finally(() => names.length);`, libraryCallsReported{voids: []string{"names.length"}},
		},
		"a plain value for a listener taken away": {
			`button.removeEventListener('click', () => names.length);`,
			libraryCallsReported{voids: []string{"names.length"}},
		},
		"a plain value on a line of its own": {
			`await load().finally(() => { if (ready) { return 5; } return load(); });`,
			libraryCallsReported{voids: []string{"return"}},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runLibraryCallsRow(test, row.source, libraryCallsSettings{}, row.want)
		})
	}
}

// TestAnAnyForACallThatLosesNoPromise: no-unsafe-return asks strict-void-return what it says of the place. That one
// asks who declares what is called, and for a `finally`, what no-floating-promises says. The `any` of a short function
// is strict-void-return's to report. An `async` one it reports by its head, or not at all where no promise is lost, so
// there this rule speaks.
func TestAnAnyForACallThatLosesNoPromise(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		want   []string
	}{
		"a listener taken away":  {`emitter.off('a', () => loose());`, nil},
		"an async one":           {`emitter.off('a', async () => loose());`, []string{"unsafeReturn"}},
		"a finally nobody hears": {`load().catch(show).finally(async () => loose());`, []string{"unsafeReturn"}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := maps.Clone(libraryCallsFiles)
			files["file.ts"] = libraryCallsDeclarations + row.source
			result := rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.NoUnsafeReturn, files, "file.ts",
				rule.Given[rule.NoOptions]{},
				rule_testing.Guards{
					"@typescript-eslint/strict-void-return": rule_testing.GuardOnEverywhere,
					"no-promise-executor-return":            rule_testing.GuardOffHere,
					promiseRuleName:                         rule_testing.GuardOffHere,
					floatingRuleName:                        rule_testing.GuardOnEverywhere,
				},
				rule_testing.GuardOptions{
					"@typescript-eslint/strict-void-return": rule.Bind(
						typescript.StrictVoidReturn, rule.Given[typescript.StrictVoidReturnOptions]{}),
					floatingRuleName: rule.Bind(
						typescript.NoFloatingPromises, rule.Given[typescript.NoFloatingPromisesOptions]{}),
				})
			rule_testing.ExpectFindings(test, result, row.want...)
		})
	}
}

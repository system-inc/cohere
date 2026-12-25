package rules

import (
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
	"github.com/system-inc/cohere/internal/typescript_language/rules/typescript"
)

// promiseNobodyWaitsForLibrary is a package's types, among them places that want nothing back.
const promiseNobodyWaitsForLibrary = `export interface Emitter {
	on(event: string, listener: (...given: any[]) => void): this;
}
export interface Button {
	onpress: (() => void) | null;
	onmessage: ((message: string) => any) | null;
	addEventListener(event: string, listener: (event: string) => void): void;
}
export interface Reply { end(text: string): this; json(): Promise<any> }
export type Handler = (event: string) => void;
export declare class Component { mounted(): void }
export declare function start(options: { onDone?: () => void }): void;
export declare const emitter: Emitter;
export declare const button: Button;
export declare function createServer(answer: (path: string, reply: (text: string) => void) => void): void;
export declare function serve(answer: (path: string, reply: Reply) => void): void;
// Places that hold a function for whoever reads them, whose type is handed in.
export interface Ref<T> { current: T }
export declare function useRef<T>(initial: T): Ref<T>;
export declare function useState<S>(initial: S | (() => S)): [S, (next: S | ((before: S) => S)) => void];
export declare class Holder<T> { held: T }
export declare function accept<T>(runner: { run(): T }): void;
// Emitters typed by their events. The first two write the listener out, the second as Node does. The others take it.
export interface Bus<Events> { on<E extends keyof Events>(event: E, listener: (given: Events[E]) => void): void }
type Listener<Events, E> = E extends keyof Events
	? (Events[E] extends unknown[] ? (...given: Events[E]) => void : never) : (...given: any[]) => void;
export declare class EventEmitter<Events> {
	on<E extends string>(event: E, listener: Listener<Events, E>): this;
	onAll(...listeners: (() => void)[]): this;
}
export interface Hooks<Events> { on<E extends keyof Events>(event: E, listener: Events[E]): void }
type Chosen<Events, E> = E extends keyof Events ? Events[E] : never;
export interface Choices<Events> { on<E extends string>(event: E, listener: Chosen<Events, E>): void }
export declare class Door { get onopen(): (() => void) | null; set onopen(open: (() => void) | null) }
export interface Options { onDone?: () => void; hooks?: { onOpen(): void } }
export declare function configure(options: Options): void;
export declare function Field<Value = string>(given: { onPick?: () => void; value?: Value }): JSX.Element;
export interface Box<Value> { value: Value; maybe?: Value | undefined; onEmpty(): void }
export declare function fill<Value>(box: Box<Value>): void;
export interface Context<T> { Provider(given: { value: T; children?: unknown }): JSX.Element }
export declare function createContext<T>(initial: T): Context<T>;
declare global {
	var onsignal: (() => void) | null;
	function setInterval(run: () => void, wait?: number): number;
	// A window's own members and the global ones of the same names, as the DOM and Node declare them between them.
	interface Signal { kind: string }
	interface SignalListener { (signal: Signal): void }
	interface Window {
		onsignal: (() => void) | null;
		listen<Kind extends 'open' | 'shut'>(kind: Kind, listener: (this: Window, signal: Signal) => any): void;
		listen(kind: string, listener: SignalListener | { handle(signal: Signal): void }): void;
		wait(run: string | Function, time?: number): number;
	}
	function listen<Kind extends 'open' | 'shut'>(kind: Kind, listener: (this: Window, signal: Signal) => any): void;
	function listen(kind: string, listener: SignalListener | { handle(signal: Signal): void }): void;
	function wait(run: string | Function, time?: number): number;
	function wait(run: () => void, time?: number): Signal;
	var window: Window & typeof globalThis;
	var self: Window & typeof globalThis;
	namespace JSX {
		interface Element {}
		interface IntrinsicElements { button: { onClick?: (event: string) => void } }
	}
}
`

// promiseNobodyWaitsForDeclarations is what every row below reads and hands functions to.
const promiseNobodyWaitsForDeclarations = `import {
	button, Component, createServer, emitter, Handler,
} from './library';
type Task = () => void;
interface Panel { open(): void }
declare const ready: boolean;
declare const names: string[];
declare function later(run: () => void): void;
declare function check(name: string, body: (id: string) => void): void;
declare function load(): Promise<string>;
declare function loose(): any;
declare function upload(name: string): Promise<void>;
declare function Dialog(given: { onConfirm: () => void }): JSX.Element;
declare class Tab { constructor(draw: () => void) }
`

const promiseRuleName = "@typescript-eslint/no-misused-promises"

// promiseNobodyWaitsForFindings is what no-misused-promises and strict-void-return report of source, the first under
// options, its settings as JSON and empty for a bare severity, and under setting. The other is told both.
func promiseNobodyWaitsForFindings(
	test *testing.T,
	source string,
	setting rule_testing.GuardSetting,
	options string,
) (promises []rule.Diagnostic, voids []rule.Diagnostic, text string) {
	test.Helper()
	given := rule.Given[typescript.NoMisusedPromisesOptions]{}
	if options != "" {
		decoded, decodeError := rule.DecodeOptionsInto[typescript.NoMisusedPromisesOptions]()([]byte(options))
		if decodeError != nil {
			test.Fatal(decodeError)
		}
		given = rule.Configured(decoded)
	}
	contents := promiseNobodyWaitsForDeclarations + source
	fileName := "file.ts"
	if strings.Contains(source, "/>") {
		fileName = "file.tsx"
	}
	files := map[string]string{fileName: contents, "library.d.ts": promiseNobodyWaitsForLibrary}
	if setting != rule_testing.GuardOffHere {
		promises = rule_testing.RunTypedFilesGuarded(test, typescript.NoMisusedPromises, files, fileName, given,
			rule_testing.Guards{}).Diagnostics
	}
	voids = rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.StrictVoidReturn, files, fileName,
		rule.Given[typescript.StrictVoidReturnOptions]{},
		rule_testing.Guards{promiseRuleName: setting, "no-promise-executor-return": rule_testing.GuardOffHere},
		rule_testing.GuardOptions{promiseRuleName: rule.Bind(typescript.NoMisusedPromises, given)}).Diagnostics
	return promises, voids, rule_testing.FixtureText(contents)
}

// promisePlace is one kind of place a function that gives back a promise can be put in, by its switch under
// `checksVoidReturn`.
type promisePlace struct {
	name       string
	switchName string
	source     string
	reported   string
}

// promisePlaces is each kind of place no-misused-promises looks at, in each form it has.
var promisePlaces = []promisePlace{
	{"an argument", "arguments", `later(async () => {});`, "async () => {}"},
	{"an argument given by name", "arguments", `check('a', load);`, "load"},
	{"an argument that may be a promise", "arguments", `later(() => (ready ? load() : 1));`,
		"() => (ready ? load() : 1)"},
	{"an argument of a new", "arguments", `new Tab(async () => {});`, "async () => {}"},
	{"an attribute", "attributes", `<Dialog onConfirm={async () => {}} />;`, "{async () => {}}"},
	{"a class's method", "inheritedMethods", `class Door implements Panel { async open() {} }`, "async open() {}"},
	{"a class expression's method", "inheritedMethods",
		`export const Door = class implements Panel { async open() {} };`, "async open() {}"},
	{"a class's property", "inheritedMethods", `class Door implements Panel { open = async () => {}; }`,
		"open = async () => {};"},
	{"a property", "properties", `const store: { stop: () => void } = { stop: async () => {} };`, "async () => {}"},
	{"a property written once", "properties",
		`function keep(stop: () => Promise<void>) { const store: { stop: () => void } = { stop }; }`, "stop"},
	{"an object's method", "properties", `const store: { stop: () => void } = { async stop() {} };`, "async stop() {}"},
	{"a function given back", "returns", `function make(): () => void { return async () => {}; }`, "async () => {}"},
	{"a variable", "variables", `const run: () => void = async () => {};`, "async () => {}"},
	{"an assignment", "variables", `let run = (): void => {}; run = async () => {};`, "async () => {}"},
	{"an assignment where none was yet", "variables", `function keep(run?: () => void) { run ??= async () => {}; }`,
		"async () => {}"},
}

// reportedTexts is the text each of diagnostics points at.
func reportedTexts(diagnostics []rule.Diagnostic, text string) []string {
	var reported []string
	for _, diagnostic := range diagnostics {
		reported = append(reported, text[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	return reported
}

// TestOnePlaceHasOneFinding: a function that gives back a promise nobody waits for is no-misused-promises' to report,
// and strict-void-return leaves it the place, in each kind of place that rule looks at (#f3b03hs).
func TestOnePlaceHasOneFinding(test *testing.T) {
	test.Parallel()
	for _, place := range promisePlaces {
		test.Run(place.name, func(test *testing.T) {
			test.Parallel()
			promises, voids, text := promiseNobodyWaitsForFindings(
				test, place.source, rule_testing.GuardOnEverywhere, "")
			if got := reportedTexts(promises, text); !slices.Equal(got, []string{place.reported}) {
				test.Errorf("no-misused-promises reported %q, want %q alone", got, place.reported)
			}
			if got := reportedTexts(voids, text); len(got) != 0 {
				test.Errorf("strict-void-return reported %q beside it", got)
			}
		})
	}
}

// TestAPlaceKeepsItsLastFinding: strict-void-return leaves only what no-misused-promises really reports. Where that
// rule doesn't look, or has nothing to say of the value, this one speaks as it does alone.
func TestAPlaceKeepsItsLastFinding(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source   string
		promises []string
		voids    []string
	}{
		"an item of a list":             {`const jobs: Task[] = [async () => {}];`, nil, []string{"async ()"}},
		"what a short arrow gives back": {`const make: () => Task = () => async () => {};`, nil, []string{"async ()"}},
		"a property a class types itself": {
			`class Door { open: () => void = async () => {}; }`, nil, []string{"async ()"},
		},
		"a list of promises": {`later(() => names.map(upload));`, nil, []string{"names.map(upload)"}},
		"any":                {`later(() => loose());`, nil, []string{"loose()"}},
		"a plain value on a line of its own": {
			`later(() => { if (ready) { return 5; } return load(); });`,
			[]string{"() => { if (ready) { return 5; } return load(); }"}, []string{"return"},
		},
		"a list of promises on a line of its own": {
			`later(() => { if (ready) { return names.map(upload); } return load(); });`,
			[]string{"() => { if (ready) { return names.map(upload); } return load(); }"}, []string{"return"},
		},
		"a value an async function gives back": {
			`later(async () => { return 5; });`, []string{"async () => { return 5; }"}, nil,
		},
		"a function that says it may give back either": {
			`later((): Promise<string> | number => { if (ready) { return 5; } return load(); });`,
			[]string{"(): Promise<string> | number => { if (ready) { return 5; } return load(); }"}, nil,
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			promises, voids, text := promiseNobodyWaitsForFindings(test, row.source, rule_testing.GuardOnEverywhere, "")
			if got := reportedTexts(promises, text); !slices.Equal(got, row.promises) {
				test.Errorf("no-misused-promises reported %q, want %q", got, row.promises)
			}
			if got := reportedTexts(voids, text); !slices.Equal(got, row.voids) {
				test.Errorf("strict-void-return reported %q, want %q", got, row.voids)
			}
		})
	}
}

// TestAPlaceIsLeftOnlyWhereTheOtherRuleSpeaks: with no-misused-promises off, only a warning, or told not to look at a
// kind of place, strict-void-return reports the place itself, and it leaves the kinds that rule still looks at.
func TestAPlaceIsLeftOnlyWhereTheOtherRuleSpeaks(test *testing.T) {
	test.Parallel()
	for _, row := range []struct {
		name    string
		setting rule_testing.GuardSetting
		options string

		// speaksOf is the kind of place strict-void-return reports, `every` for all of them and empty for none.
		speaksOf string
	}{
		{"on", rule_testing.GuardOnEverywhere, "", ""},
		{"off", rule_testing.GuardOffHere, "", "every"},
		{"a warning", rule_testing.GuardWarnsHere, "", "every"},
		{"on in so many words", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": true}`, ""},
		{"told something else", rule_testing.GuardOnEverywhere, `{"checksConditionals": false}`, ""},
		{"no kind", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": false}`, "every"},
		{"not arguments", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"arguments": false}}`, "arguments"},
		{"not attributes", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"attributes": false}}`, "attributes"},
		{"not inheritedMethods", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"inheritedMethods": false}}`,
			"inheritedMethods"},
		{"not properties", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"properties": false}}`, "properties"},
		{"not returns", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"returns": false}}`, "returns"},
		{"not variables", rule_testing.GuardOnEverywhere, `{"checksVoidReturn": {"variables": false}}`, "variables"},
	} {
		for index, place := range promisePlaces {
			// Every form of the kind the row is about, and the first of each other kind.
			isFirstOfKind := index == 0 || promisePlaces[index-1].switchName != place.switchName
			if !isFirstOfKind && row.speaksOf != place.switchName {
				continue
			}
			test.Run(row.name+"/"+place.name, func(test *testing.T) {
				test.Parallel()
				promises, voids, text := promiseNobodyWaitsForFindings(test, place.source, row.setting, row.options)
				speaks := row.speaksOf == "every" || row.speaksOf == place.switchName
				if (len(voids) == 1) != speaks || len(voids) > 1 {
					test.Errorf("strict-void-return reported %q, want a finding: %t", reportedTexts(voids, text),
						speaks)
				}
				if len(promises) == 0 && len(voids) == 0 {
					test.Error("neither rule reports the place")
				}
			})
		}
	}
}

// Options that can't be read say nothing of where no-misused-promises looks, so no place is left to it.
func TestNoPlaceIsLeftWhereTheOtherRulesOptionsAreUnread(test *testing.T) {
	test.Parallel()
	result := rule_testing.RunTypedFilesGuardedWithOptions(test, typescript.StrictVoidReturn,
		map[string]string{
			"file.ts":      promiseNobodyWaitsForDeclarations + `later(async () => {});`,
			"library.d.ts": promiseNobodyWaitsForLibrary,
		}, "file.ts",
		rule.Given[typescript.StrictVoidReturnOptions]{},
		rule_testing.Guards{promiseRuleName: rule_testing.GuardOnEverywhere},
		rule_testing.GuardOptions{promiseRuleName: rule.Bound{}})
	rule_testing.ExpectFindings(test, result, "asyncFunc")
}

// promiseInALibrarysPlace is what a finding says after opening where a library's type wants nothing back.
func promiseInALibrarysPlace(opening string) string {
	return opening + ". Nothing catches a failure that gets out of it, so catch it inside the function. Whatever has " +
		"to happen after it belongs inside it too."
}

// promiseInOurPlace is what one says where the project's own type does, printed in brackets as printed.
func promiseInOurPlace(opening string, printed string) string {
	return opening + " gives nothing back" + printed + ". If something should wait, let that type give back " +
		"`Promise<void>` and `await` it where it's called. If not, catch any failure inside the function, because " +
		"nothing else does."
}

// promiseUnheard is what a finding says where all that's wrong is an empty `.catch`.
const promiseUnheard = "Nothing hears of a failure in this function: the `.catch` at its end does nothing with it. " +
	"Say in it what should happen then, or in a comment why nothing should."

// TestAFindingSaysWhoDoesNotWaitAndWhatToDo holds every word of the findings about a promise nobody waits for, by who
// calls the function and whose type says that nothing is wanted back.
func TestAFindingSaysWhoDoesNotWaitAndWhatToDo(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		source string
		want   string
	}{
		"a library calls it": {
			`setInterval(async () => {}, 20);`,
			promiseInALibrarysPlace("`setInterval` takes this function, and nothing waits for it when it runs"),
		},
		"a library calls it, given by name": {
			`emitter.on('paid', load);`,
			promiseInALibrarysPlace("`on` takes this function, and nothing waits for it when it runs"),
		},
		"a library calls it, by a property": {
			`button.onpress = async () => {};`,
			promiseInALibrarysPlace("Nothing waits for `onpress` when it runs"),
		},
		"a library calls it, by an attribute": {
			`<button onClick={async () => {}} />;`,
			promiseInALibrarysPlace("Nothing waits for `onClick` when it runs"),
		},
		"a library calls it, by a method of its class": {
			`class Page extends Component { async mounted() {} }`,
			promiseInALibrarysPlace("Nothing waits for `mounted` when it runs"),
		},
		"a library's type for a function of ours": {
			`const run: Handler = async () => {};`,
			promiseInALibrarysPlace("Nothing waits for `run` when it runs"),
		},
		"a library's type, and no name": {
			`function make(): Handler { return async () => {}; }`,
			promiseInALibrarysPlace("Nothing waits for this function when it runs"),
		},

		"our own code calls it": {
			`check('an invoice', async () => {});`,
			promiseInOurPlace("`check` takes this function, and nothing waits for it when it runs, since its type",
				" (`(id: string) => void`)"),
		},
		"our own code calls it, given by name": {
			`check('an invoice', load);`,
			promiseInOurPlace("`check` takes this function, and nothing waits for it when it runs, since its type",
				" (`(id: string) => void`)"),
		},
		"a type with a name": {
			`declare function enqueue(task: Task): void; enqueue(async () => {});`,
			promiseInOurPlace("`enqueue` takes this function, and nothing waits for it when it runs, since its type",
				" (`Task`, which is `() => void`)"),
		},
		"an interface": {
			`interface Listener { (name: string): void }
declare function listen(listener: Listener): void; listen(async () => {});`,
			promiseInOurPlace("`listen` takes this function, and nothing waits for it when it runs, since its type",
				" (`Listener`, which is `(name: string) => void`)"),
		},
		"a type made of another": {
			`type Listener<Value> = (value: Value) => void;
declare function listen(listener: Listener<string>): void; listen(async () => {});`,
			promiseInOurPlace("`listen` takes this function, and nothing waits for it when it runs, since its type",
				" (`Listener<string>`, which is `(value: string) => void`)"),
		},
		"a type called in two ways": {
			`interface Step { (): void; (wait: number): void }
declare function take(step: Step): void; take(async () => {});`,
			promiseInOurPlace("`take` takes this function, and nothing waits for it when it runs, since its type",
				" (`Step`)"),
		},
		"one of two types": {
			`declare function ask(run: (() => string) | (() => void)): void; ask(async () => {});`,
			promiseInOurPlace("`ask` takes this function, and nothing waits for it when it runs, since its type",
				" (`() => void`)"),
		},
		"a long type": {
			`declare function draw(
	paint: (canvas: string, width: number, height: number, depth: number) => void): void;
draw(async () => {});`,
			promiseInOurPlace("`draw` takes this function, and nothing waits for it when it runs, since its type", ""),
		},
		"a long type with a name": {
			`type Painter = (canvas: string, width: number, height: number) => void;
declare function draw(paint: Painter): void; draw(async () => {});`,
			promiseInOurPlace("`draw` takes this function, and nothing waits for it when it runs, since its type",
				" (`Painter`)"),
		},
		"a property": {
			`const dialog: { onConfirm?: () => void } = { onConfirm: async () => {} };`,
			promiseInOurPlace("Nothing waits for `onConfirm` when it runs, since its type", " (`() => void`)"),
		},
		"an attribute": {
			`<Dialog onConfirm={async () => {}} />;`,
			promiseInOurPlace("Nothing waits for `onConfirm` when it runs, since its type", " (`() => void`)"),
		},
		"a method of a type of ours": {
			`class Door implements Panel { async open() {} }`,
			promiseInOurPlace("Nothing waits for `open` when it runs, since its type in `Panel`", " (`() => void`)"),
		},
		"a property whose name is worked out": {
			`const key: string = 'a'; const steps: Record<string, Task> = { [key]: async () => {} };`,
			promiseInOurPlace("Nothing waits for this function when it runs, since its type",
				" (`Task`, which is `() => void`)"),
		},
		"given back, which has no name": {
			`function make(): Task { return async () => {}; }`,
			promiseInOurPlace("Nothing waits for this function when it runs, since its type",
				" (`Task`, which is `() => void`)"),
		},
		"handed to what has no name": {
			`declare const checks: Record<string, (run: Task) => void>; checks['a'](async () => {});`,
			promiseInOurPlace("Nothing waits for this function when it runs, since its type",
				" (`Task`, which is `() => void`)"),
		},
		"kept in a list of ours": {
			`const hooks: Task[] = []; hooks.push(async () => {});`,
			promiseInOurPlace("`push` takes this function, and nothing waits for it when it runs, since its type",
				" (`Task`, which is `() => void`)"),
		},
		"kept by a function of ours": {
			`const hooks: Task[] = []; function onShutdown(hook: Task) { hooks.push(hook); }
onShutdown(async () => {});`,
			promiseInOurPlace("`onShutdown` takes this function, and nothing waits for it when it runs, since its type",
				" (`Task`, which is `() => void`)"),
		},
		"kept by a library": {
			`button.addEventListener('press', async () => {});`,
			promiseInALibrarysPlace("`addEventListener` takes this function, and nothing waits for it when it runs"),
		},

		"an empty .catch": {`setInterval(() => upload('a').catch(() => {}), 20);`, promiseUnheard},
		"an empty .catch in an attribute": {
			`<button onClick={() => upload('a').catch(() => {})} />;`, promiseUnheard,
		},
		"an empty .catch in a property written to": {
			`button.onpress = () => upload('a').catch(() => {});`, promiseUnheard,
		},
		"an empty .catch in a method of a library's class": {
			`class Page extends Component { async mounted() { await upload('a').catch(() => {}); } }`, promiseUnheard,
		},
		"an empty .catch in a property of a library's options": {
			`import { start } from './library'; start({ onDone: () => upload('a').catch(() => {}) });`, promiseUnheard,
		},
		"a .catch that gives null": {`setInterval(() => upload('a').catch(() => null), 20);`, promiseUnheard},
		"a .catch that gives null, and an answer": {
			`setInterval(() => load().catch(() => null), 20);`,
			promiseInALibrarysPlace("`setInterval` takes this function, and nothing waits for it when it runs"),
		},
		"a .catch that gives null, waited for": {
			`setInterval(async () => { await upload('a').catch(() => null); }, 20);`, promiseUnheard,
		},
		"a .catch that gives null, and it's read": {
			`setInterval(async () => { const name = await load().catch(() => null); await upload(name ?? ''); }, 20);`,
			promiseInALibrarysPlace("`setInterval` takes this function, and nothing waits for it when it runs"),
		},
		"an empty .catch, and an answer": {
			`setInterval(() => load().catch(() => {}), 20);`,
			promiseInALibrarysPlace("`setInterval` takes this function, and nothing waits for it when it runs"),
		},
		"an empty .catch, and our own code calls it": {
			`later(() => upload('a').catch(() => {}));`,
			promiseInOurPlace("`later` takes this function, and nothing waits for it when it runs, since its type",
				" (`() => void`)"),
		},

		"forEach": {
			`names.forEach(async (name) => { await upload(name); });`,
			"`forEach` starts this function for each item and waits for none of them. To take them one at a time, " +
				"use a `for ... of` loop with `await` in it. To run them together, `await Promise.all(...)` over a " +
				"`map`.",
		},
		"a forEach of our own": {
			`declare function forEach(run: () => void): void; forEach(async () => {});`,
			promiseInOurPlace("`forEach` takes this function, and nothing waits for it when it runs, since its type",
				" (`() => void`)"),
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			promises, _, _ := promiseNobodyWaitsForFindings(test, row.source, rule_testing.GuardOnEverywhere, "")
			if len(promises) != 1 {
				test.Fatalf("no-misused-promises reported %d places, want 1", len(promises))
			}
			if got := promises[0].Message.Description; got != row.want {
				test.Errorf("the finding says\n%s\nwant\n%s", got, row.want)
			}
		})
	}
}

// TestALostPromiseIsReportedOnce: the shapes of programs that each lose something because nobody waited, written by
// somebody who knew no design. Every one is still reported, now by one of the two rules.
func TestALostPromiseIsReportedOnce(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"contacts saved after they're counted": `names.forEach(async (name) => {
	if (name !== '') { await upload(name); }
});`,
		"a receipt that fails unheard":      `emitter.on('paid', async (name) => { await upload(name); });`,
		"a job started again while it runs": `setInterval(() => load(), 20);`,
		"an answer nobody hears of": `async function send(): Promise<boolean> { return ready; }
setInterval(() => send(), 20);`,
		"a request that is never answered": `createServer(async (path, reply) => { reply(await load()); });`,
		"a button that stays disabled":     `<button onClick={async () => { await load(); }} />;`,
		"a dialog that closes too early":   `<Dialog onConfirm={async () => { await load(); }} />;`,
		"a check that always passes": `check('an invoice', async () => {
	if (await load() !== 'a') { throw new Error('b'); }
});`,
		"a hook that shutting down forgets": `const hooks: Task[] = [];
function onShutdown(hook: Task) { hooks.push(hook); }
onShutdown(async () => { await load(); });`,
		"a connection closed while in use": `function withConnection(work: (id: string) => void) { work('a'); }
withConnection(async (id) => { await upload(id); });`,
		"two deposits, and one is kept": `function deposit() { return later(async () => { await load(); }); }`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			promises, voids, text := promiseNobodyWaitsForFindings(test, source, rule_testing.GuardOnEverywhere, "")
			if len(promises) != 1 || len(voids) != 0 {
				test.Errorf("no-misused-promises reported %q and strict-void-return %q, want one, by the first",
					reportedTexts(promises, text), reportedTexts(voids, text))
			}
		})
	}
}

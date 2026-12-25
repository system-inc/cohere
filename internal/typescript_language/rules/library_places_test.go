package rules

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// libraryPlacesDeclarations is what the rows below read of the library beside what every row does, and a function and a
// component of ours that take the library's own types.
const libraryPlacesDeclarations = `import {
	accept, Box, Bus, Choices, configure, createContext, Door, EventEmitter, Field, fill, Holder, Hooks, Options,
	useRef, useState,
} from './library';
declare function begin(options: Options): void;
declare function beginAll(options: Options[]): void;
declare function Ours(given: Options & { more?: Options }): JSX.Element;
`

// TestALibraryThatCallsTheFunctionIsAskedOfNobody: a library that calls a function writes out what it calls it with,
// and nobody else could have waited for it, however its events or its options are typed (#gz30c3q).
func TestALibraryThatCallsTheFunctionIsAskedOfNobody(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"an emitter that writes its listener": `declare const bus: Bus<{ paid: string }>; bus.on('paid', poll);`,
		"an emitter typed as Node's":          `new EventEmitter<{ save: [] }>().on('save', poll);`,
		"an event Node's isn't typed for":     `new EventEmitter<{ save: [] }>().on('open', poll);`,
		"an emitter of ours, extended":        `class Orders extends EventEmitter<{ save: [string] }> {} new Orders().on('save', poll);`,
		"each of the rest":                    `new EventEmitter<{}>().onAll(poll, poll);`,
		"an attribute of its component":       `<Field onPick={poll} />;`,
		"an option":                           `configure({ onDone: poll });`,
		"an option in brackets":               `configure(({ onDone: poll }));`,
		"an option inside another":            `configure({ hooks: { onOpen: poll } });`,
		"options kept for it":                 `const options: Options = { onDone: poll }; configure(options);`,
		"a variable of its own":               `onsignal = poll;`,
		"a property it sets":                  `declare const door: Door; door.onopen = poll;`,
		"a listener on window":                `window.listen('open', poll);`,
		"a listener of any name on window":    `window.listen('other', poll);`,
		"a listener on self":                  `self.listen('other', poll);`,
		"a listener on globalThis":            `globalThis.listen('other', poll);`,
		"a listener with nothing before it":   `listen('other', poll);`,
		"a timer on window":                   `window.wait(poll, 20);`,
		"a timer with nothing before it":      `wait(poll, 20);`,
		"a handler on window":                 `window.onsignal = poll;`,
		"a method written out beside a value": `fill<string>({ value: 'a', onEmpty: poll });`,
		"an emitter, if it's there":           `declare const port: typeof emitter | null; port?.on('save', poll);`,
		"an emitter, surely there":            `declare const port: typeof emitter | null; port!.on('save', poll);`,
		"an emitter in what may be there":     `declare const held: { port: typeof emitter } | undefined; held?.port.on('save', poll);`,
		"a timer, if it's there":              `declare const timer: typeof setInterval | undefined; timer?.(poll, 20);`,
		"an option of a function, if there":   `declare const set: typeof configure | undefined; set?.({ onDone: poll });`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runPromiseCaughtRow(test, libraryPlacesDeclarations+source, rule_testing.GuardOnEverywhere, "", 0, 0)
		})
	}
}

// TestALibraryThatHoldsTheFunctionForUsIsAskedOfUs: where the function's type is one the project hands in, the library
// only holds it, and it's the project that calls it and could have waited. So are a function and a component of ours,
// whoever wrote the type they take.
func TestALibraryThatHoldsTheFunctionForUsIsAskedOfUs(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a ref": `const tick = useRef<() => void>(() => {}); tick.current = poll;`,
		"a ref typed by the library's own function": `const tick = useRef<Handler>(() => {}); tick.current = poll;`,
		"a ref with nothing in it yet":              `const tick = useRef<(() => void) | null>(null); tick.current = poll;`,
		"what a ref starts with":                    `useRef<() => void>(poll);`,
		"a map":                                     `new Map<string, () => void>().set('a', poll);`,
		"a set":                                     `new Set<() => void>().add(poll);`,
		"a list":                                    `const all: (() => void)[] = []; all.unshift(poll);`,
		"a state":                                   `const [run, setRun] = useState<() => void>(() => () => {}); run(); setRun(poll);`,
		"what a state starts with":                  `useState<() => void>(poll);`,
		"what is handed back in a list":             `names.map<void>(poll);`,
		"an emitter that takes its listener":        `declare const hooks: Hooks<{ save: () => void }>; hooks.on('save', poll);`,
		"an emitter that chooses its listener":      `declare const choices: Choices<{ save: () => void }>; choices.on('save', poll);`,
		"a property of a class ours extends":        `class Kept extends Holder<() => void> {} class Job extends Kept { held = poll; }`,
		"a method that gives what we hand in":       `accept<void>({ run: poll });`,
		"an emitter of ours, if it's there":         `interface Bell { on(ring: () => void): void } declare const bell: Bell | undefined; bell?.on(poll);`,
		"an emitter, the library's or ours":         `interface Bell { on(kind: string, ring: () => void): void } declare const bell: typeof emitter | Bell; bell.on('save', poll);`,
		"a function of ours, if it's there":         `declare const start: ((run: () => void) => void) | undefined; start?.(poll);`,
		"a function of ours, if there, and options": `declare const set: typeof begin | undefined; set?.({ onDone: poll });`,
		"a list that starts it, if it's there":      `declare const list: string[] | undefined; list?.forEach(poll);`,
		"a set, if it's there":                      `declare const all: Set<() => void> | undefined; all?.add(poll);`,
		"a value of its component":                  `<Field<() => void> value={poll} />;`,
		"a component of ours":                       `<Ours onDone={poll} />;`,
		"a function half ours":                      `declare const both: typeof setInterval & ((run: () => void) => string); both(poll);`,
		"a function of ours":                        `begin({ onDone: poll });`,
		"a function of ours, inside an option":      `begin({ hooks: { onOpen: poll } });`,
		"a function of ours, in brackets":           `begin(({ onDone: poll }));`,
		"a function of ours, asserted":              `begin({ onDone: poll } as Options);`,
		"a function of ours, in a list":             `beginAll([{ onDone: poll }]);`,
		"a function of ours, held to its type":      `begin({ onDone: poll } satisfies Options);`,
		"a component of ours, as one attribute":     `<Ours more={{ onDone: poll }} />;`,
		"a context":                                 `const Save = createContext<() => void>(() => {}); <Save.Provider value={poll} />;`,
		"what a context starts with":                `createContext<() => void>(poll);`,
		"a box":                                     `declare const box: Box<() => void>; box.value = poll;`,
		"a box that may be empty":                   `declare const box: Box<() => void>; box.maybe = poll;`,
		"a box written in place":                    `fill<() => void>({ value: poll, onEmpty() {} });`,
		"a box that may be empty, in place":         `fill<() => void>({ value() {}, maybe: poll, onEmpty() {} });`,
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			runPromiseCaughtRow(test, libraryPlacesDeclarations+source, rule_testing.GuardOnEverywhere, "", 1, 0)
		})
	}
}

package nexus

import "testing"

// timerSource is what the rows below start a timer with, and a condition.
const timerSource = `declare function work(): void;
declare const isOpen: boolean;
`

// A browser's timer answers a number that is an id, so a name that holds one is no length of time, whatever it says.
func TestConsistencyRequireTimeUnitLeavesATimersHandle(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			// The shortest clean source of the rule's rows, which the documentation shows as good code.
			name:   "one handle in one line",
			source: `export const openTimeout = window.setTimeout(() => undefined, 5);`,
			want:   []string{},
		},
		{
			name: "a const given what a timer, a frame or an idle moment answers, bare or read off the page",
			source: timerSource + `export const openTimeout = setTimeout(work, 5);
export const closeTimeout = window.setTimeout(work, 5);
export const pollInterval = globalThis.setInterval(work, 5);
export const workerTimeout = self.setTimeout(work, 5);
export const frameTime = requestAnimationFrame(work);
export const idleTimeout = window.requestIdleCallback(work);`,
			want: []string{},
		},
		{
			name: "a const annotated a number, through a cast, and through a condition that may start none",
			source: timerSource + `export const openTimeout: number = window.setTimeout(work, 5);
export const closeTimeout = setTimeout(work, 5) as unknown as number;
export const maybeTimeout = isOpen ? window.setTimeout(work, 5) : undefined;
export const otherTimeout = isOpen ? null : (window.setTimeout(work, 5));
export const eitherTimeout = isOpen ? setTimeout(work, 5) : setInterval(work, 5);`,
			want: []string{},
		},
		{
			name: "an object's key, and a const and a shorthand key that read a const holding one",
			source: timerSource + `export const holder = { closeTimeout: window.setTimeout(work, 5) };
export function start(): unknown {
    const fadeTimeout = window.setTimeout(work, 5);
    const sameTimeout = fadeTimeout;
    return { fadeTimeout, copiedTimeout: sameTimeout };
}`,
			want: []string{},
		},
		{
			name: "a name typed as a handle, alone or beside undefined and null",
			source: `export interface MenuInterface {
    openTimeout: ReturnType<typeof setTimeout>;
    pollInterval?: ReturnType<typeof setInterval> | null;
    closeTimeout: ReturnType<typeof window.setTimeout> | undefined;
}
export class Menu { #fadeTimeout: ReturnType<typeof setTimeout> | null = null; read() { return this.#fadeTimeout; } }
export function stop(openTimeout: ReturnType<typeof setTimeout>): void { clearTimeout(openTimeout); }`,
			want: []string{},
		},
		{
			name: "a box that holds one, and Node's own, neither of which is a number",
			source: `declare function useRef<Value>(initial: Value): { current: Value };
declare namespace NodeJS { interface Timeout { ref(): this } }
export const openTimeout = useRef<number | null>(null);
export const closeTimeout: NodeJS.Timeout | undefined = undefined;`,
			want: []string{},
		},
	})
}

// Most handles are given to a name after it is declared, or known only by being cleared, so the file's uses say it.
func TestConsistencyRequireTimeUnitLeavesAHandleItsFileShows(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			name: "a variable given its handle later",
			source: timerSource + `export let openTimeout: number | undefined;
export function open(): void { openTimeout = window.setTimeout(work, 5); }`,
			want: []string{},
		},
		{
			name: "a variable that holds 0, -1 or null while there is no timer",
			source: timerSource + `let openTimeout = 0;
let closeTimeout = -1;
let fadeTimeout: number | null = null;
export function start(): void {
    openTimeout = window.setTimeout(work, 5);
    closeTimeout = window.setTimeout(work, 5);
    fadeTimeout ??= window.setTimeout(work, 5);
}`,
			want: []string{},
		},
		{
			name: "a private field and a field, given theirs in a method",
			source: timerSource + `export class Retrier {
    #retryTimeout?: number;
    pollInterval: number | null = null;
    schedule(): void {
        this.#retryTimeout = window.setTimeout(work, 5);
        this.pollInterval = window.setInterval(work, 5);
    }
}`,
			want: []string{},
		},
		{
			name: "a member an object literal gives one, by its key and by a shorthand",
			source: timerSource + `export interface MenuInterface { openTimeout: number }
export const menu: MenuInterface = { openTimeout: window.setTimeout(work, 5) };
export function start(): { hideTimeout: number } {
    const hideTimeout = window.setTimeout(work, 5);
    return { hideTimeout };
}`,
			want: []string{},
		},
		{
			name: "a parameter each of the four clears is handed",
			source: `export function stop(openTimeout: number, pollInterval: number): void {
    clearTimeout(openTimeout);
    window.clearInterval(pollInterval);
}
export function stopFrame(frameTime: number, idleTimeout: number | undefined): void {
    cancelAnimationFrame(frameTime);
    cancelIdleCallback(idleTimeout ?? 0);
}`,
			want: []string{},
		},
		{
			name: "what a function of ours answers, cleared, and a parameter's value under another name, cleared",
			source: `declare function startOurs(): number;
export function restart(): void {
    const ownTimeout = startOurs();
    clearTimeout(ownTimeout);
}
export function stop(id: number): void {
    const openTimeout = id;
    clearTimeout(openTimeout);
}`,
			want: []string{},
		},
		{
			name: "a state's value, a loop's variable and a callback's parameter, each cleared",
			source: `declare function useState<Value>(initial: Value): [Value, (value: Value) => void];
export function useMenu(): () => void {
    const [openTimeout] = useState<number | undefined>(undefined);
    return () => clearTimeout(openTimeout);
}
export function stopAll(timers: number[]): void {
    for (const loopTimeout of timers) clearTimeout(loopTimeout);
    timers.forEach((eachTimeout) => clearTimeout(eachTimeout));
}`,
			want: []string{},
		},
		{
			name: "a variable its own timer gives again, and two that hand each other one",
			source: timerSource + `export function chain(): void {
    let nextTimeout: number;
    const run = (): void => { nextTimeout = window.setTimeout(run, 5); };
    run();
}
export function swap(): void {
    let firstTimeout = window.setTimeout(work, 5);
    let secondTimeout = firstTimeout;
    firstTimeout = secondTimeout;
}`,
			want: []string{},
		},
	})
}

// A length stays a time beside the timers it is handed to, and so does a name given a length as well as a handle.
func TestConsistencyRequireTimeUnitReportsALengthBesideATimer(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
		{
			// Judging the first timeout reads the second, whose call has to keep the types it gives held.
			name: "in a function a later call hands an object with a key of the same name",
			source: `declare function hold<Value>(value: Value): Value;
declare function pipe<Value>(value: Value, read: (value: Value) => unknown): void;
export const first = { timeout: 5 };
pipe(hold({ title: 'now', timeout: 5 }), (held) => ({ delay: held.timeout }));`,
			want: []string{"duration timeout", "duration timeout", "duration delay"},
		},
		{
			name: "a length a timer waits, as a const and as an option",
			source: timerSource + `export const timeout = 5000;
export function wait(options: { timeout: number }): void {
    window.setTimeout(work, options.timeout);
    window.setTimeout(work, timeout);
}`,
			want: []string{"duration timeout", "duration timeout"},
		},
		{
			name: "a function of ours named setTimeout, bare and on an object of ours",
			source: timerSource + `const clock = { setTimeout: (_work: () => void): number => 5 };
export const clockTimeout = clock.setTimeout(work);
export function start(setTimeout: (work: () => void) => number): void {
    const ownTimeout = setTimeout(work);
    const typed: { ownInterval: ReturnType<typeof setTimeout> } = { ownInterval: ownTimeout };
    void typed;
}`,
			want: []string{"duration clockTimeout", "duration ownTimeout", "duration ownInterval"},
		},
		{
			name: "a ReturnType of ours, and one of another of the library's functions",
			source: `export interface ParseInterface { parseTimeout: ReturnType<typeof parseInt> }
export namespace Own {
    type ReturnType<Value> = Value extends () => number ? number : number;
    export interface WaitInterface { ownTimeout: ReturnType<typeof setTimeout> }
}`,
			want: []string{"duration parseTimeout", "duration ownTimeout"},
		},
		{
			name: "a variable given a handle and then a length",
			source: timerSource + `export function start(): number {
    let openTimeout = window.setTimeout(work, 5);
    openTimeout = 5000;
    return openTimeout;
}`,
			want: []string{"duration openTimeout"},
		},
		{
			name: "a condition that gives a handle or a length",
			source: timerSource + `export const openTimeout = isOpen ? window.setTimeout(work, 5) : 5000;
export const closeTimeout = isOpen ? 5000 : window.setTimeout(work, 5);`,
			want: []string{"duration openTimeout", "duration closeTimeout"},
		},
		{
			name: "two consts that name each other hold no handle",
			source: `export function first(): number { const openTimeout: number = second(); return openTimeout; }
export function second(): number { return closeTimeout; }
const closeTimeout: number = laterTimeout;
const laterTimeout: number = closeTimeout;`,
			want: []string{"duration openTimeout", "duration closeTimeout", "duration laterTimeout"},
		},
		{
			name: "0 and -1 beside no timer",
			source: `export let timeout = 0;
export let retryDelay = -1;
export const interval = 0;`,
			want: []string{"duration timeout", "duration retryDelay", "duration interval"},
		},
		{
			name: "a length given first, by arithmetic, by an increment and by a compound assignment",
			source: timerSource + `let firstTimeout = 5000;
let sumTimeout = 0;
let countTimeout = 0;
let addedTimeout = 0;
export function start(base: number): void {
    firstTimeout = window.setTimeout(work, 5);
    sumTimeout = window.setTimeout(work, 5);
    sumTimeout = base * 2;
    countTimeout = window.setTimeout(work, 5);
    countTimeout++;
    addedTimeout = window.setTimeout(work, 5);
    addedTimeout += base;
}`,
			want: []string{
				"duration firstTimeout", "duration sumTimeout", "duration countTimeout", "duration addedTimeout",
			},
		},
		{
			name: "a parameter a timer waits, though it is cleared as well",
			source: timerSource + `export function wait(openTimeout: number, pollInterval = 5000): void {
    window.setTimeout(work, openTimeout);
    clearTimeout(openTimeout);
    clearInterval(pollInterval);
}`,
			want: []string{"duration openTimeout", "duration pollInterval"},
		},
		{
			name: "a name given a length under another name",
			source: timerSource + `const longest = 5000;
let openTimeout = window.setTimeout(work, 5);
export function lengthen(): void { openTimeout = longest; }`,
			want: []string{"duration openTimeout"},
		},
		{
			name: "a member one literal gives a handle and another a length",
			source: timerSource + `export interface MenuInterface { openTimeout: number }
export const menu: MenuInterface = { openTimeout: window.setTimeout(work, 5) };
export const other: MenuInterface = { openTimeout: 5000 };`,
			want: []string{"duration openTimeout"},
		},
		{
			name: "one spelling in two functions, a handle in one and a length in the other",
			source: timerSource + `export function open(): void {
    let timeout = 0;
    timeout = window.setTimeout(work, 5);
}
export function wait(timeout: number): void { window.setTimeout(work, timeout); }`,
			want: []string{"duration timeout"},
		},
		{
			name: "a length whose name an inner handle shadows",
			source: timerSource + `export function wait(timeout: number): () => void {
    return () => { const timeout = window.setTimeout(work, 5); clearTimeout(timeout); };
}`,
			want: []string{"duration timeout"},
		},
		{
			name: "a parameter a clearTimeout of ours is handed",
			source: `export function stop(timeout: number, clearTimeout: (id: number) => void): void {
    clearTimeout(timeout);
}`,
			want: []string{"duration timeout"},
		},
		{
			name: "a variable given a handle, and then a value the file doesn't explain",
			source: timerSource + `declare function readWait(): number;
let openTimeout = window.setTimeout(work, 5);
export function reread(): void { openTimeout = readWait(); }`,
			want: []string{"duration openTimeout"},
		},
		{
			name: "the known limits: what our own function answers, never cleared, and what a getter answers",
			source: timerSource + `declare function startOurs(): number;
export const ownTimeout = startOurs();
export class Menu {
    #timer = window.setTimeout(work, 5);
    get openTimeout(): number { return this.#timer; }
}`,
			want: []string{"duration ownTimeout", "duration openTimeout"},
		},
	})
}

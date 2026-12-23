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

// A length stays a time beside the timers it is handed to, and so does a name given a length as well as a handle.
func TestConsistencyRequireTimeUnitReportsALengthBesideATimer(test *testing.T) {
	test.Parallel()
	runTimeUnitCases(test, []timeUnitCase{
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
	})
}

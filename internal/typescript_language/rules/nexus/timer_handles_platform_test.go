package nexus

import "testing"

// workerTypes are a Worker's globals as the package that types them declares them: bare, and as members of the type
// `self` has.
const workerTypes = `interface WorkerScope {
    setTimeout(callback: () => void, wait?: number): number;
    clearTimeout(id: number | null): void;
}
declare const self: WorkerScope;
declare function setTimeout(callback: () => void, wait?: number): number;
declare function clearTimeout(id: number | null): void;
declare function setInterval(callback: () => void, wait?: number): number;
declare function clearInterval(id: number | null): void;
`

// nativeTypes are a native app's globals as its framework's package declares them, in a module.
const nativeTypes = `export {};
declare global {
    function setTimeout(callback: () => void, wait?: number): number;
    function requestAnimationFrame(callback: (time: number) => void): number;
}
`

// nodeTypes are Node's globals as its types declare them, whose timers answer an object. Beside the DOM's they are
// overloads of one function.
const nodeTypes = `export {};
declare global {
    namespace NodeJS { interface Timeout { ref(): this } }
    function setTimeout(callback: () => void, delay?: number): NodeJS.Timeout;
    function clearTimeout(timeout: NodeJS.Timeout | string | number | undefined): void;
}
`

// schedulerTypes are a package's own functions, one named as a timer is, whose answer is a length.
const schedulerTypes = `export declare function setTimeout(callback: () => void, wait?: number): number;
export declare const scheduler: { setTimeout(callback: () => void, wait?: number): number };
`

// workerFiles is a program with no DOM library, whose timers come from installed types, and any other files.
func workerFiles(source string, others map[string]string) map[string]string {
	files := map[string]string{
		"subject.ts": source,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"module": "ESNext", "moduleResolution": "Bundler", "types": ["worker-kit"] }, "include": ["*.ts"] }`,
		"node_modules/worker-kit/index.d.ts":      workerTypes,
		"node_modules/worker-kit/package.json":    `{ "name": "worker-kit", "types": "index.d.ts" }`,
		"node_modules/scheduler-kit/index.d.ts":   schedulerTypes,
		"node_modules/scheduler-kit/package.json": `{ "name": "scheduler-kit", "types": "index.d.ts" }`,
	}
	for name, contents := range others {
		files[name] = contents
	}
	return files
}

// A Worker and a native app have no DOM library, so their timers are what an installed package declares globally.
func TestConsistencyRequireTimeUnitKnowsAPlatformsTimers(test *testing.T) {
	test.Parallel()
	// withoutTypes is a program that installs no Worker's types, so its timers are declared by the files a row adds.
	withoutTypes := `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
		`"module": "ESNext", "moduleResolution": "Bundler", "types": [] }, "include": ["*.ts"] }`
	for _, row := range []struct {
		name   string
		source string
		others map[string]string
		want   []string
	}{
		{
			name: "a Worker's const, a let cleared later and a field",
			source: `declare function work(): void;
export const openTimeout = setTimeout(work, 5);
export const globalTimeout = globalThis.setTimeout(work, 5);
export const selfTimeout = self.setTimeout(work, 5);
let closeTimeout: number | null = null;
export function close(): void { closeTimeout = setTimeout(work, 5); }
export function stop(): void { clearTimeout(closeTimeout); }
export class Poller {
    #pollInterval = 0;
    start(): void { this.#pollInterval = setInterval(work, 5); }
}`,
			want: []string{},
		},
		{
			name: "a Worker's parameter, known only by being cleared, and a type written for a handle",
			source: `export function stop(openTimeout: number): void { clearTimeout(openTimeout); }
export interface MenuInterface { closeTimeout: ReturnType<typeof setTimeout> }`,
			want: []string{},
		},
		{
			name: "a length in a Worker, given a name and waited",
			source: `declare function work(): void;
export const timeout = 5000;
export function wait(openTimeout: number): void {
    setTimeout(work, openTimeout);
    clearTimeout(openTimeout);
}`,
			want: []string{"duration timeout", "duration openTimeout"},
		},
		{
			name: "a package's own setTimeout, imported by its name, off its module and off an object of its",
			source: `import { scheduler, setTimeout } from 'scheduler-kit';
import * as schedulerKit from 'scheduler-kit';
declare function work(): void;
export const namedTimeout = setTimeout(work, 5);
export const moduleTimeout = schedulerKit.setTimeout(work, 5);
export const objectTimeout = scheduler.setTimeout(work, 5);`,
			want: []string{"duration namedTimeout", "duration moduleTimeout", "duration objectTimeout"},
		},
		{
			name: "a native app's, declared global by a module of its framework's",
			source: `import 'native-kit';
declare function work(): void;
export const openTimeout = setTimeout(work, 5);
export const frameTime = requestAnimationFrame(work);`,
			others: map[string]string{
				"tsconfig.json":                        withoutTypes,
				"node_modules/native-kit/index.d.ts":   nativeTypes,
				"node_modules/native-kit/package.json": `{ "name": "native-kit", "types": "index.d.ts" }`,
			},
			want: []string{},
		},
		{
			name: "a global setTimeout the project declares, in its source",
			source: `declare global { function setTimeout(callback: () => void): number }
export const openTimeout = setTimeout(() => undefined);`,
			others: map[string]string{"tsconfig.json": withoutTypes},
			want:   []string{"duration openTimeout"},
		},
		{
			name: "a Worker's in a file generated into the project, bare, off self and by its type",
			source: `declare function work(): void;
export const openTimeout = setTimeout(work, 5);
export const selfTimeout = self.setTimeout(work, 5);
export const timeout = 5000;
export interface MenuInterface { closeTimeout: ReturnType<typeof setTimeout> }
export function stop(fadeTimeout: number): void { clearTimeout(fadeTimeout); }`,
			others: map[string]string{"tsconfig.json": withoutTypes, "worker-configuration.d.ts": workerTypes},
			want:   []string{"duration timeout"},
		},
		{
			name: "the known limit: a global setTimeout of the project's own, described in a declaration file",
			source: `declare function work(): void;
// How long the work took, which this program's setTimeout answers.
export const openTimeout = setTimeout(work);
export const closeTimeout = setTimeout(work);`,
			others: map[string]string{
				"tsconfig.json": withoutTypes,
				"own.d.ts":      "/** Answers how long the work took. */\ndeclare function setTimeout(work: () => void): number;\n",
			},
			want: []string{},
		},
		{
			name: "a page's own timers, in a program that has Node's types beside the DOM's",
			source: `declare function work(): void;
export const openTimeout = window.setTimeout(work, 5);
export const nodeTimeout = setTimeout(work, 5);
export const timeout = 5000;
export interface MenuInterface { closeTimeout: ReturnType<typeof setTimeout> }
let fadeTimeout: number | undefined;
export function fade(): void { fadeTimeout = window.setTimeout(work, 5); }
export function stop(cancelTimeout: number): void { clearTimeout(cancelTimeout); clearTimeout(fadeTimeout); }`,
			others: map[string]string{
				"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", ` +
					`"lib": ["ES2022", "DOM"], "types": ["node"] }, "include": ["*.ts"] }`,
				"node_modules/@types/node/index.d.ts":   nodeTypes,
				"node_modules/@types/node/package.json": `{ "name": "@types/node", "types": "index.d.ts" }`,
			},
			want: []string{"duration timeout"},
		},
	} {
		test.Run(row.name, func(test *testing.T) {
			test.Parallel()
			expectTimeUnitReportsIn(test, workerFiles(row.source, row.others), row.want)
		})
	}
}

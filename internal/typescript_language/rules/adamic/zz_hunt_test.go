package adamic

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// huntConfiguration is an ordinary application's compiler options.
const huntConfiguration = `{
	"compilerOptions": {
		"strict": true,
		"noEmit": true,
		"skipLibCheck": true,
		"module": "preserve",
		"moduleResolution": "bundler",
		"target": "es2024",
		"lib": ["es2024", "dom", "dom.iterable"],
		"jsx": "react-jsx",
		"types": []
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// huntReact is React's own declarations, cut down to what the programs use.
var huntReact = map[string]string{
	"node_modules/@types/react/package.json": `{ "name": "@types/react", "types": "index.d.ts" }`,
	"node_modules/@types/react/jsx-runtime.d.ts": `import * as React from './index';
export { Fragment } from './index';
export namespace JSX {
	type ElementType = React.JSX.ElementType;
	interface Element extends React.JSX.Element {}
	interface ElementClass extends React.JSX.ElementClass {}
	interface ElementAttributesProperty extends React.JSX.ElementAttributesProperty {}
	interface ElementChildrenAttribute extends React.JSX.ElementChildrenAttribute {}
	interface IntrinsicAttributes extends React.JSX.IntrinsicAttributes {}
	interface IntrinsicElements extends React.JSX.IntrinsicElements {}
}
`,
	"node_modules/@types/react/index.d.ts": `export = React;
export as namespace React;
declare namespace React {
	type Key = string | number | bigint;
	type JSXElementConstructor<P> = ((props: P) => ReactNode) | (new (props: P) => Component<any, any>);
	type ElementType = string | JSXElementConstructor<any>;
	interface ReactElement<P = unknown, T extends string | JSXElementConstructor<any> = string | JSXElementConstructor<any>> {
		type: T;
		props: P;
		key: string | null;
	}
	type ReactNode = ReactElement | string | number | bigint | Iterable<ReactNode> | boolean | null | undefined;
	interface RefObject<T> { current: T; }
	type RefCallback<T> = (instance: T | null) => void;
	type Ref<T> = RefCallback<T> | RefObject<T | null> | null;
	interface Attributes { key?: Key | null | undefined; }
	interface RefAttributes<T> extends Attributes { ref?: Ref<T> | undefined; }
	interface FunctionComponent<P = {}> { (props: P): ReactNode; displayName?: string | undefined; }
	type FC<P = {}> = FunctionComponent<P>;
	interface ExoticComponent<P = {}> { (props: P): ReactNode; readonly $$typeof: symbol; }
	interface NamedExoticComponent<P = {}> extends ExoticComponent<P> { displayName?: string | undefined; }
	interface ForwardRefExoticComponent<P> extends NamedExoticComponent<P> {}
	interface MemoExoticComponent<T extends ElementType> extends NamedExoticComponent<ComponentProps<T>> { readonly type: T; }
	interface LazyExoticComponent<T extends ElementType> extends ExoticComponent<ComponentProps<T>> {}
	interface ForwardRefRenderFunction<T, P = {}> { (props: P, ref: Ref<T>): ReactNode; displayName?: string | undefined; }
	function forwardRef<T, P = {}>(render: ForwardRefRenderFunction<T, P>): ForwardRefExoticComponent<P & RefAttributes<T>>;
	function memo<P extends object>(Component: FunctionComponent<P>, propsAreEqual?: (previous: Readonly<P>, next: Readonly<P>) => boolean): NamedExoticComponent<P>;
	function lazy<T extends ElementType>(load: () => Promise<{ default: T }>): LazyExoticComponent<T>;
	type ComponentProps<T extends keyof JSX.IntrinsicElements | JSXElementConstructor<any>> =
		T extends JSXElementConstructor<infer Props> ? Props :
		T extends keyof JSX.IntrinsicElements ? JSX.IntrinsicElements[T] : {};
	type PropsWithChildren<P = unknown> = P & { children?: ReactNode | undefined };
	interface ErrorInfo { componentStack?: string | null; }
	interface Component<P = {}, S = {}> {
		componentDidMount?(): void;
		componentDidCatch?(error: Error, info: ErrorInfo): void;
	}
	class Component<P, S> {
		constructor(props: P);
		context: unknown;
		setState<K extends keyof S>(state: ((previous: Readonly<S>, props: Readonly<P>) => Pick<S, K> | S | null) | (Pick<S, K> | S | null), callback?: () => void): void;
		forceUpdate(callback?: () => void): void;
		render(): ReactNode;
		readonly props: Readonly<P>;
		state: Readonly<S>;
	}
	class PureComponent<P = {}, S = {}> extends Component<P, S> {}
	interface Context<T> { (props: { value: T; children?: ReactNode }): ReactNode; Provider: (props: { value: T; children?: ReactNode }) => ReactNode; displayName?: string | undefined; }
	function createContext<T>(defaultValue: T): Context<T>;
	function useContext<T>(context: Context<T>): T;
	type SetStateAction<S> = S | ((previous: S) => S);
	type Dispatch<A> = (value: A) => void;
	function useState<S>(initial: S | (() => S)): [S, Dispatch<SetStateAction<S>>];
	function useReducer<S, A>(reducer: (state: S, action: A) => S, initial: S): [S, Dispatch<A>];
	function useRef<T>(initial: T): RefObject<T>;
	function useMemo<T>(factory: () => T, dependencies: readonly unknown[]): T;
	function useCallback<T extends Function>(callback: T, dependencies: readonly unknown[]): T;
	function useEffect(effect: () => void | (() => void), dependencies?: readonly unknown[]): void;
	function createElement<P extends {}>(type: FunctionComponent<P> | string, props?: (Attributes & P) | null, ...children: ReactNode[]): ReactElement<P>;
	function cloneElement<P>(element: ReactElement<P>, props?: Partial<P> & Attributes, ...children: ReactNode[]): ReactElement<P>;
	const Fragment: ExoticComponent<{ children?: ReactNode }>;
	interface SyntheticEvent<T = Element, E = Event> { nativeEvent: E; currentTarget: T; target: EventTarget; preventDefault(): void; }
	type EventHandler<E extends SyntheticEvent<any>> = { bivarianceHack(event: E): void }['bivarianceHack'];
	interface CSSProperties { color?: string | undefined; width?: string | number | undefined; height?: string | number | undefined; content?: string | undefined; }
	interface DOMAttributes<T> {
		children?: ReactNode | undefined;
		onClick?: EventHandler<SyntheticEvent<T>> | undefined;
		onChange?: EventHandler<SyntheticEvent<T>> | undefined;
	}
	interface HTMLAttributes<T> extends DOMAttributes<T> {
		className?: string | undefined;
		id?: string | undefined;
		title?: string | undefined;
		style?: CSSProperties | undefined;
	}
	interface ButtonHTMLAttributes<T> extends HTMLAttributes<T> { type?: 'submit' | 'reset' | 'button' | undefined; disabled?: boolean | undefined; }
	interface ClassAttributes<T> extends RefAttributes<T> {}
	type DetailedHTMLProps<E extends HTMLAttributes<T>, T> = ClassAttributes<T> & E;
	namespace JSX {
		type ElementType = string | JSXElementConstructor<any>;
		interface Element extends ReactElement<any, any> {}
		interface ElementClass extends Component<any> { render(): ReactNode; }
		interface ElementAttributesProperty { props: {}; }
		interface ElementChildrenAttribute { children: {}; }
		interface IntrinsicAttributes extends Attributes {}
		interface IntrinsicElements {
			div: DetailedHTMLProps<HTMLAttributes<HTMLDivElement>, HTMLDivElement>;
			span: DetailedHTMLProps<HTMLAttributes<HTMLSpanElement>, HTMLSpanElement>;
			button: DetailedHTMLProps<ButtonHTMLAttributes<HTMLButtonElement>, HTMLButtonElement>;
		}
	}
}
`,
}

// huntProgram is one small program: its files, written as `=== name` lines and the text under each, and whether it is
// the control that must report.
type huntProgram struct {
	name    string
	control bool
	text    string
}

// huntFiles is a program's files by name.
func huntFiles(text string) map[string]string {
	files := map[string]string{}
	name := ""
	for line := range strings.Lines(text) {
		if rest, isName := strings.CutPrefix(line, "=== "); isName {
			name = strings.TrimSpace(rest)
			continue
		}
		if name != "" {
			files[name] += line
		}
	}
	return files
}

// runHunt logs, for each program, whether it type-checks and what the rule says of every file.
func runHunt(test *testing.T, programs []huntProgram) {
	test.Helper()
	for _, each := range programs {
		test.Run(each.name, func(test *testing.T) {
			directory := test.TempDir()
			files := withFiles(huntReact, huntFiles(each.text))
			if files["tsconfig.json"] == "" {
				files["tsconfig.json"] = huntConfiguration
			}
			files["package.json"] = `{ "type": "module" }`
			for name, contents := range files {
				path := filepath.Join(directory, name)
				if makeError := os.MkdirAll(filepath.Dir(path), 0o755); makeError != nil {
					test.Fatal(makeError)
				}
				if writeError := os.WriteFile(path, []byte(contents), 0o644); writeError != nil {
					test.Fatal(writeError)
				}
			}
			graph, buildError := program.Build(program.Options{
				ConfigurationFileName: filepath.Join(directory, "tsconfig.json"),
				CurrentDirectory:      directory,
				SingleThreaded:        true,
			})
			if buildError != nil {
				test.Fatalf("building: %v", buildError)
			}
			walked, walkError := graph.Walk(context.Background(), graph.ProjectFiles(),
				[]rule.Entry{rule_testing.EntryOf(test, NoPrototypeMemberCopy)})
			if walkError != nil {
				test.Fatalf("walking: %v", walkError)
			}
			errors := 0
			for _, file := range graph.ProjectFiles() {
				for _, diagnostic := range graph.Program.GetSemanticDiagnostics(context.Background(), file) {
					errors++
					test.Logf("  TS%d %s: %s", diagnostic.Code(), filepath.Base(file.FileName().AsString()),
						diagnostic.String())
				}
			}
			var said []string
			for _, diagnostic := range walked.Diagnostics {
				text := diagnostic.SourceFile.Text()
				line := strings.Count(text[:diagnostic.Range.Pos()], "\n") + 1
				said = append(said, filepath.Base(diagnostic.SourceFile.FileName().AsString())+":"+
					string(rune('0'+line/10))+string(rune('0'+line%10))+" `"+
					strings.TrimSpace(text[diagnostic.Range.Pos():diagnostic.Range.End()])+"` "+
					strings.SplitN(diagnostic.Message.Description, ". Build", 2)[0])
			}
			sort.Strings(said)
			test.Logf("RESULT %q type errors %d, findings %d", each.name, errors, len(said))
			for _, one := range said {
				test.Logf("  SAYS %s", one)
			}
			if each.control && len(said) == 0 {
				test.Errorf("the control %q reported nothing", each.name)
			}
		})
	}
}

// huntControl must report: a class's value carried to the interface copied.
var huntControl = huntProgram{name: "control", control: true, text: `
=== Case.ts
export interface Style { content?: string; color?: string }
export class Lazy { get content(): string { return 'content'; } }
export const styled: Style = new Lazy();
export const copy = { ...styled };
`}

// TestZzHuntRoads is the index's roads: a union's members, a container's arguments, a copy taken as a carry.
func TestZzHuntRoads(test *testing.T) {
	runHunt(test, []huntProgram{huntControl,
		{name: "a class's own toJSON spreads this and names its getter", text: `
=== User.ts
export interface UserData { id: string; first: string; last: string; fullName: string }
export class User {
	constructor(public id: string, public first: string, public last: string) {}
	get fullName(): string { return this.first + ' ' + this.last; }
	toData(): UserData { return { ...this, fullName: this.fullName }; }
}
=== Rename.ts
import type { UserData } from './User';
export function rename(user: UserData, first: string): UserData { return { ...user, first }; }
`},
		{name: "a caller spreads the class and names its getter", text: `
=== User.ts
export interface UserData { id: string; first: string; last: string; fullName: string }
export class User {
	constructor(public id: string, public first: string, public last: string) {}
	get fullName(): string { return this.first + ' ' + this.last; }
}
export function toData(user: User): UserData { return { ...user, fullName: user.fullName }; }
export function rename(user: UserData, first: string): UserData { return { ...user, first }; }
`},
		{name: "an instanceof guard before the copy", text: `
=== Money.ts
export interface MoneyInit { amount: number; currency: string }
export class Money {
	#amount: number; #currency: string;
	constructor(init: MoneyInit) { this.#amount = init.amount; this.#currency = init.currency; }
	get amount(): number { return this.#amount; }
	get currency(): string { return this.#currency; }
	static from(value: Money | MoneyInit): Money {
		if (value instanceof Money) return value;
		return new Money({ ...value, currency: value.currency.toUpperCase() });
	}
	plus(other: Money | MoneyInit): Money { return new Money({ amount: this.amount + Money.from(other).amount, currency: this.currency }); }
}
export const total = Money.from(new Money({ amount: 1, currency: 'usd' }));
`},
		{name: "a Map keyed by the class", text: `
=== Settings.ts
export class User { constructor(private readonly first: string) {} get name(): string { return this.first; } }
export interface Settings { name?: string; theme?: string }
export class SettingsStore {
	private readonly settings: Map<User, Settings> = new Map();
	update(user: User, theme: string): void {
		const current = this.settings.get(user) ?? {};
		this.settings.set(user, { ...current, theme });
	}
}
`},
		{name: "a test factory's Partial of an entity", text: `
=== User.ts
export class User {
	id = ''; first = ''; last = '';
	get fullName(): string { return this.first + ' ' + this.last; }
}
export function greet(user: User): string { return user.fullName; }
export const greeting = greet(new User());
=== Factory.ts
import { User } from './User';
export function makeUser(overrides: Partial<User>): User { return Object.assign(new User(), overrides); }
export const ada = makeUser({ first: 'Ada' });
`},
		{name: "a Partial of an entity nothing carries anywhere", text: `
=== User.ts
export class User {
	id = ''; first = ''; last = '';
	get fullName(): string { return this.first + ' ' + this.last; }
}
export function makeUser(overrides: Partial<User>): User { return Object.assign(new User(), overrides); }
export const ada = makeUser({ first: 'Ada' });
`},
		{name: "a logger's Error or fields, given a caught error", text: `
=== node_modules/files/package.json
{ "name": "files", "types": "index.d.ts" }
=== node_modules/files/index.d.ts
export declare class Entry { get name(): string; get size(): number; }
export declare function open(path: string): number;
=== Log.ts
import { open } from 'files';
export interface Fields { name?: string; user?: string }
export function log(message: string, detail: Error | Fields): string {
	if (detail instanceof Error) return message + detail.message;
	return JSON.stringify({ ...detail, message });
}
export function attempt(): void {
	try { open('a'); } catch (error) {
		if (error instanceof Error) log('failed', error);
	}
}
`},
	})
}

// huntNode is @types/node's own way of adding to the DOM library's request options.
const huntNode = `
=== node_modules/@types/node/package.json
{ "name": "@types/node", "types": "index.d.ts" }
=== node_modules/@types/node/index.d.ts
export {};
interface NodeRequestInit { duplex?: 'half' }
declare global { interface RequestInit extends NodeRequestInit {} }
=== node_modules/tasks/package.json
{ "name": "tasks", "types": "index.d.ts", "dependencies": { "@types/node": "*" } }
=== node_modules/tasks/index.d.ts
/// <reference types="node" />
export declare class Task { get signal(): AbortSignal; get id(): number; }
export declare function run(name: string): number;
`

// TestZzHuntPackages is what an installed package's classes reach by being installed.
func TestZzHuntPackages(test *testing.T) {
	queue := `
=== node_modules/queue/package.json
{ "name": "queue", "types": "index.d.ts" }
=== node_modules/queue/index.d.ts
export interface Options { readonly concurrency?: number; readonly autoStart?: boolean; timeout?: number; }
export default class Queue { constructor(options?: Options); get size(): number; get timeout(): number | undefined; set timeout(value: number | undefined); }
`
	luxon := `
=== node_modules/@types/luxon/package.json
{ "name": "@types/luxon", "types": "index.d.ts" }
=== node_modules/@types/luxon/index.d.ts
export interface DateObjectUnits { year?: number | undefined; month?: number | undefined; day?: number | undefined; }
export class DateTime { private constructor(); static fromObject(units: DateObjectUnits): DateTime; get year(): number; get month(): number; get day(): number; toISO(): string; }
`
	runHunt(test, []huntProgram{huntControl,
		{name: "fetch options beside a package that depends on node's types", text: huntNode + `
=== Api.ts
import { run } from 'tasks';
export const started = run('a');
export function api(path: string, init: RequestInit): Promise<Response> {
	return fetch('/api' + path, { ...init, headers: { accept: 'application/json' } });
}
`},
		{name: "fetch options beside the same package, the program never importing it", text: huntNode + `
=== Api.ts
export function api(path: string, init: RequestInit): Promise<Response> {
	return fetch('/api' + path, { ...init, headers: { accept: 'application/json' } });
}
=== Other.ts
import { run } from 'tasks';
export const started = run('a');
`},
		{name: "a queue's options with defaults", text: queue + `
=== Queue.ts
import Queue, { type Options } from 'queue';
export function makeQueue(options: Options = {}): Queue { return new Queue({ concurrency: 2, ...options }); }
`},
		{name: "a date package's units", text: luxon + `
=== Dates.ts
import { DateTime, type DateObjectUnits } from 'luxon';
export function monthStart(units: DateObjectUnits): DateTime { return DateTime.fromObject({ ...units, day: 1 }); }
export const start = monthStart({ year: 2026, month: 2 });
`},
		{name: "a server's own options, its getters reading them", text: `
=== Server.ts
export interface ServerOptions { host: string; port: number }
export class Server {
	readonly #options: ServerOptions;
	constructor(options: ServerOptions) { this.#options = options; }
	get host(): string { return this.#options.host; }
	get port(): number { return this.#options.port; }
	moved(port: number): Server { return new Server({ ...this.#options, port }); }
}
`},
	})
}

// TestZzHuntCallables is copies whose callable member a person can see is the value's own.
func TestZzHuntCallables(test *testing.T) {
	form := `
=== node_modules/react-hook-form/package.json
{ "name": "react-hook-form", "types": "index.d.ts", "peerDependencies": { "react": "*" } }
=== node_modules/react-hook-form/index.d.ts
export type ChangeHandler = (event: { target: any; type?: any }) => Promise<void | boolean>;
export type RefCallBack = (instance: any) => void;
export interface UseFormRegisterReturn { onChange: ChangeHandler; onBlur: ChangeHandler; ref: RefCallBack; name: string; disabled?: boolean; }
export declare function useForm(): { register: (name: string) => UseFormRegisterReturn };
`
	vitest := `
=== node_modules/vitest/package.json
{ "name": "vitest", "types": "index.d.ts" }
=== node_modules/vitest/index.d.ts
export declare const vi: { fn(): () => void; importActual<T = Record<string, unknown>>(path: string): Promise<T>; mock(path: string, factory?: (importOriginal: <T = unknown>() => Promise<T>) => unknown): void };
=== src/api.ts
export function fetchUser(id: string): string { return id; }
export function fetchPosts(): string[] { return []; }
export const limit = 3;
`
	runHunt(test, []huntProgram{huntControl,
		{name: "a conditional member by &&", text: `
=== Options.ts
export function options(enabled: boolean, save: () => void) { return { name: 'a', ...(enabled && { onSave: save }) }; }
`},
		{name: "a conditional member by a ternary and an empty literal", text: `
=== Options.ts
export function options(enabled: boolean, save: () => void) { return { name: 'a', ...(enabled ? { onSave: save } : {}) }; }
`},
		{name: "a conditional member by a ternary and undefined", text: `
=== Options.ts
export function options(enabled: boolean, save: () => void) { return { name: 'a', ...(enabled ? { onSave: save } : undefined) }; }
`},
		{name: "a conditional member by a ternary and null", text: `
=== Options.ts
export function options(enabled: boolean, save: () => void) { return { name: 'a', ...(enabled ? { onSave: save } : null) }; }
`},
		{name: "a conditional attribute by &&", text: `
=== Row.tsx
export function Row({ open, enabled }: { open: () => void; enabled: boolean }) { return <div {...(enabled && { onClick: open })}>a</div>; }
export const page = <Row open={() => undefined} enabled />;
`},
		{name: "a literal list mapped to elements", text: `
=== Toolbar.tsx
import type { ReactNode } from 'react';
interface ActionProps { label: string; onPress: () => void; children?: ReactNode }
function Action(props: ActionProps) { return <button onClick={props.onPress}>{props.label}</button>; }
const actions = [{ label: 'Save', onPress: () => undefined }, { label: 'Undo', onPress: () => undefined }];
export const toolbar = <div>{actions.map((action) => <Action key={action.label} {...action} />)}</div>;
`},
		{name: "a literal list mapped to objects", text: `
=== Menu.ts
const items = [{ label: 'Save', run: () => 1 }, { label: 'Undo', run: () => 2 }];
export const active = items.map((item) => ({ ...item, active: item.label === 'Save' }));
`},
		{name: "react-hook-form's register", text: form + `
=== Form.tsx
import { useForm } from 'react-hook-form';
export function Form() { const { register } = useForm(); return <button {...register('name')} />; }
`},
		{name: "vitest's importActual of a module", text: vitest + `
=== src/api.test.ts
import { vi } from 'vitest';
vi.mock('./api', async () => {
	const actual = await vi.importActual<typeof import('./api')>('./api');
	return { ...actual, fetchUser: vi.fn() };
});
`},
		{name: "vitest's importOriginal of a module", text: vitest + `
=== src/api.test.ts
import { vi } from 'vitest';
vi.mock('./api', async (importOriginal) => ({ ...(await importOriginal<typeof import('./api')>()), fetchUser: vi.fn() }));
`},
		{name: "a namespace import spread", text: vitest + `
=== src/all.ts
import * as api from './api';
export const client = { ...api, fetchUser: () => 'stub' };
`},
		{name: "a dynamic import spread", text: vitest + `
=== src/all.ts
export async function client() { return { ...(await import('./api')), limit: 4 }; }
`},
		{name: "a useMemo of a literal", text: `
=== Use.tsx
import { useMemo } from 'react';
export function Use({ save }: { save: () => void }) { const handlers = useMemo(() => ({ onSave: save }), [save]); const all = { ...handlers, name: 'a' }; return <div>{all.name}</div>; }
export const page = <Use save={() => undefined} />;
`},
		{name: "a helper that returns early with undefined", text: `
=== Helper.ts
function handlers(enabled: boolean, save: () => void) { if (!enabled) return undefined; return { onSave: save }; }
export const all = { name: 'a', ...handlers(true, () => undefined) };
`},
		{name: "a component named in a route table", text: `
=== Routes.tsx
import type { HTMLAttributes } from 'react';
function Home({ title, ...rest }: HTMLAttributes<HTMLDivElement>) { return <div title={title} {...rest} />; }
export const routes = [{ path: '/', component: Home }];
export const page = <Home title="a" />;
`},
	})
}

// TestZzHuntSchemas is a schema package's inferred types, whose classes the package declares beside them.
func TestZzHuntSchemas(test *testing.T) {
	zod := `
=== node_modules/zod/package.json
{ "name": "zod", "version": "3.25.0", "types": "index.d.ts" }
=== node_modules/zod/index.d.ts
export type ZodRawShape = { [k: string]: ZodType<any> };
export type identity<T> = T;
export type optionalKeys<T extends object> = { [k in keyof T]: undefined extends T[k] ? k : never }[keyof T];
export type requiredKeys<T extends object> = { [k in keyof T]: undefined extends T[k] ? never : k }[keyof T];
export type addQuestionMarks<T extends object> = { [K in requiredKeys<T>]: T[K] } & { [K in optionalKeys<T>]?: T[K] } & { [k in keyof T]?: unknown };
export type flatten<T> = identity<{ [k in keyof T]: T[k] }>;
export type baseObjectOutputType<Shape extends ZodRawShape> = { [k in keyof Shape]: Shape[k]['_output'] };
export type objectOutputType<Shape extends ZodRawShape> = flatten<addQuestionMarks<baseObjectOutputType<Shape>>>;
export declare abstract class ZodType<Output = any> { readonly _output: Output; get description(): string | undefined; parse(data: unknown): Output; optional(): ZodOptional<this>; }
export declare class ZodString extends ZodType<string> { get minLength(): number | null; }
export declare class ZodOptional<T extends ZodType> extends ZodType<T['_output'] | undefined> { unwrap(): T; }
export declare class ZodObject<T extends ZodRawShape> extends ZodType<objectOutputType<T>> { get shape(): T; }
export declare function string(): ZodString;
export declare function object<T extends ZodRawShape>(shape: T): ZodObject<T>;
export type infer<T extends ZodType> = T['_output'];
`
	runHunt(test, []huntProgram{huntControl,
		{name: "a patch schema's fields, all optional", text: zod + `
=== Patch.ts
import * as z from 'zod';
export const patchSchema = z.object({ title: z.string().optional(), description: z.string().optional() });
export type Patch = z.infer<typeof patchSchema>;
export function stamped(patch: Patch) { return { ...patch, updatedAt: 1 }; }
export const saved = stamped(patchSchema.parse(JSON.parse('{}')));
`},
		{name: "a schema with a required field no class of the package has", text: zod + `
=== Create.ts
import * as z from 'zod';
export const createSchema = z.object({ title: z.string(), description: z.string().optional() });
export type Create = z.infer<typeof createSchema>;
export function stamped(input: Create) { return { ...input, createdAt: 1 }; }
export const saved = stamped(createSchema.parse(JSON.parse('{}')));
`},
		{name: "a patch written as the program's own interface", text: zod + `
=== Patch.ts
import * as z from 'zod';
export interface Patch { title?: string | undefined; description?: string | undefined }
export const patchSchema = z.object({ title: z.string().optional(), description: z.string().optional() });
export function stamped(patch: Patch) { return { ...patch, updatedAt: 1 }; }
export const saved = stamped(patchSchema.parse(JSON.parse('{}')));
`},
	})
}

// TestZzHuntApplication is the rest of an ordinary program: stores, events, clients, injection, mixins and mocks.
func TestZzHuntApplication(test *testing.T) {
	session := `
=== src/session.ts
export class Session { #name = 'a'; get name(): string { return this.#name; } get expires(): number { return 1; } }
export const session = new Session();
`
	runHunt(test, []huntProgram{huntControl,
		{name: "a factory's Partial of an entity with a method", text: `
=== User.ts
export class User { id = ''; name = ''; greet(): string { return this.name; } }
export function makeUser(overrides: Partial<User>): User { return Object.assign(new User(), overrides); }
export const ada = makeUser({ name: 'Ada' });
`},
		{name: "a zustand store that spreads its state", text: `
=== node_modules/zustand/package.json
{ "name": "zustand", "types": "index.d.ts" }
=== node_modules/zustand/index.d.ts
export type SetState<T> = (partial: T | Partial<T> | ((state: T) => T | Partial<T>)) => void;
export declare function create<T>(initializer: (set: SetState<T>, get: () => T) => T): () => T;
=== Store.ts
import { create } from 'zustand';
interface Counter { count: number; add: () => void }
export const useCounter = create<Counter>((set) => ({ count: 0, add: () => set((state) => ({ ...state, count: state.count + 1 })) }));
`},
		{name: "a reducer over a discriminated action", text: session + `
=== src/reducer.ts
import type { Session } from './session';
export interface State { name: string; session: Session | null }
export type Action = { type: 'signedIn'; session: Session } | { type: 'renamed'; name: string };
export function reducer(state: State, action: Action): State {
	switch (action.type) {
		case 'signedIn': return { ...state, session: action.session };
		case 'renamed': return { ...state, name: action.name };
	}
}
export const next = reducer({ name: '', session: null }, { type: 'renamed', name: 'b' });
`},
		{name: "a context holding a class, beside its plain fields", text: session + `
=== src/context.tsx
import { createContext, useContext } from 'react';
import { session, type Session } from './session';
export interface Value { session: Session; name: string }
export const SessionContext = createContext<Value>({ session, name: 'a' });
export function useRenamed(name: string): Value { const value = useContext(SessionContext); return { ...value, name }; }
`},
		{name: "a custom event's detail and an options bag", text: session + `
=== src/events.ts
import { session, type Session } from './session';
export interface Described { type: string; name?: string }
export function report(event: Described): Described { return { type: event.type }; }
export const event = new CustomEvent<Session>('session', { detail: session });
report(event);
export function named(described: Described, name: string): Described { return { ...described, name }; }
`},
		{name: "an http client that hands the program its request options", text: `
=== node_modules/client/package.json
{ "name": "client", "types": "index.d.ts" }
=== node_modules/client/index.d.ts
export interface Hooks { beforeRequest?: (url: string, init: RequestInit) => RequestInit }
export declare class Aborter { get signal(): AbortSignal; abort(): void; }
export declare function client(hooks: Hooks): (url: string) => Promise<Response>;
=== src/client.ts
import { client } from 'client';
export const ask = client({ beforeRequest: (url, init) => ({ ...init, headers: { from: url } }) });
`},
		{name: "a dependency injected by its interface", text: `
=== src/clock.ts
export interface Clock { readonly now: number; readonly zone?: string }
export class SystemClock implements Clock { get now(): number { return Date.now(); } }
export class Scheduler { constructor(private readonly clock: Clock) {} at(): number { return this.clock.now; } }
export const scheduler = new Scheduler(new SystemClock());
`},
		{name: "a mixin over a base with a getter", text: `
=== src/mixin.ts
type Constructor<T = object> = new (...values: any[]) => T;
export function Timestamped<Base extends Constructor>(base: Base) { return class extends base { get createdAt(): number { return 1; } }; }
export class Post { title = ''; }
export const TimestampedPost = Timestamped(Post);
export const post = new TimestampedPost();
export interface PostRow { title: string; createdAt: number }
export function retitled(row: PostRow, title: string): PostRow { return { ...row, title }; }
`},
		{name: "a polymorphic component", text: `
=== src/Box.tsx
import type { ComponentProps, ElementType, ReactNode } from 'react';
export type BoxProps = { as?: 'div' | 'span'; children?: ReactNode } & Omit<ComponentProps<'div'>, 'ref'>;
export function Box({ as, ...rest }: BoxProps) { return as === 'span' ? <span {...rest} /> : <div {...rest} />; }
export const page = <Box as="span">a</Box>;
export type Any = ElementType;
`},
		{name: "a higher-order component that takes a prop out", text: `
=== src/with.tsx
import type { FC, HTMLAttributes } from 'react';
export interface Tone { tone: string }
export function withTone<P extends HTMLAttributes<HTMLDivElement>>(Inner: FC<P>) {
	return function Toned({ tone, ...rest }: P & Tone) { return <div title={tone}><Inner {...(rest as unknown as P)} /></div>; };
}
const Plain: FC<HTMLAttributes<HTMLDivElement>> = (props) => <div {...props} />;
export const Shown = withTone(Plain);
export const page = <Shown tone="a" />;
`},
		{name: "a typed event map's listeners", text: session + `
=== src/emitter.ts
import { session, type Session } from './session';
export interface Events { signedIn: Session; renamed: { name: string; expires?: number } }
export class Emitter<Map> { emit<K extends keyof Map>(_key: K, _value: Map[K]): void {} on<K extends keyof Map>(_key: K, _listener: (value: Map[K]) => void): void {} }
export const emitter = new Emitter<Events>();
emitter.emit('signedIn', session);
emitter.on('renamed', (value) => { console.log({ ...value, at: 1 }); });
`},
		{name: "a function that takes any one entry of the event map", text: session + `
=== src/log.ts
import { session, type Session } from './session';
export interface Renamed { name: string; expires?: number }
export type Entry = { kind: 'session'; value: Session } | { kind: 'renamed'; value: Renamed };
export function record(entry: Entry): Renamed | undefined { return entry.kind === 'renamed' ? { ...entry.value, expires: 2 } : undefined; }
record({ kind: 'session', value: session });
`},
		{name: "state typed as either, the class set and the plain one copied", text: session + `
=== src/Profile.tsx
import { useState } from 'react';
import { session, Session } from './session';
export interface Draft { name: string; expires: number }
export function Profile() {
	const [person, setPerson] = useState<Session | Draft>({ name: 'a', expires: 1 });
	const load = () => setPerson(session);
	const rename = (name: string) => { if (!(person instanceof Session)) setPerson({ ...person, name }); };
	return <button onClick={load} onChange={() => rename('b')}>{person.name}</button>;
}
`},
	})
}

// TestZzHuntLiterals is values written as literals and handed through one ordinary step before the copy.
func TestZzHuntLiterals(test *testing.T) {
	handlers := "{ save: () => 1, undo: () => 2 }"
	runHunt(test, []huntProgram{huntControl,
		{name: "a frozen literal", text: "=== A.ts\nexport const base = Object.freeze(" + handlers + ");\nexport const all = { ...base, redo: () => 3 };\n"},
		{name: "a const literal", text: "=== A.ts\nexport const base = " + handlers + ";\nexport const all = { ...base, redo: () => 3 };\n"},
		{name: "a let literal", text: "=== A.ts\nlet base = " + handlers + ";\nexport const all = { ...base, redo: () => 3 };\nbase = " + handlers + ";\n"},
		{name: "a merge by Object.assign", text: "=== A.ts\nconst base = Object.assign({}, " + handlers + ", { redo: () => 3 });\nexport const all = { ...base, name: 'a' };\n"},
		{name: "a literal from an async function", text: "=== A.ts\nasync function load() { return " + handlers + "; }\nexport async function all() { return { ...(await load()), name: 'a' }; }\n"},
		{name: "a loop over a literal list", text: "=== A.ts\nconst list = [" + handlers + "];\nexport const all: object[] = [];\nfor (const each of list) all.push({ ...each, name: 'a' });\n"},
		{name: "a literal kept in a class field", text: "=== A.ts\nexport class Keys { readonly #base = " + handlers + "; all() { return { ...this.#base, name: 'a' }; } }\n"},
		{name: "a default by ?? of two literals", text: "=== A.ts\nconst given = " + handlers + ";\nexport function all(on: boolean) { return { ...((on ? given : null) ?? { save: () => 0, undo: () => 0 }), name: 'a' }; }\n"},
		{name: "a reducer's payloads under one name", text: `
=== src/session.ts
export class Session { get name(): string { return 'a'; } get expires(): number { return 1; } }
=== src/reducer.ts
import { Session } from './session';
export interface Draft { name: string; expires: number }
export type Action = { type: 'signedIn'; payload: Session } | { type: 'drafted'; payload: Draft };
export interface State { name: string; draft: Draft | null }
export function reducer(state: State, action: Action): State {
	switch (action.type) {
		case 'signedIn': return { ...state, name: action.payload.name };
		case 'drafted': return { ...state, draft: { ...action.payload, expires: 2 } };
	}
}
export const next = reducer({ name: '', draft: null }, { type: 'signedIn', payload: new Session() });
`},
		{name: "a date input, a Date found in an unknown", text: `
=== Dates.ts
export interface DateParts { year: number; month?: number }
export class Calendar { get year(): number { return 2026; } }
export const calendar = new Calendar();
export function stamp(input: Date | DateParts): string { if (input instanceof Date) return input.toISOString(); return JSON.stringify({ ...input, day: 1 }); }
export function any(value: unknown): string { return value instanceof Date ? stamp(value) : ''; }
`},
		{name: "a memo with a displayName, and a story's meta", text: `
=== Chip.tsx
import { memo, type HTMLAttributes } from 'react';
export const Chip = memo(function Chip({ title, ...rest }: HTMLAttributes<HTMLDivElement>) { return <div title={title} {...rest} />; });
Chip.displayName = 'Chip';
=== Tag.tsx
import type { HTMLAttributes } from 'react';
export function Tag({ title, ...rest }: HTMLAttributes<HTMLDivElement>) { return <div title={title} {...rest} />; }
export const page = <Tag />;
=== Tag.stories.tsx
import { Tag } from './Tag';
export default { title: 'Tag', component: Tag };
`},
	})
}

// TestZzHuntContrasts is a found shape beside the same one with its supposed cause taken out.
func TestZzHuntContrasts(test *testing.T) {
	workers := `
=== tsconfig.json
{ "compilerOptions": { "strict": true, "noEmit": true, "skipLibCheck": true, "module": "preserve",
	"moduleResolution": "bundler", "target": "es2024", "lib": ["es2024"], "types": ["@cloudflare/workers-types"] },
	"include": ["**/*.ts"] }
=== node_modules/@cloudflare/workers-types/package.json
{ "name": "@cloudflare/workers-types", "types": "index.d.ts" }
=== node_modules/@cloudflare/workers-types/index.d.ts
declare abstract class AbortSignal { get aborted(): boolean; get reason(): any; }
declare class AbortController { constructor(); get signal(): AbortSignal; abort(reason?: any): void; }
declare class Response { get status(): number; }
interface RequestInit { method?: string; headers?: Record<string, string>; body?: string | null; signal?: AbortSignal | null; }
declare function fetch(input: string, init?: RequestInit): Promise<Response>;
`
	runHunt(test, []huntProgram{huntControl,
		{name: "fetch options in a Cloudflare Worker", text: workers + `
=== Api.ts
export function api(path: string, init: RequestInit): Promise<Response> {
	return fetch('https://example.com' + path, { ...init, headers: { accept: 'application/json' } });
}
`},
		{name: "contrast, the package not depending on node's types", text: strings.Replace(huntNode,
			`, "dependencies": { "@types/node": "*" }`, "", 1) + `
=== Api.ts
import { run } from 'tasks';
import type {} from 'node';
export const started = run('a');
export function api(path: string, init: RequestInit): Promise<Response> {
	return fetch('/api' + path, { ...init, headers: { accept: 'application/json' } });
}
`},
		{name: "contrast, the intersection with the class carried nowhere", text: `
=== Rows.ts
export interface Identified { id: string }
export type ProductRow = Identified & { name: string };
export class Product { #id = '1'; get id(): string { return this.#id; } name = 'a'; }
export const product = new Product();
export function renamed(row: ProductRow, name: string): ProductRow { return { ...row, name }; }
`},
		{name: "contrast, the DTO built by name and not by a spread", text: `
=== User.ts
export interface UserData { id: string; fullName: string }
export class User {
	constructor(public id: string) {}
	get fullName(): string { return this.id; }
	toData(): UserData { return { id: this.id, fullName: this.fullName }; }
}
export function rename(user: UserData, id: string): UserData { return { ...user, id }; }
`},
		{name: "contrast, the logger with no caught error", text: `
=== node_modules/files/package.json
{ "name": "files", "types": "index.d.ts" }
=== node_modules/files/index.d.ts
export declare class Entry { get name(): string; get size(): number; }
export declare function open(path: string): number;
=== Log.ts
import { open } from 'files';
export const opened = open('a');
export interface Fields { name?: string; user?: string }
export function log(message: string, detail: Error | Fields): string {
	if (detail instanceof Error) return message + detail.message;
	return JSON.stringify({ ...detail, message });
}
export const logged = log('failed', new Error('x'));
`},
		{name: "a map keyed by the class, made with its types and handed on", text: `
=== Settings.ts
export class User { constructor(private readonly first: string) {} get name(): string { return this.first; } }
export interface Settings { name: string; theme?: string }
const settings = new Map<User, Settings>();
export function count(all: Map<User, Settings>): number { return all.size; }
export const counted = count(settings);
export function themed(current: Settings, theme: string): Settings { return { ...current, theme }; }
`},
		{name: "a lib generator's yield and next types", text: `
=== Steps.ts
export class Step { get name(): string { return 's'; } }
export interface Reply { name: string; at?: number }
export function* steps(): Generator<Step, void, Reply> { yield new Step(); }
export function drive(all: Generator<Step, void, Reply>): void { for (const step of all) console.log(step.name); }
drive(steps());
export function stamped(reply: Reply): Reply { return { ...reply, at: 1 }; }
`},
		{name: "a displayName taken away", text: `
=== Button.tsx
import * as React from 'react';
export const Button = React.forwardRef<HTMLButtonElement, React.ButtonHTMLAttributes<HTMLButtonElement>>(({ className, ...rest }, ref) => <button ref={ref} className={className} {...rest} />);
`},
	})
}

// TestZzHuntCarries is further roads a person can see no instance takes.
func TestZzHuntCarries(test *testing.T) {
	runHunt(test, []huntProgram{huntControl,
		{name: "NestJS's entity taking a Partial of itself", text: `
=== User.ts
export class UserEntity {
	id = 0; firstName = ''; lastName = '';
	get fullName(): string { return this.firstName + ' ' + this.lastName; }
	constructor(partial: Partial<UserEntity>) { Object.assign(this, partial); }
}
export function findOne(): UserEntity { return new UserEntity({ id: 1, firstName: 'Ada', lastName: 'L' }); }
`},
		{name: "a Pick of the class, filled by name", text: `
=== User.ts
export class User {
	constructor(readonly id: string, readonly first: string) {}
	get label(): string { return this.first; }
}
export type UserRow = Pick<User, 'id' | 'label'>;
export function toRow(user: User): UserRow { return { id: user.id, label: user.label }; }
export const row = toRow(new User('1', 'Ada'));
export function relabel(row: UserRow, label: string): UserRow & { old: string } { return { ...row, old: label }; }
`},
		{name: "a Pick of the class, nothing carrying the class to a slot", text: `
=== User.ts
export class User {
	constructor(readonly id: string, readonly first: string) {}
	get label(): string { return this.first; }
}
export type UserRow = Pick<User, 'id' | 'label'>;
export function mark(row: UserRow): UserRow & { old: boolean } { return { ...row, old: true }; }
`},
		{name: "a JSX spread of the class with its getter named", text: `
=== Row.tsx
export interface RowProps { id: string; label: string; dense?: boolean }
export class User {
	constructor(readonly id: string, readonly first: string) {}
	get label(): string { return this.first; }
}
export function Row(props: RowProps) { return <div id={props.id}>{props.label}</div>; }
export function UserRow({ user }: { user: User }) { return <Row {...user} label={user.label} />; }
export function dense(props: RowProps): RowProps { return { ...props, dense: true }; }
`},
		{name: "an intersection, the class carried to one side only", text: `
=== Rows.ts
export interface Identified { id: string }
export type ProductRow = Identified & { name: string };
export class Product {
	#id = '1';
	get id(): string { return this.#id; }
	name = 'a';
}
export function track(item: Identified): string { return item.id; }
export const tracked = track(new Product());
export function renamed(row: ProductRow, name: string): ProductRow { return { ...row, name }; }
`},
		{name: "a map keyed by the class, its value required", text: `
=== Settings.ts
export class User { constructor(private readonly first: string) {} get name(): string { return this.first; } }
export interface Settings { name: string; theme?: string }
export class SettingsStore {
	private readonly settings: Map<User, Settings> = new Map();
	update(user: User, theme: string): void {
		const current = this.settings.get(user);
		if (current !== undefined) this.settings.set(user, { ...current, theme });
	}
}
`},
		{name: "a union prop, the class returned early", text: `
=== Avatar.tsx
export class User { constructor(private readonly first: string) {} get name(): string { return this.first; } isUser = true; }
export interface Guest { name: string }
export function badge(person: User | Guest): Guest & { tag: string } {
	if (person instanceof User) return { name: person.name, tag: 'user' };
	return { ...person, tag: 'guest' };
}
export const tag = badge(new User('Ada'));
`},
		{name: "a guard from unknown, and an unrelated class", text: `
=== Body.ts
export interface NewPost { title: string; body: string }
export function isNewPost(value: unknown): value is NewPost { return typeof value === 'object' && value !== null && 'title' in value; }
export function save(post: NewPost): NewPost & { at: number } { return { ...post, at: 1 }; }
export function handle(json: string): NewPost | undefined { const value: unknown = JSON.parse(json); return isNewPost(value) ? save(value) : undefined; }
=== Editor.ts
export class Editor { #title = ''; #body = ''; get title(): string { return this.#title; } get body(): string { return this.#body; } }
export const editor = new Editor();
`},
		{name: "a caught error kept in state beside the form", text: `
=== State.ts
export interface FormState { name: string; error: Error | null }
export class Directory { get name(): string { return 'd'; } get error(): Error | null { return null; } }
export const directory = new Directory();
export function submit(state: FormState): FormState {
	try { return { ...state, error: null }; } catch (error) { return { ...state, error: error instanceof Error ? error : new Error('x') }; }
}
`},
		{name: "a result union by discriminant", text: `
=== Result.ts
export type Result<T> = { ok: true; value: T } | { ok: false; error: Error };
export class Money { get value(): number { return 1; } readonly ok = true; }
export function mapped<T, U>(result: Result<T>, map: (value: T) => U): Result<U> { return result.ok ? { ...result, value: map(result.value) } : result; }
export function load(): Result<Money> { return { ok: true, value: new Money() }; }
export const amount = mapped(load(), (money) => money.value);
`},
		{name: "a generic store of entities", text: `
=== Store.ts
export interface Entity { id: string }
export class Model { get id(): string { return 'm'; } title = ''; }
export class Store<T extends Entity> { readonly #items = new Map<string, T>(); add(item: T): void { this.#items.set(item.id, item); } get size(): number { return this.#items.size; } }
export const models = new Store<Model>();
models.add(new Model());
export interface Draft extends Entity { title: string }
export function edit(draft: Draft, title: string): Draft { return { ...draft, title }; }
`},
		{name: "an array of the class spread into a list", text: `
=== List.ts
export class Model { get id(): string { return 'm'; } title = ''; }
export interface Draft { id: string; title: string }
export const models: Model[] = [new Model()];
export const drafts: Draft[] = models.map((model) => ({ id: model.id, title: model.title }));
export function edit(all: Draft[], title: string): Draft[] { return all.map((draft) => ({ ...draft, title })); }
export const edited = edit(drafts, 'b');
`},
	})
}

// TestZzHuntComponents is React components of the usual forms.
func TestZzHuntComponents(test *testing.T) {
	button := "=== Button.tsx\nimport type { ComponentProps } from 'react';\n" +
		"export interface ButtonProps extends ComponentProps<'button'> { tone?: string }\n"
	runHunt(test, []huntProgram{huntControl,
		{name: "a function component rendered", text: button + `
export function Button({ tone, ...rest }: ButtonProps) { return <button title={tone} {...rest} />; }
=== Page.tsx
import { Button } from './Button';
export const page = <Button tone="a" />;
`},
		{name: "a component with a displayName", text: button + `
export function Button({ tone, ...rest }: ButtonProps) { return <button title={tone} {...rest} />; }
Button.displayName = 'Button';
=== Page.tsx
import { Button } from './Button';
export const page = <Button tone="a" />;
`},
		{name: "a component nothing renders yet", text: button + `
export function Button({ tone, ...rest }: ButtonProps) { return <button title={tone} {...rest} />; }
`},
		{name: "a forwardRef with a displayName", text: `
=== Button.tsx
import * as React from 'react';
export const Button = React.forwardRef<HTMLButtonElement, React.ButtonHTMLAttributes<HTMLButtonElement>>(({ className, ...rest }, ref) => <button ref={ref} className={className} {...rest} />);
Button.displayName = 'Button';
`},
		{name: "a const typed FC", text: `
=== Button.tsx
import type { FC, ButtonHTMLAttributes } from 'react';
export const Button: FC<ButtonHTMLAttributes<HTMLButtonElement>> = ({ className, ...rest }) => <button className={className} {...rest} />;
export const page = <Button />;
`},
		{name: "a compound component by Object.assign", text: `
=== Card.tsx
import type { ComponentProps } from 'react';
function Root({ className, ...rest }: ComponentProps<'div'>) { return <div className={className} {...rest} />; }
function Header({ className, ...rest }: ComponentProps<'div'>) { return <div className={className} {...rest} />; }
export const Card = Object.assign(Root, { Header });
export const page = <Card><Card.Header /></Card>;
`},
		{name: "a compound component by a namespace object", text: `
=== Card.tsx
import type { ComponentProps } from 'react';
function Root({ className, ...rest }: ComponentProps<'div'>) { return <div className={className} {...rest} />; }
function Header({ className, ...rest }: ComponentProps<'div'>) { return <div className={className} {...rest} />; }
export const Card = { Root, Header };
export const page = <Card.Root><Card.Header /></Card.Root>;
`},
		{name: "a class component's rest of its props", text: `
=== Panel.tsx
import { Component, type HTMLAttributes } from 'react';
export interface PanelProps extends HTMLAttributes<HTMLDivElement> { tone?: string }
export class Panel extends Component<PanelProps> {
	render() { const { tone, ...rest } = this.props; return <div title={tone} {...rest} />; }
}
export const page = <Panel tone="a" />;
`},
		{name: "a higher-order component", text: `
=== With.tsx
import type { ComponentType2 } from './Types';
export function withTheme<P extends object>(Inner: ComponentType2<P & { theme: string }>) {
	return function Themed(props: P) { return <Inner {...props} theme="dark" />; };
}
=== Types.ts
import type { ReactNode } from 'react';
export type ComponentType2<P> = (props: P) => ReactNode;
`},
		{name: "a lazy default export", text: `
=== Page.tsx
import type { HTMLAttributes } from 'react';
export default function Page({ title, ...rest }: HTMLAttributes<HTMLDivElement>) { return <div title={title} {...rest} />; }
=== App.tsx
import { lazy } from 'react';
const Page = lazy(() => import('./Page'));
export const app = <Page title="a" />;
`},
	})
}

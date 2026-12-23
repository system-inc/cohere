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
			files["tsconfig.json"] = huntConfiguration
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

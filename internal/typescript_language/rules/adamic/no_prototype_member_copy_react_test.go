package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// reactPropertiesTypes stand in for React's own types of an element's props: callbacks written as a property and as a
// method, a `ref`, a data member, and the class a class component extends.
const reactPropertiesTypes = `export interface DOMAttributes {
	onClick?: (event: object) => void;
	onCopy?(event: object): void;
}
export interface HTMLAttributes extends DOMAttributes {
	title?: string;
}
export interface ClassAttributes {
	ref?: ((element: object | null) => void) | null;
}
export interface ElementProperties {
	div: ClassAttributes & HTMLAttributes;
}
export type ComponentProps<Tag extends keyof ElementProperties> = ElementProperties[Tag];
export declare class Component<Properties> {
	constructor(properties: Properties);
	readonly props: Readonly<Properties>;
}
`

// reactPropertiesCase is a value of React's props for a `div`, whose origin nothing proves.
const reactPropertiesCase = `import { Component } from 'react';
import type { ComponentProps, HTMLAttributes } from 'react';
declare const given: ComponentProps<'div'>;
export class Panel extends Component<HTMLAttributes> {}
`

// runAdamicReact runs the rule over Case.tsx beside React's stand-in, installed as `@types/react`, and more's files,
// each of which stands in place of React's of the same name.
func runAdamicReact(test *testing.T, source string, more map[string]string) rule_testing.Result {
	test.Helper()
	files := withFiles(withFiles(reactDeclarations, map[string]string{
		"node_modules/@types/react/index.d.ts": reactPropertiesTypes,
		"Case.tsx":                             source,
	}), more)
	return rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy, files, "Case.tsx",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			writeJsxConfiguration(test, directory)
		})
}

// installedPackage is an installed package's two files, its manifest and its declarations.
func installedPackage(name string, declarations string) map[string]string {
	return map[string]string{
		"node_modules/" + name + "/package.json": `{ "name": "` + name + `", "types": "index.d.ts" }`,
		"node_modules/" + name + "/index.d.ts":   declarations,
	}
}

// TestReactsOwnCallbacksInAJsxSpreadAreQuiet: a JSX spread of a value whose every callable member React's own types
// declare isn't reported, whatever the element is and however the program names the type. The last two rows are the
// known miss: a class holding a callback of React's on its prototype, seen as React's props, does lose it.
func TestReactsOwnCallbacksInAJsxSpreadAreQuiet(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		more   map[string]string
	}{
		"a DOM element, given a field of the props": {
			source: "export function Notice(properties: { noticeProperties: ComponentProps<'div'> }): JSX.Element {\n" +
				"\treturn <div {...properties.noticeProperties} />;\n}\n",
		},
		"a class component": {
			source: "export const page = <Panel {...given} />;\n",
		},
		"a type parameter whose constraint is React's props": {
			source: "export function shown<Given extends ComponentProps<'div'>>(properties: Given): JSX.Element {\n" +
				"\treturn <div {...properties} />;\n}\n",
		},
		"React's props or nothing": {
			source: "declare const perhaps: ComponentProps<'div'> | undefined;\n" +
				"export const page = <div {...perhaps} />;\n",
		},
		"React's props with one left out, all optional": {
			source: "declare const fewer: Partial<Omit<ComponentProps<'div'>, 'title'>>;\n" +
				"export const page = <div {...fewer} />;\n",
		},
		"a program's interface that adds only data to React's": {
			source: "export interface NoticeProperties extends HTMLAttributes {\n\ttone?: string;\n}\n" +
				"declare const notice: NoticeProperties;\nexport const page = <div {...notice} />;\n",
		},
		"React's types in the package `react` itself": {
			source: "export const page = <div {...given} />;\n",
			more:   installedPackage("react", reactPropertiesTypes),
		},
		"the known miss, a class with a real method": {
			source: "export class Handlers implements HTMLAttributes {\n\tonClick(): void {}\n}\n" +
				"export const handlers: ComponentProps<'div'> = new Handlers();\n" +
				"export const page = <div {...handlers} />;\n",
		},
		"the known miss, a class with an accessor holding a callback": {
			source: "export class Handlers {\n\tget onClick(): () => void {\n\t\treturn () => undefined;\n\t}\n}\n" +
				"export const handlers: ComponentProps<'div'> = new Handlers();\n" +
				"export const page = <div {...handlers} />;\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamicReact(test, reactPropertiesCase+fixture.source, fixture.more))
		})
	}
}

// TestAMemberReactAloneDoesNotDeclareIsReported: a JSX spread is still judged for a callable member the program or
// another package declares, alone or beside React, whatever its type is called, and for every data member, React's own
// among them. Each finding names the member that isn't React's callback.
func TestAMemberReactAloneDoesNotDeclareIsReported(test *testing.T) {
	test.Parallel()
	attributes := "export interface HTMLAttributes {\n\tonPick?: () => void;\n}\n"
	for name, fixture := range map[string]struct {
		source string
		more   map[string]string
		span   string
		id     string
		says   string
	}{
		"a callback of the program's beside React's": {
			source: "declare const stored: ComponentProps<'div'> & { onStored: () => void };\n" +
				"export const page = <div {...stored} />;\n",
			span: "{...stored}", id: "prototypeMethod", says: "'onStored'",
		},
		"a callback of the program's, handed to a class component": {
			source: "declare const stored: ComponentProps<'div'> & { onStored: () => void };\n" +
				"export const page = <Panel {...stored} />;\n",
			span: "{...stored}", id: "prototypeMethod", says: "'onStored'",
		},
		"a callback of the program's in a type parameter's constraint": {
			source: "export function shown<Given extends ComponentProps<'div'> & { onStored: () => void }>(" +
				"properties: Given): JSX.Element {\n\treturn <div {...properties} />;\n}\n",
			span: "{...properties}", id: "prototypeMethod", says: "'onStored'",
		},
		"a callback React and the program both declare, in an intersection": {
			source: "declare const both: ComponentProps<'div'> & { onClick?: (event: object) => void };\n" +
				"export const page = <div {...both} />;\n",
			span: "{...both}", id: "prototypeMethod", says: "'onClick'",
		},
		"a callback React and the program both declare, in React's own interface": {
			source: "declare module 'react' {\n\tinterface DOMAttributes {\n" +
				"\t\tonClick?: (event: object) => void;\n\t}\n}\nexport const page = <div {...given} />;\n",
			span: "{...given}", id: "prototypeMethod", says: "'onClick'",
		},
		"a callback the program adds to React's own interface": {
			source: "declare module 'react' {\n\tinterface DOMAttributes {\n\t\tonStored?: () => void;\n\t}\n}\n" +
				"export const page = <div {...given} />;\n",
			span: "{...given}", id: "prototypeMethod", says: "'onStored'",
		},
		"a program's type of React's name": {
			source: "export namespace Mine {\n\texport interface HTMLAttributes {\n\t\tonPick?: () => void;\n\t}\n}\n" +
				"declare const mine: Mine.HTMLAttributes;\nexport const page = <div {...mine} />;\n",
			span: "{...mine}", id: "prototypeMethod", says: "'onPick'",
		},
		"another package's type of React's name": {
			source: "import type { HTMLAttributes as Widget } from 'widgets';\ndeclare const widget: Widget;\n" +
				"export const page = <div {...widget} />;\n",
			more: installedPackage("widgets", attributes),
			span: "{...widget}", id: "prototypeMethod", says: "'onPick'",
		},
		"a type of `@types/react-dom`, another package": {
			source: "import type { HTMLAttributes as Rooted } from 'react-dom';\ndeclare const rooted: Rooted;\n" +
				"export const page = <div {...rooted} />;\n",
			more: installedPackage("@types/react-dom", attributes),
			span: "{...rooted}", id: "prototypeMethod", says: "'onPick'",
		},
		"a callback of a `Record`, which nothing declares": {
			source: "declare const recorded: Record<'onPick', () => void>;\n" +
				"export const page = <div {...recorded} />;\n",
			span: "{...recorded}", id: "prototypeMethod", says: "'onPick'",
		},
		"a data member of React's a class holds by an accessor": {
			source: "export class Titled {\n\tget title(): string {\n\t\treturn 'held';\n\t}\n}\n" +
				"export const titled: ComponentProps<'div'> = new Titled();\n" +
				"export const page = <div {...titled} />;\n",
			span: "{...titled}", id: "prototypeAccessor", says: "'Titled'",
		},
		"a data member of the program's beside React's callbacks": {
			source: "export interface Store {\n\tsize: number;\n}\n" +
				"export type StoreProperties = ComponentProps<'div'> & { store: Store };\n" +
				"export class Keeper {\n\tget store(): Store {\n\t\treturn { size: 1 };\n\t}\n}\n" +
				"export const kept: StoreProperties = new Keeper();\nexport const page = <div {...kept} />;\n",
			span: "{...kept}", id: "prototypeAccessor", says: "'store'",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := reactPropertiesCase + fixture.source
			result := runAdamicReact(test, source, fixture.more)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

// TestReactsOwnCallbacksInAnyOtherCopyAreReported: only a JSX spread leaves React's callbacks out. An object literal's
// spread, one inside a JSX spread too, a rest, a destructuring assignment's rest and an `Object.assign` of the same
// value are reported.
func TestReactsOwnCallbacksInAnyOtherCopyAreReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		says   string
	}{
		"an object literal's spread": {
			source: "export const copy = { ...given };\n",
			span:   "...given", says: "This spread",
		},
		"an object literal's spread inside a JSX spread": {
			source: "export const page = <div {...{ ...given }} />;\n",
			span:   "...given", says: "This spread",
		},
		"a rest": {
			source: "const { title, ...rest } = given;\nexport const copy = { title, rest };\n",
			span:   "...rest", says: "This rest copy",
		},
		"a destructuring assignment's rest": {
			source: "let rest: object = {};\n({ ...rest } = given);\nexport const copy = rest;\n",
			span:   "...rest", says: "This rest copy",
		},
		"an `Object.assign`": {
			source: "export const copy = Object.assign({}, given);\n",
			span:   "given", says: "This `Object.assign`",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := reactPropertiesCase + fixture.source
			result := runAdamicReact(test, source, nil)
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

package adamic

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// elementDeclarations stand in for React's own types of an element's props: callbacks written as a property and as a
// method, a `ref`, a data member, the class a class component extends, and a JSX namespace whose `div` takes them.
var elementDeclarations = map[string]string{
	"node_modules/@types/react/package.json": `{ "name": "@types/react", "types": "index.d.ts" }`,
	"node_modules/@types/react/index.d.ts": "export interface DOMAttributes {\n\tonClick?: (event: object) => void;\n" +
		"\tonCopy?(event: object): void;\n}\n" +
		"export interface HTMLAttributes extends DOMAttributes {\n\ttitle?: string;\n}\n" +
		"export interface ClassAttributes {\n\tref?: ((element: object | null) => void) | null;\n}\n" +
		"export interface ElementProperties {\n\tdiv: ClassAttributes & HTMLAttributes;\n}\n" +
		"export type ComponentProps<Element> =\n" +
		"\tElement extends keyof ElementProperties ? ElementProperties[Element] :\n" +
		"\tElement extends (properties: infer Properties) => unknown ? Properties : never;\n" +
		"export interface FunctionComponent<Properties> {\n\t(properties: Properties): JSX.Element;\n}\n" +
		"export declare class Component<Properties> {\n\tconstructor(properties: Properties);\n" +
		"\treadonly props: Readonly<Properties>;\n}\n",
	"jsx.d.ts": "declare namespace JSX {\n\tinterface Element {}\n\tinterface ElementChildrenAttribute {\n" +
		"\t\tchildren: {};\n\t}\n\tinterface IntrinsicElements {\n" +
		"\t\tdiv: import('react').ElementProperties['div'];\n\t}\n}\n",
}

// elementCase is a value of a `div`'s own props, and one of a component's with a callback of the program's among them,
// whose origins nothing proves. No class holds a callback of either.
const elementCase = `import { Component } from 'react';
import type { ComponentProps, FunctionComponent, HTMLAttributes } from 'react';
declare const given: ComponentProps<'div'>;
export interface NoticeProperties extends HTMLAttributes {
	icon?: () => JSX.Element;
}
export declare function Notice(properties: NoticeProperties): JSX.Element;
declare const notice: ComponentProps<typeof Notice>;
export interface TableProperties<Row> {
	rows?: readonly Row[];
	onSort?: (row: Row) => void;
}
export declare function Table<Row>(properties: TableProperties<Row>): JSX.Element;
`

// clickerCase is a class whose methods can be the callbacks of elementCase's values, a value of it seen as each.
const clickerCase = `class Clicker {
	onClick(event: object): void {
		void event;
	}
	icon(): JSX.Element {
		return <div />;
	}
}
export const asNotice: NoticeProperties = new Clicker();
export const asAttributes: HTMLAttributes = new Clicker();
`

// runElementCopies runs the rule over Case.tsx beside React's stand-in and more's files.
func runElementCopies(test *testing.T, source string, more map[string]string) rule_testing.Result {
	test.Helper()
	files := withFiles(withFiles(elementDeclarations, map[string]string{"Case.tsx": source}), more)
	expectSteadyParts(test, NoPrototypeMemberCopy.Name, files, jsxConfiguration(test))
	expectKeptFindings(test, NoPrototypeMemberCopy.Name, files, jsxConfiguration(test))
	return rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy, files, "Case.tsx",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			writeJsxConfiguration(test, directory)
		})
}

// dialogPackage is an installed package's component, whose props hold a callback of its own.
var dialogPackage = map[string]string{
	"node_modules/widgets/package.json": `{ "name": "widgets", "types": "index.d.ts" }`,
	"node_modules/widgets/index.d.ts": "export interface DialogProperties {\n\topen?: boolean;\n" +
		"\tonOpenAutoFocus?: (event: object) => void;\n}\n" +
		"export declare function Dialog(properties: DialogProperties): JSX.Element;\n",
}

// TestPropsNoClassCanBeAreQuietOnAnElement: a JSX spread of an element's props isn't reported where no class can be
// them, whoever wrote their callbacks and however the element or the type is written.
func TestPropsNoClassCanBeAreQuietOnAnElement(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		more   map[string]string
	}{
		"React's props on a `div`": {
			source: "export const page = <div {...given} />;\n",
		},
		"React's props through a component that takes them": {
			source: "declare const attributes: HTMLAttributes;\nexport const page = <Notice {...attributes} />;\n",
		},
		"a component's own props, with a callback of the program's": {
			source: "export function Page(properties: { noticeProperties: ComponentProps<typeof Notice> }): " +
				"JSX.Element {\n\treturn <Notice {...properties.noticeProperties} />;\n}\n",
		},
		"a class component": {
			source: "export class Panel extends Component<NoticeProperties> {}\n" +
				"export const page = <Panel {...notice} />;\n",
		},
		"a component typed by React's own interface of one": {
			source: "export declare const Shown: FunctionComponent<NoticeProperties>;\n" +
				"export const page = <Shown {...notice} />;\n",
		},
		"a component handed to a function, its props the function's type parameter": {
			source: "export function wrapped<Properties extends NoticeProperties>(" +
				"Inner: FunctionComponent<Properties>, properties: Properties): JSX.Element {\n" +
				"\treturn <Inner {...properties} />;\n}\n",
		},
		"a wrapper of a package's component, with the package's callback": {
			source: "import { Dialog } from 'widgets';\nexport interface PopoverProperties {\n" +
				"\tdialogProperties: ComponentProps<typeof Dialog>;\n}\n" +
				"export function Popover(properties: PopoverProperties): JSX.Element {\n" +
				"\treturn <Dialog {...properties.dialogProperties} />;\n}\n",
			more: dialogPackage,
		},
		"props with one left out, all optional": {
			source: "declare const fewer: Partial<Omit<NoticeProperties, 'title'>>;\n" +
				"export const page = <Notice {...fewer} />;\n",
		},
		"props or nothing": {
			source: "declare const perhaps: NoticeProperties | undefined;\n" +
				"export const page = <Notice {...perhaps} />;\n",
		},
		"a type parameter whose constraint is the element's props": {
			source: "export function shown<Given extends NoticeProperties>(properties: Given): JSX.Element {\n" +
				"\treturn <Notice {...properties} />;\n}\n",
		},
		"an overloaded component, by the overload the spread fits": {
			source: "export declare function Picker(properties: { one: string; onPick: () => void }): JSX.Element;\n" +
				"export interface ManyProperties {\n\tmany: string;\n\tonPickMany: () => void;\n}\n" +
				"export declare function Picker(properties: ManyProperties): JSX.Element;\n" +
				"declare const many: ManyProperties;\nexport const page = <Picker {...many} />;\n",
		},
		"a generic component": {
			source: "declare const table: TableProperties<string>;\nexport const page = <Table {...table} />;\n",
		},
		"a component whose props are a type parameter that wants the callback": {
			source: "export declare function Passes<Properties extends NoticeProperties>(properties: Properties): " +
				"JSX.Element;\nexport const page = <Passes {...notice} />;\n",
		},
		"a union of props": {
			source: "export type MenuProperties = { kind: 'link'; onFollow: () => void } | " +
				"{ kind: 'button'; onPress: () => void };\n" +
				"export declare function Menu(properties: MenuProperties): JSX.Element;\n" +
				"declare const menu: MenuProperties;\nexport const page = <Menu {...menu} />;\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runElementCopies(test, elementCase+fixture.source, fixture.more))
		})
	}
}

// TestAClassHandedToAnElementIsReported: a class seen as an element's props and spread onto it whole loses what its
// prototype holds, a method or an accessor, though the element takes a member of that name. Each finding names the
// class.
func TestAClassHandedToAnElementIsReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		id     string
		says   string
	}{
		"a method the element takes": {
			source: "export class Controller implements TableProperties<string> {\n\tonSort(): void {}\n}\n" +
				"export const controller: TableProperties<string> = new Controller();\n" +
				"export const page = <Table {...controller} />;\n",
			span: "{...controller}", id: "prototypeMethod", says: "the prototype of 'Controller' can hold",
		},
		"an accessor holding a callback the element takes": {
			source: "export class Controller {\n\tget onSort(): () => void {\n\t\treturn () => undefined;\n\t}\n}\n" +
				"export const controller: TableProperties<string> = new Controller();\n" +
				"export const page = <Table {...controller} />;\n",
			span: "{...controller}", id: "prototypeAccessor", says: "'Controller'",
		},
		"an accessor holding a data member the element takes": {
			source: "export class Titled {\n\tget title(): string {\n\t\treturn 'held';\n\t}\n}\n" +
				"export const titled: NoticeProperties = new Titled();\n" +
				"export const page = <Notice {...titled} />;\n",
			span: "{...titled}", id: "prototypeAccessor", says: "'Titled'",
		},
		"a value the class can be, spread elsewhere": {
			source: clickerCase + "export const page = <Notice {...notice} />;\n",
			span:   "{...notice}", id: "prototypeMethod", says: "the prototype of 'Clicker' can hold",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := elementCase + fixture.source
			result := runElementCopies(test, source, nil)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

// TestAJsxSpreadIsJudgedOnAnyElement: a JSX spread is judged for its value's own type, whatever the element's props
// hold: the member or not, by the same declaration or another, `any`, or whatever is spread. Each finding names the
// member.
func TestAJsxSpreadIsJudgedOnAnyElement(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		id     string
		says   string
	}{
		"a member the element doesn't have": {
			source: "class Stored {\n\tonStored(): void {}\n}\n" +
				"const stored: ComponentProps<'div'> & { onStored: () => void } = new Stored();\n" +
				"export const page = <div {...stored} />;\n",
			span: "{...stored}", id: "prototypeMethod", says: "'onStored'",
		},
		"a component's callback on a `div`": {
			source: "export const page = <div {...notice} />;\n",
			span:   "{...notice}", id: "prototypeMethod", says: "'icon'",
		},
		"React's callbacks on a component that doesn't take them": {
			source: "export declare function Label(properties: { title?: string }): JSX.Element;\n" +
				"declare const attributes: HTMLAttributes;\nexport const page = <Label {...attributes} />;\n",
			span: "{...attributes}", id: "prototypeMethod", says: "'onClick'",
		},
		"a member of the same name declared elsewhere": {
			source: "const clicker: { onClick?: (event: object) => void } = new Clicker();\n" +
				"export const page = <div {...clicker} />;\n",
			span: "{...clicker}", id: "prototypeMethod", says: "'onClick'",
		},
		"a member declared by the element and elsewhere, in an intersection": {
			source: "const both: ComponentProps<'div'> & { onClick?: (event: object) => void } = new Clicker();\n" +
				"export const page = <div {...both} />;\n",
			span: "{...both}", id: "prototypeMethod", says: "'onClick'",
		},
		"a member of a type parameter's constraint the element doesn't have": {
			source: "export function shown<Given extends NoticeProperties & { onStored: () => void }>(" +
				"properties: Given): JSX.Element {\n\treturn <Notice {...properties} />;\n}\n" +
				"class Stored {\n\tonStored(): void {}\n}\nexport const used = shown(new Stored());\n",
			span: "{...properties}", id: "prototypeMethod", says: "'onStored'",
		},
		"a callback of a `Record`, which nothing declares": {
			source: "class Picker {\n\tonPick(): void {}\n}\n" +
				"const recorded: Record<'onPick', () => void> = new Picker();\n" +
				"export declare function Picks(properties: Record<'onPick', () => void>): JSX.Element;\n" +
				"export const page = <Picks {...recorded} />;\n",
			span: "{...recorded}", id: "prototypeMethod", says: "'onPick'",
		},
		"an element typed `any`": {
			source: "declare const Loose: any;\nexport const page = <Loose {...notice} />;\n",
			span:   "{...notice}", id: "prototypeMethod", says: "'icon'",
		},
		"a component whose props are `any`": {
			source: "export declare function Loose(properties: any): JSX.Element;\n" +
				"export const page = <Loose {...notice} />;\n",
			span: "{...notice}", id: "prototypeMethod", says: "'icon'",
		},
		"a component whose props are whatever is spread": {
			source: "export declare function Passes<Properties extends object>(properties: Properties): " +
				"JSX.Element;\nexport const page = <Passes {...notice} />;\n",
			span: "{...notice}", id: "prototypeMethod", says: "'icon'",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := elementCase + clickerCase + fixture.source
			result := runElementCopies(test, source, nil)
			rule_testing.ExpectFindings(test, result, fixture.id)
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

// TestACallbackInAnyOtherCopyIsReported: an object literal's spread, one inside a JSX spread too, a rest, a
// destructuring assignment's rest and an `Object.assign` of a component's own props are reported.
func TestACallbackInAnyOtherCopyIsReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		says   string
	}{
		"an object literal's spread": {
			source: "export const copy = { ...notice };\n",
			span:   "...notice", says: "This spread",
		},
		"an object literal's spread inside a JSX spread": {
			source: "export const page = <Notice {...{ ...notice }} />;\n",
			span:   "...notice", says: "This spread",
		},
		"a rest": {
			source: "const { title, ...rest } = notice;\nexport const copy = { title, rest };\n",
			span:   "...rest", says: "This rest copy",
		},
		"a destructuring assignment's rest": {
			source: "let rest: object = {};\n({ ...rest } = notice);\nexport const copy = rest;\n",
			span:   "...rest", says: "This rest copy",
		},
		"an `Object.assign`": {
			source: "export const copy = Object.assign({}, notice);\n",
			span:   "notice", says: "This `Object.assign`",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := elementCase + clickerCase + fixture.source
			result := runElementCopies(test, source, nil)
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

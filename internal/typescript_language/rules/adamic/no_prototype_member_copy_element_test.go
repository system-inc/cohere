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
		"export interface HTMLAttributes extends DOMAttributes {\n\tid?: string;\n\ttitle?: string;\n}\n" +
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
// whose origins nothing proves.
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

// TestACallbackTheElementTakesIsQuiet: a JSX spread of a value isn't reported when the element's own props take each of
// its callable members from the same declarations, whoever wrote them and however the element or the type is written.
// The last two rows are the known miss: a class holding such a member on its prototype, seen as the element's props,
// does lose it.
func TestACallbackTheElementTakesIsQuiet(test *testing.T) {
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
		"the known miss, a class with a real method": {
			source: "export class Controller implements TableProperties<string> {\n\tonSort(): void {}\n}\n" +
				"export const controller: TableProperties<string> = new Controller();\n" +
				"export const page = <Table {...controller} />;\n",
		},
		"the known miss, a class with an accessor holding a callback": {
			source: "export class Controller {\n\tget onSort(): () => void {\n\t\treturn () => undefined;\n\t}\n}\n" +
				"export const controller: TableProperties<string> = new Controller();\n" +
				"export const page = <Table {...controller} />;\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runElementCopies(test, elementCase+fixture.source, fixture.more))
		})
	}
}

// TestAMemberTheElementDoesNotTakeIsReported: a JSX spread is still judged for a callable member the element's props
// lack, one they have by another declaration, alone or beside theirs, one nothing declares, and every one where the
// element's props can't be read, are `any` or are whatever is spread. A data member a class holds by an accessor is
// reported though the element takes it. Each finding names the member.
func TestAMemberTheElementDoesNotTakeIsReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		span   string
		id     string
		says   string
	}{
		"a member the element doesn't have": {
			source: "declare const stored: ComponentProps<'div'> & { onStored: () => void };\n" +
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
			source: "declare const clicker: { onClick?: (event: object) => void };\n" +
				"export const page = <div {...clicker} />;\n",
			span: "{...clicker}", id: "prototypeMethod", says: "'onClick'",
		},
		"a member declared by the element and elsewhere, in an intersection": {
			source: "declare const both: ComponentProps<'div'> & { onClick?: (event: object) => void };\n" +
				"export const page = <div {...both} />;\n",
			span: "{...both}", id: "prototypeMethod", says: "'onClick'",
		},
		"a member of a type parameter's constraint the element doesn't have": {
			source: "export function shown<Given extends NoticeProperties & { onStored: () => void }>(" +
				"properties: Given): JSX.Element {\n\treturn <Notice {...properties} />;\n}\n",
			span: "{...properties}", id: "prototypeMethod", says: "'onStored'",
		},
		"a callback of a `Record`, which nothing declares": {
			source: "declare const recorded: Record<'onPick', () => void>;\n" +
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
		"a data member a class holds by an accessor": {
			source: "export class Titled {\n\tget title(): string {\n\t\treturn 'held';\n\t}\n}\n" +
				"export const titled: NoticeProperties = new Titled();\n" +
				"export const page = <Notice {...titled} />;\n",
			span: "{...titled}", id: "prototypeAccessor", says: "'Titled'",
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

// TestAPackageBuiltOnReactReachesItsAttributesByARoadAlone: a package built on React, whose class has `get id()`, can
// name HTMLAttributes, and that alone says nothing of a `<div {...given} />`. It is reported when a value of the class
// is passed there, when the package hands over attributes the program takes, and for the package's own type.
func TestAPackageBuiltOnReactReachesItsAttributesByARoadAlone(test *testing.T) {
	test.Parallel()
	box := "import type { HTMLAttributes } from 'react';\nimport { Badge } from 'badges';\n" +
		"export const kept = Badge;\nexport function Box(own: { given: HTMLAttributes }): JSX.Element {\n" +
		"\treturn <div {...own.given} />;\n}\n"
	passing := box + "export const page = <Box given={new Badge()} />;\n"
	taking := "import { attributes } from 'badges';\n" + box + "export const page = <Box given={attributes()} />;\n"
	const boxSpan = "{...own.given}"
	for name, fixture := range map[string]struct {
		dependencies string
		source       string
		span         string
	}{
		"React its dependency, installed and imported": {dependencies: `"dependencies"`, source: box},
		"React its peer, installed and imported":       {dependencies: `"peerDependencies"`, source: box},
		"the class passed to the copy, React its dependency": {
			dependencies: `"dependencies"`, source: passing, span: boxSpan,
		},
		"the class passed to the copy, React its peer": {
			dependencies: `"peerDependencies"`, source: passing, span: boxSpan,
		},
		"attributes taken from the package, React its dependency": {
			dependencies: `"dependencies"`, source: taking, span: boxSpan,
		},
		"attributes taken from the package, React its peer": {
			dependencies: `"peerDependencies"`, source: taking, span: boxSpan,
		},
		"a type the package declares, with nothing taken": {
			dependencies: `"peerDependencies"`, span: boxSpan,
			source: "import type { BadgeProperties } from 'badges';\n" +
				"export function Box(own: { given: BadgeProperties }): JSX.Element {\n" +
				"\treturn <div {...own.given} />;\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runElementCopies(test, fixture.source, map[string]string{
				"node_modules/badges/package.json": `{ "name": "badges", "types": "index.d.ts", ` +
					fixture.dependencies + `: { "react": "19.0.0" } }`,
				"node_modules/badges/index.d.ts": "import type { HTMLAttributes } from 'react';\n" +
					"export declare class Badge {\n\tget id(): string;\n}\n" +
					"export interface BadgeProperties {\n\tid?: string;\n}\n" +
					"export declare function attributes(): HTMLAttributes;\n",
			})
			if fixture.span == "" {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "prototypeAccessor")
			expectSpans(test, fixture.source, result, fixture.span)
			expectDescriptionSays(test, result, "'Badge'")
		})
	}
}

// TestACallbackInAnyOtherCopyIsReported: only a JSX spread has an element to take a member. An object literal's spread,
// one inside a JSX spread too, a rest, a destructuring assignment's rest and an `Object.assign` of a component's own
// props are reported.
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
			source := elementCase + fixture.source
			result := runElementCopies(test, source, nil)
			rule_testing.ExpectFindings(test, result, "prototypeMethod")
			expectSpans(test, source, result, fixture.span)
			expectDescriptionSays(test, result, fixture.says)
		})
	}
}

// TestASpreadIsJudgedAgainWhenItsElementTakesLess: what an element takes is said in the component's own file, so a
// component that drops a callback has each spread onto it judged again, and one that takes it back quiets them. No file
// is read for the index, since neither verdict asks it anything.
func TestASpreadIsJudgedAgainWhenItsElementTakesLess(test *testing.T) {
	test.Parallel()
	card := func(properties string) string {
		return "import type { CardProperties } from './Properties.ts';\n" +
			"export declare function Card(properties: " + properties + "): JSX.Element;\n"
	}
	copies := newKeptCopies(test, jsxConfiguration(test), withFiles(elementDeclarations, map[string]string{
		"Properties.ts": "export interface CardProperties {\n\ttitle?: string;\n\tonPick?: () => void;\n}\n",
		"Card.tsx":      card("CardProperties"),
		"Page.tsx": "import { Card } from './Card.tsx';\nimport type { CardProperties } from './Properties.ts';\n" +
			"declare const given: CardProperties;\nexport const page = <Card {...given} />;\n",
	}))
	moved := []string{"Card.tsx", "Page.tsx"}
	copies.expect("the card takes the callback", nil, nil, nil)
	copies.write(map[string]string{"Card.tsx": card("Omit<CardProperties, 'onPick'>")})
	copies.expect("the card drops it", []string{"Page.tsx"}, none, moved)
	copies.write(map[string]string{"Card.tsx": card("CardProperties")})
	copies.expect("the card takes it back", nil, none, moved)
}

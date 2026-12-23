package adamic

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/program"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// styleCase is Adamic's probe on #bhn8acw's second ruling (w.ts): an all-optional Style that Lazy's one accessor,
// `content`, admits, as tsc accepts and as `{ ...s }.content` loses on Node, and Painted, which the same accessor
// admits further along a road.
const styleCase = `export interface Style {
	content?: string;
	color?: string;
}
export interface Painted {
	content?: string;
	size?: number;
}
export class Lazy {
	get content(): string {
		return 'content';
	}
	run(): void {}
}
`

// TestAClassReachesACopyOnlyByAWrittenRoad: step 2 of Adamic's second ruling. A program's class admits a copy's
// source type only when a site carries one of its values there, directly, through further sites or a type argument,
// or when a narrowing from `unknown` reads it there; with no such road the copy is quiet.
func TestAClassReachesACopyOnlyByAWrittenRoad(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"Adamic's probe, a site carrying a Lazy to Style": {
			source: "export const styled: Style = new Lazy();\nexport const copy = { ...styled };\n",
			spans:  []string{"...styled"},
		},
		"an argument carrying a Lazy to a Style parameter": {
			source: "export function copied(style: Style): object {\n\treturn { ...style };\n}\n" +
				"export const copy = copied(new Lazy());\n",
			spans: []string{"...style"},
		},
		"a road through a further site": {
			source: "export const first: Style = new Lazy();\nexport const second: Painted = first;\n" +
				"export function copied(painted: Painted): object {\n\treturn { ...painted };\n}\n",
			spans: []string{"...painted"},
		},
		"a road through a type argument": {
			source: "declare const lazies: Lazy[];\nexport const styles: Style[] = lazies;\n" +
				"export function copied(style: Style): object {\n\treturn { ...style };\n}\n",
			spans: []string{"...style"},
		},
		"a narrowing from a type a Lazy is carried to": {
			source: "export interface Marked extends Style {\n\tmark?: string;\n}\n" +
				"export const styled: Style = new Lazy();\n" +
				"declare function isMarked(value: Style): value is Marked;\n" +
				"export function read(value: Style): Marked {\n\tif(isMarked(value)) {\n\t\treturn value;\n\t}\n" +
				"\treturn {};\n}\n" +
				"export function copied(marked: Marked): object {\n\treturn { ...marked };\n}\n",
			spans: []string{"...marked"},
		},
		"a subclass's value the subclass at its constraints doesn't fit": {
			source: "export interface HeldStyle {\n\tcontent?: string;\n\theld?: number;\n}\n" +
				"export class Holder<Value> extends Lazy {\n\theld?: Value;\n}\n" +
				"export const styled: HeldStyle = new Holder<number>();\n" +
				"export function copied(style: HeldStyle): object {\n\treturn { ...style };\n}\n",
			spans: []string{"...style"},
		},
		"a narrowing from unknown": {
			source: "declare function isStyle(value: unknown): value is Style;\n" +
				"export function read(value: unknown): object {\n\tif(isStyle(value)) {\n\t\treturn { ...value };\n" +
				"\t}\n\treturn {};\n}\n",
			spans: []string{"...value"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := styleCase + fixture.source
			result := runAdamic(test, NoPrototypeMemberCopy, source)
			rule_testing.ExpectFindings(test, result, repeated("prototypeAccessor", len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
			expectDescriptionSays(test, result, "'Lazy'")
		})
	}
	for name, source := range map[string]string{
		"no site carrying a Lazy": "export function copied(style: Style): object {\n\treturn { ...style };\n}\n",
		"a program's generic over Lazy, which holds no Lazy": "export interface Wrapper<Value> {\n" +
			"\treadonly label: string;\n\treadonly held?: Value;\n}\n" +
			"declare const wrapped: Wrapper<Lazy>;\nexport const rewrapped: Wrapper<Style> = wrapped;\n" +
			"export function copied(style: Style): object {\n\treturn { ...style };\n}\n",
		"a site carrying a Lazy to another type": "export const painted: Painted = new Lazy();\n" +
			"export function copied(style: Style): object {\n\treturn { ...style };\n}\n",
		"a signal bag and a class with a signal getter nothing carries there": "export class TestRunStop {\n" +
			"\tget signal(): string {\n\t\treturn 'stop';\n\t}\n}\n" +
			"export interface Bag {\n\tsignal?: string;\n\tlabel?: string;\n}\n" +
			"export function copied(bag: Bag): object {\n\treturn { ...bag };\n}\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoPrototypeMemberCopy, styleCase+source))
		})
	}
}

// TestAPackagesClassReachesWhatItsPackageDeclaresOrHandsOver: a class an installed package declares can reach a type
// inside the package's own bodies, so it admits a type its package declares. A type another package declares it admits
// only where the program takes such a value from its package, or from one that depends on it, or carries the class
// there. Depending on the package that declares the type is no road, whichever way the manifest says it.
func TestAPackagesClassReachesWhatItsPackageDeclaresOrHandsOver(test *testing.T) {
	test.Parallel()
	lazyLibrary := "export declare class LazyResult {\n\tget content(): string;\n}\n"
	shape := "export interface Shape {\n\tcontent?: string;\n\tcolor?: string;\n}\n"
	copying := "import type { LazyResult } from 'lazy-lib';\nimport type { Shape } from 'style-lib';\n" +
		"export type Held = LazyResult;\n" +
		"export function copied(shape: Shape): object {\n\treturn { ...shape };\n}\n"
	// handing is lazy-lib, whose manifest has dependencies, handing something over by what it declares, and source
	// taking it.
	handing := func(dependencies string, declared string, source string) map[string]string {
		return map[string]string{
			"node_modules/lazy-lib/package.json": `{ "name": "lazy-lib", "types": "index.d.ts"` + dependencies + ` }`,
			"node_modules/lazy-lib/index.d.ts": "import type { Shape } from 'style-lib';\n" + lazyLibrary +
				declared,
			"node_modules/style-lib/package.json": `{ "name": "style-lib", "types": "index.d.ts" }`,
			"node_modules/style-lib/index.d.ts":   shape + "export interface Holder<Value> {\n\theld: Value;\n}\n",
			"Case.ts":                             source + copying,
		}
	}
	dependency := `, "dependencies": { "style-lib": "1.0.0" }`
	peer := `, "peerDependencies": { "style-lib": "1.0.0" }`
	shaped := "export declare function shaped(): Shape;\n"
	taking := "import { shaped } from 'lazy-lib';\nexport const taken = shaped();\n"
	for name, fixture := range map[string]struct {
		files    map[string]string
		reported bool
	}{
		"a type its own package declares": {
			files: map[string]string{
				"node_modules/lazy-lib/package.json": `{ "name": "lazy-lib", "types": "index.d.ts" }`,
				"node_modules/lazy-lib/index.d.ts":   lazyLibrary + shape,
				"Case.ts": "import type { LazyResult, Shape } from 'lazy-lib';\nexport type Held = LazyResult;\n" +
					"export function copied(shape: Shape): object {\n\treturn { ...shape };\n}\n",
			},
			reported: true,
		},
		"a type a package it depends on declares":      {files: handing(dependency, shaped, "")},
		"a type a package it wants as a peer declares": {files: handing(peer, shaped, "")},
		"a type of another package's, its own manifest unread": {
			files: withFiles(handing("", shaped, ""), map[string]string{
				"node_modules/lazy-lib/package.json": `{ "name": "lazy-lib", "types": "index.d.ts", `,
			}),
		},
		"a dependency's type, by a value the program takes from it": {
			files: handing(dependency, shaped, taking), reported: true,
		},
		"a peer's type, by a value the program takes from it": {
			files: handing(peer, shaped, taking), reported: true,
		},
		"by a value it exports": {
			files: handing(peer, "export declare const kept: { shape?: Shape };\n",
				"import { kept } from 'lazy-lib';\nexport const taken = kept.shape;\n"),
			reported: true,
		},
		"by what it calls a callback with": {
			files: handing(peer, "export declare function each(visit: (shape: Shape) => void): void;\n",
				"import { each } from 'lazy-lib';\neach((shape) => void shape);\n"),
			reported: true,
		},
		"by a promise of one": {
			files: handing(peer, "export declare function later(): Promise<Shape | undefined>;\n",
				"import { later } from 'lazy-lib';\nexport const taken = later();\n"),
			reported: true,
		},
		"by a third package's generic holding one": {
			files: handing(peer, "export declare function holding(): import('style-lib').Holder<Shape>;\n",
				"import { holding } from 'lazy-lib';\nexport const taken = holding();\n"),
			reported: true,
		},
		"by a site of the program that carries the class there": {
			files: handing(peer, "", "import { LazyResult as Result } from 'lazy-lib';\n"+
				"import type { Shape as Shown } from 'style-lib';\nexport const shown: Shown = new Result();\n"),
			reported: true,
		},
		"by the package that declares the type, which knows nothing of the class": {
			files: withFiles(handing(peer, "", "import { made } from 'style-lib';\nexport const taken = made();\n"),
				map[string]string{
					"node_modules/style-lib/index.d.ts": shape + "export declare function made(): Shape;\n",
				}),
		},
		// The copy at the root loads first and depends on nothing; the one outer holds depends on lazy-lib.
		"by a package whose dependency, installed twice, depends on it by its second copy": {
			files: withFiles(handing(peer, "", "import { outer } from 'outer';\nexport const taken = outer();\n"+
				"import type { Middle } from 'middle';\nexport type Kept = Middle;\n"), map[string]string{
				"node_modules/outer/package.json": `{ "name": "outer", "types": "index.d.ts", ` +
					`"dependencies": { "middle": "2.0.0" } }`,
				"node_modules/outer/index.d.ts": "export type { Middle } from 'middle';\n" +
					"export declare function outer(): import('style-lib').Shape;\n",
				"node_modules/outer/node_modules/middle/package.json": `{ "name": "middle", ` +
					`"version": "2.0.0", "types": "index.d.ts", "dependencies": { "lazy-lib": "1.0.0" } }`,
				"node_modules/outer/node_modules/middle/index.d.ts": "export type Middle = 'second';\n",
				"node_modules/middle/package.json": `{ "name": "middle", "version": "1.0.0", ` +
					`"types": "index.d.ts" }`,
				"node_modules/middle/index.d.ts": "export type Middle = 'first';\n",
			}),
			reported: true,
		},
		"a type the package handing it over declares, which the class's knows nothing of": {
			files: map[string]string{
				"node_modules/lazy-lib/package.json": `{ "name": "lazy-lib", "types": "index.d.ts" }`,
				"node_modules/lazy-lib/index.d.ts":   lazyLibrary,
				"node_modules/outer/package.json": `{ "name": "outer", "types": "index.d.ts", ` +
					`"dependencies": { "lazy-lib": "1.0.0" } }`,
				"node_modules/outer/index.d.ts": shape + "export declare function outer(): Shape;\n",
				"Case.ts": "import { LazyResult } from 'lazy-lib';\nimport { outer } from 'outer';\n" +
					"export const held = LazyResult;\nexport const copy = { ...outer() };\n",
			},
		},
		"by a package whose manifest can't be read, which may depend on it": {
			files: withFiles(handing(peer, "", "import { outer } from 'outer';\nexport const taken = outer();\n"),
				map[string]string{
					"node_modules/outer/package.json": `{ "name": "outer", "types": "index.d.ts", `,
					"node_modules/outer/index.d.ts":   "export declare function outer(): import('style-lib').Shape;\n",
				}),
			reported: true,
		},
		"postcss's LazyResult and React's CSSProperties, a type no package of its names": {
			files: map[string]string{
				"node_modules/lazy-lib/package.json": `{ "name": "lazy-lib", "types": "index.d.ts", ` +
					`"dependencies": { "picocolors": "1.0.0" } }`,
				"node_modules/lazy-lib/index.d.ts":    lazyLibrary,
				"node_modules/style-lib/package.json": `{ "name": "style-lib", "types": "index.d.ts" }`,
				"node_modules/style-lib/index.d.ts":   shape,
				"Case.ts":                             copying,
			},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamicIn(test, NoPrototypeMemberCopy, fixture.files, "Case.ts")
			if !fixture.reported {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "prototypeAccessor")
			expectDescriptionSays(test, result, "'LazyResult'")
		})
	}
}

// TestAPackagesTypesAreItsOwn: a `@types/` package is the package it types, and no other.
func TestAPackagesTypesAreItsOwn(test *testing.T) {
	test.Parallel()
	if !isSamePackage("@types/react", "react") || !isSamePackage("react", "@types/react") {
		test.Error("`@types/react` and `react` are told apart")
	}
	if isSamePackage("@types/react", "react-dom") || isSamePackage("@example/react", "react") {
		test.Error("two packages are taken for one")
	}
}

// reactDeclarations stand in for React's own package: its wrappers, which a props origin's references may pass through,
// and a JSX namespace whose `div` takes any props.
var reactDeclarations = map[string]string{
	"node_modules/@types/react/package.json": `{ "name": "@types/react", "types": "index.d.ts" }`,
	"node_modules/@types/react/index.d.ts": "export declare function memo<Properties>(component: " +
		"(properties: Properties) => JSX.Element): (properties: Properties) => JSX.Element;\n" +
		"export declare function forwardRef<Properties>(component: (properties: Properties, reference: unknown) => " +
		"JSX.Element): (properties: Properties) => JSX.Element;\n",
	"jsx.d.ts": "declare namespace JSX {\n\tinterface Element {}\n\tinterface ElementChildrenAttribute {\n" +
		"\t\tchildren: {};\n\t}\n\tinterface IntrinsicElements {\n\t\tdiv: Record<string, unknown>;\n\t}\n}\n",
}

// runAdamicJsx runs the rule over Case.tsx under Adamic's options with JSX preserved, beside React's stand-in.
func runAdamicJsx(test *testing.T, source string) rule_testing.Result {
	test.Helper()
	files := map[string]string{"Case.tsx": source}
	for name, contents := range reactDeclarations {
		files[name] = contents
	}
	expectSteadyParts(test, NoPrototypeMemberCopy.Name, files, jsxConfiguration(test))
	expectKeptFindings(test, NoPrototypeMemberCopy.Name, files, jsxConfiguration(test))
	return rule_testing.RunTypedFilesWithSetup(test, NoPrototypeMemberCopy, files, "Case.tsx",
		func(directory string) {
			writeAdamicSupport(test)(directory)
			writeJsxConfiguration(test, directory)
		})
}

// jsxConfiguration is Adamic's options with JSX preserved and .tsx files included.
func jsxConfiguration(test *testing.T) string {
	test.Helper()
	configuration := strings.Replace(adamicConfiguration, `"include": ["**/*.ts"]`,
		`"include": ["**/*.ts", "**/*.tsx"]`, 1)
	configuration = strings.Replace(configuration, `"strict": true,`, `"strict": true,
		"jsx": "preserve",`, 1)
	if !strings.Contains(configuration, `"jsx"`) || !strings.Contains(configuration, `**/*.tsx`) {
		test.Fatal("adamicConfiguration no longer reads as this setup expects")
	}
	return configuration
}

// writeJsxConfiguration writes jsxConfiguration into directory's tsconfig.json.
func writeJsxConfiguration(test *testing.T, directory string) {
	test.Helper()
	path := filepath.Join(directory, "tsconfig.json")
	if writeError := os.WriteFile(path, []byte(jsxConfiguration(test)), 0o644); writeError != nil {
		test.Fatal(writeError)
	}
}

// propertiesCase is a component's props, holding a callback a class's prototype could supply, and a holder of a value
// seen through an interface.
const propertiesCase = `import { memo } from 'react';
export interface MomentLikeInterface {
	next(): number;
}
export class Moment implements MomentLikeInterface {
	#at = 1;
	next(): number {
		return this.#at;
	}
}
export const seen: MomentLikeInterface = new Moment();
export interface CardProperties {
	title: string;
	onCopy?: () => void;
}
export interface Holder {
	inner: MomentLikeInterface;
}
`

// TestAPropsOriginIsDecidedByReferences: origin 1 of Adamic's second ruling. A function's first parameter is plain
// when every reference to the function renders it, as a JSX tag or through React's memo, or names it in an import, an
// export or a type, and none calls it; only the props object is plain, never a field of it. A JSX spread is a copy.
func TestAPropsOriginIsDecidedByReferences(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"a component's rest and its JSX spread": "function Card({ title, ...rest }: CardProperties): JSX.Element {\n" +
			"\treturn <div title={title} {...rest} />;\n}\n" +
			"export const page = <Card title=\"t\" onCopy={() => undefined} />;\n",
		"a component through memo": "const Memo = memo(function Inner(properties: CardProperties): JSX.Element {\n" +
			"\treturn <div {...properties} />;\n});\nexport const page = <Memo title=\"t\" />;\n",
		"an exported component rendered, named in a type": "export function Shown(properties: CardProperties): " +
			"JSX.Element {\n\treturn <div {...properties} />;\n}\n" +
			"export type ShownProperties = Parameters<typeof Shown>[0];\nexport const page = <Shown title=\"t\" />;\n",
		"a JSX spread of a literal": "export const page = <div {...{ next: () => 1 }} />;\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamicJsx(test, propertiesCase+source))
		})
	}
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"a helper called directly": {
			source: "export function render(row: CardProperties): object {\n\treturn { ...row };\n}\n" +
				"export const rendered = render({ title: 't' });\n",
			spans: []string{"...row"},
		},
		"a component also called directly": {
			source: "export function Card(properties: CardProperties): JSX.Element {\n" +
				"\treturn <div {...properties} />;\n}\nexport const page = <Card title=\"t\" />;\n" +
				"export const called = Card({ title: 't' });\n",
			spans: []string{"{...properties}"},
		},
		"a component passed as a value": {
			source: "export function Card(properties: CardProperties): JSX.Element {\n" +
				"\treturn <div {...properties} />;\n}\nexport const page = <Card title=\"t\" />;\n" +
				"export const listed = [Card];\n",
			spans: []string{"{...properties}"},
		},
		"a function only exported, never rendered": {
			source: "export function Card(properties: CardProperties): JSX.Element {\n" +
				"\treturn <div {...properties} />;\n}\n",
			spans: []string{"{...properties}"},
		},
		"a field of the props": {
			source: "function Wrapped(properties: Holder): JSX.Element {\n" +
				"\treturn <div {...properties.inner} />;\n}\n" +
				"export const page = <Wrapped inner={seen} />;\n",
			spans: []string{"{...properties.inner}"},
		},
		"a JSX spread of a value seen through an interface": {
			source: "export const page = <div {...seen} />;\n",
			spans:  []string{"{...seen}"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := propertiesCase + fixture.source
			result := runAdamicJsx(test, source)
			rule_testing.ExpectFindings(test, result, repeated("prototypeMethod", len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
		})
	}
}

// TestAJsxAttributeCarriesItsValueToItsProperty: an attribute's value goes into the prop it names and a spread's into
// the props whole, so a class handed to a component reaches the type its prop is declared with.
func TestAJsxAttributeCarriesItsValueToItsProperty(test *testing.T) {
	test.Parallel()
	shown := "export function Shown(properties: { style: Style }): JSX.Element {\n" +
		"\treturn <div {...properties.style} />;\n}\n"
	for name, fixture := range map[string]struct {
		source   string
		reported bool
	}{
		"an attribute": {
			source:   shown + "export const page = <Shown style={new Lazy()} />;\n",
			reported: true,
		},
		"a spread": {
			source: "export function Whole(properties: Style): JSX.Element {\n" +
				"\treturn <div>{properties.color}</div>;\n}\n" +
				"export const page = <Whole {...new Lazy()} />;\n" +
				"export function copied(style: Style): object {\n\treturn { ...style };\n}\n",
			reported: true,
		},
		"an attribute given a plain style": {
			source: shown + "export const page = <Shown style={{ color: 'red' }} />;\n" +
				"export const lazy = new Lazy();\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamicJsx(test, styleCase+fixture.source)
			if !fixture.reported {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, "prototypeAccessor")
			expectDescriptionSays(test, result, "'Lazy'")
		})
	}
}

// TestAPlainOriginOfRoundTwoIsQuiet: origins 3 to 6 of Adamic's second ruling. Lib's fresh-object functions by
// declaration, an element or a field of a module's own record only ever read whose initializers are plain, and a
// parameter of a function the program alone calls with plain arguments there, through another such parameter too.
func TestAPlainOriginOfRoundTwoIsQuiet(test *testing.T) {
	test.Parallel()
	for name, source := range map[string]string{
		"lib's getOwnPropertyDescriptor": "const descriptor = Object.getOwnPropertyDescriptor(seen, 'next');\n" +
			"export const copy = { ...descriptor };\n",
		"a record's element and field": "const handlers = {\n\tfirst: { label: 'first', run: () => 1 },\n" +
			"\tsecond: { label: 'second', run: () => 2 },\n};\ndeclare const key: 'first' | 'second';\n" +
			"export const element = { ...handlers[key] };\nexport const field = { ...handlers.first };\n",
		"a record field whose own initializer is plain": "const holder = {\n\tplain: { next: () => 1 },\n" +
			"\theld: seen,\n};\nexport const field = { ...holder.plain };\n",
		"a parameter the program alone calls with literals": "function merged(options: MomentLikeInterface): " +
			"object {\n\treturn { ...options };\n}\n" +
			"function outer(options: MomentLikeInterface): object {\n\treturn merged(options);\n}\n" +
			"export const result = merged({ next: () => 1 });\nexport const chained = outer({ next: () => 2 });\n",
		"a parameter's plain default": "function defaulted(options: MomentLikeInterface = { next: () => 1 }): " +
			"object {\n\treturn { ...options };\n}\nexport const result = defaulted();\n",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			rule_testing.ExpectClean(test, runAdamic(test, NoPrototypeMemberCopy, prototypeCopyCase+source))
		})
	}
}

// TestAnOriginOfRoundTwoThatFailsItsConditionIsReported: each condition of origins 4 to 6 refused, the record
// exported, passed as a value, written, or holding an element that isn't plain, a field read whose own initializer
// isn't, and a parameter of an exported function, of one called with a value seen through an interface, of one passed
// as a value, and of one whose recursive call passes its own parameter back.
func TestAnOriginOfRoundTwoThatFailsItsConditionIsReported(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		spans  []string
	}{
		"an exported record": {
			source: "export const handlers = { first: { run: () => 1 } };\n" +
				"export const copy = { ...handlers.first };\n",
			spans: []string{"...handlers.first"},
		},
		"a record passed as a value": {
			source: "const handlers = { first: { run: () => 1 } };\nexport const keys = Object.keys(handlers);\n" +
				"export const copy = { ...handlers.first };\n",
			spans: []string{"...handlers.first"},
		},
		"a record written": {
			source: "const handlers = { first: { run: () => 1 } };\nhandlers.first = { run: () => 2 };\n" +
				"export const copy = { ...handlers.first };\n",
			spans: []string{"...handlers.first"},
		},
		"a record's element with one element not plain": {
			source: "const handlers = { first: { next: () => 1 }, second: seen };\n" +
				"declare const key: 'first' | 'second';\nexport const copy = { ...handlers[key] };\n",
			spans: []string{"...handlers[key]"},
		},
		"a record's field whose initializer isn't plain": {
			source: "const holder = { plain: { next: () => 1 }, held: seen };\n" +
				"export const copy = { ...holder.held };\n",
			spans: []string{"...holder.held"},
		},
		"an exported function's parameter": {
			source: "export function merged(options: MomentLikeInterface): object {\n\treturn { ...options };\n}\n" +
				"export const result = merged({ next: () => 1 });\n",
			spans: []string{"...options"},
		},
		"a parameter called with a value seen through an interface": {
			source: "function merged(options: MomentLikeInterface): object {\n\treturn { ...options };\n}\n" +
				"export const result = merged(seen);\n",
			spans: []string{"...options"},
		},
		"a function passed as a value": {
			source: "function merged(options: MomentLikeInterface): object {\n\treturn { ...options };\n}\n" +
				"export const handler = merged;\n",
			spans: []string{"...options"},
		},
		"a recursive call passing its own parameter back": {
			source: "function looped(options: MomentLikeInterface, count: number): object {\n" +
				"\treturn count > 0 ? looped(options, count - 1) : { ...options };\n}\n" +
				"export const result = looped({ next: () => 1 }, 2);\n",
			spans: []string{"...options"},
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			source := prototypeCopyCase + fixture.source
			result := runAdamic(test, NoPrototypeMemberCopy, source)
			rule_testing.ExpectFindings(test, result, repeated("prototypeMethod", len(fixture.spans))...)
			expectSpans(test, source, result, fixture.spans...)
		})
	}
}

// inferredCallbacks hands generic functions and components callbacks whose parameters are inferred from the call or
// the element, in a file the copy never imports: asked for before the call or element is resolved, a callback's type
// would fix its parameter before inference, and the file's check would then read an error type.
const inferredCallbacks = `declare function made<Value>(options: { value: Value; done: (result: Value) => void }): void;
made({ value: 1, done: function(result) {
	const counted: number = result;
	void counted;
} });
declare function Form<Value>(properties: { value: Value; onDone: (result: Value) => void }): JSX.Element;
export const form = <Form value={1} onDone={function(result) {
	const counted: number = result;
	void counted;
}} />;
declare const operation: { readonly input: { title: string } };
declare function Run<Operation extends { readonly input: unknown }>(properties: {
	operation: Operation;
	onSuccess: (result: Operation['input']) => void;
	children: (form: Operation['input']) => unknown;
}): JSX.Element;
export const run = <Run operation={operation} onSuccess={function(result) {
	const titled: string = result.title;
	void titled;
}}>{function(form) {
	return form.title;
}}</Run>;
`

// TestTheFlowIndexLeavesTheTypeVerdictClean: building the flow index reads every slot of every file of the program,
// another file's inferred callbacks among them, and after the walk that file's semantic diagnostics hold no error, so
// the type check reads the same verdict whether this rule's index was built first or not.
//
// This row has never gone red. The flicker it stands for was seen only in a house's census, a no-unsafe-argument
// "error typed" in 1 to 3 of every 6 runs, while the index asked contextual types; this fixture stays clean with that
// mutant planted again, on one checker and on two over twenty runs. So it is no guard against the flicker, whose proof
// is the census: what it pins is that reading the whole of a file of inferred callbacks leaves that file clean.
func TestTheFlowIndexLeavesTheTypeVerdictClean(test *testing.T) {
	test.Parallel()
	directory := test.TempDir()
	writeAdamicSupport(test)(directory)
	writeJsxConfiguration(test, directory)
	files := map[string]string{
		"Case.ts": styleCase + "export const styled: Style = new Lazy();\n" +
			"export function copied(style: Style): object {\n\treturn { ...style };\n}\n",
		"Other.tsx": inferredCallbacks,
		"jsx.d.ts":  reactDeclarations["jsx.d.ts"],
	}
	for name, contents := range files {
		if writeError := os.WriteFile(filepath.Join(directory, name), []byte(contents), 0o644); writeError != nil {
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
	var caseFirst []*ast.SourceFile
	for _, file := range graph.ProjectFiles() {
		if strings.HasSuffix(file.FileName().AsString(), "/Case.ts") {
			caseFirst = append([]*ast.SourceFile{file}, caseFirst...)
			continue
		}
		caseFirst = append(caseFirst, file)
	}
	walked, walkError := graph.Walk(context.Background(), caseFirst,
		[]rule.Entry{rule_testing.EntryOf(test, NoPrototypeMemberCopy)})
	if walkError != nil {
		test.Fatalf("walking: %v", walkError)
	}
	if len(walked.Diagnostics) != 1 {
		test.Fatalf("the rule reported %d findings, want the one copy, so the index was never built",
			len(walked.Diagnostics))
	}
	for _, file := range graph.ProjectFiles() {
		if !strings.HasSuffix(file.FileName().AsString(), "/Other.tsx") {
			continue
		}
		for _, diagnostic := range graph.Program.GetSemanticDiagnostics(context.Background(), file) {
			test.Errorf("after the walk the file has TS%d: %s", diagnostic.Code(), diagnostic.String())
		}
		return
	}
	test.Fatal("Other.tsx is not among the program's files, so nothing was checked")
}

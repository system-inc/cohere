package adamic

import (
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// carrierPackage is an installed package whose Carrier holds `cause`, `reason` and `name` as accessors, as Adamic's
// probe on #bhn8acw has it, with the declarations a row gives it beside the class.
func carrierPackage(declarations string) map[string]string {
	return map[string]string{
		"node_modules/pack/package.json": `{ "name": "pack", "types": "index.d.ts" }`,
		"node_modules/pack/index.d.ts": "export declare class Carrier {\n\tget cause(): string;\n" +
			"\tget reason(): string;\n\tget name(): string;\n}\n" +
			"export declare function unrelated(): number;\n" + declarations,
	}
}

// withFiles is files with more added.
func withFiles(files map[string]string, more map[string]string) map[string]string {
	joined := map[string]string{}
	for name, contents := range files {
		joined[name] = contents
	}
	for name, contents := range more {
		joined[name] = contents
	}
	return joined
}

// expectCarried runs the rule over Case.ts of files and expects one finding, naming class, or none when class is "".
func expectCarried(test *testing.T, files map[string]string, class string) {
	test.Helper()
	result := runAdamicIn(test, NoPrototypeMemberCopy, files, "Case.ts")
	if class == "" {
		rule_testing.ExpectClean(test, result)
		return
	}
	rule_testing.ExpectFindings(test, result, "prototypeAccessor")
	expectDescriptionSays(test, result, "'"+class+"'")
}

// failureCase imports from pack, so its Carrier is a class of the program, and declares a failure of its own.
const failureCase = "import { unrelated } from 'pack';\nexport const count = unrelated();\n" +
	"export interface Failure {\n\ttype: string;\n\treason?: string;\n}\n"

// TestALibraryWrapperIsReadThroughToItsArguments: item 4 of Adamic's third ruling on #bhn8acw. A type the default
// library's generic makes is declared where its arguments are, so `Omit<Failure, 'type'>` of a program's Failure is no
// type a package names, and one of a package's own is.
func TestALibraryWrapperIsReadThroughToItsArguments(test *testing.T) {
	test.Parallel()
	shape := "export interface Shape {\n\ttype: string;\n\treason?: string;\n}\n"
	for name, fixture := range map[string]struct {
		declarations string
		source       string
		class        string
	}{
		"Adamic's probe, an Omit of the program's own type": {
			source: "export function wrapped(failure: Omit<Failure, 'type'>): object {\n\treturn { ...failure };\n}\n",
		},
		"a Partial of an Omit of the program's own type": {
			source: "export function wrapped(failure: Partial<Omit<Failure, 'type'>>): object {\n" +
				"\treturn { ...failure };\n}\n",
		},
		"an Omit of a type the class's package declares": {
			declarations: shape,
			source: "import type { Shape } from 'pack';\n" +
				"export function wrapped(failure: Omit<Shape, 'type'>): object {\n\treturn { ...failure };\n}\n",
			class: "Carrier",
		},
		"an alias of an array a site carries a program's class to": {
			source: "export class Late {\n\tget reason(): string {\n\t\treturn 'late';\n\t}\n}\n" +
				"export interface Reason {\n\treason?: string;\n}\nexport type Reasons = Reason[];\n" +
				"export const late: Reasons = [new Late()];\nexport const copies = late.map(copied);\n" +
				"function copied(reason: Reason): object {\n\treturn { ...reason };\n}\n",
			class: "Late",
		},
		"an Omit a site carries a program's class to": {
			source: "export class Late {\n\tget reason(): string {\n\t\treturn 'late';\n\t}\n}\n" +
				"export const late: Omit<Failure, 'type'> = new Late();\nexport const copy = { ...late };\n",
			class: "Late",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, withFiles(carrierPackage(fixture.declarations), map[string]string{
				"Case.ts": failureCase + fixture.source,
			}), fixture.class)
		})
	}
}

// TestALibraryInterfaceAPackageMakesGenericIsNoContainer: a package may declare one of the default library's
// interfaces again with a type parameter of its own, as `@cloudflare/workers-types` does Request and RequestInit. Two
// such interfaces with the same argument are two types, so a value carried to one is not carried to the other, and one
// with two arguments is one type, as workers-types' `fetch` takes a RequestInit of another argument than a program's.
func TestALibraryInterfaceAPackageMakesGenericIsNoContainer(test *testing.T) {
	test.Parallel()
	host := map[string]string{
		"node_modules/host/package.json": `{ "name": "host", "types": "index.d.ts" }`,
		"node_modules/host/index.d.ts": "export interface Host {\n\tzone?: string;\n}\ndeclare global {\n" +
			"\tinterface ErrorOptions<Extra = Host> {\n\t\textra?: Extra;\n\t}\n" +
			"\tinterface PropertyDescriptor<Extra = Host> {\n\t\textra?: Extra;\n\t}\n}\n",
	}
	late := "import type { Host } from 'host';\nexport type Hosted = Host;\n" +
		"export class Late {\n\tget cause(): string {\n\t\treturn 'late';\n\t}\n" +
		"\tget value(): string {\n\t\treturn 'late';\n\t}\n}\n" +
		"export function copied(options: ErrorOptions): object {\n\treturn { ...options };\n}\n"
	for name, fixture := range map[string]struct {
		source string
		class  string
	}{
		"a class carried to the other interface": {
			source: late + "export const given: PropertyDescriptor = new Late();\n",
		},
		"a class carried to the interface copied": {
			source: late + "export const given: ErrorOptions = new Late();\n",
			class:  "Late",
		},
		"a class carried to the interface copied under another argument": {
			source: late + "export interface Other {\n\tregion?: string;\n}\n" +
				"export const given: ErrorOptions<Other> = new Late();\n",
			class: "Late",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, withFiles(host, map[string]string{"Case.ts": fixture.source}), fixture.class)
		})
	}
}

// TestAPackageClassHandedOverUnderALibraryType: item 4 of Adamic's third ruling on #bhn8acw. The default library is no
// package's dependency, but a package can hand over a class of its own, or of a package it depends on, under one of
// its types: a call's result, a value or a property read, or a callback's parameter. With no such value taken, and no
// site carrying one, the type is quiet. ErrorOptions stands in for ResponseInit, which needs the DOM library.
func TestAPackageClassHandedOverUnderALibraryType(test *testing.T) {
	test.Parallel()
	copied := "export function copied(options: ErrorOptions): object {\n\treturn { ...options };\n}\n"
	// A global the package declares, as workers-types does `fetch`, and a test's stand-in for it that copies what it
	// is called with.
	askGlobal := "declare global {\n\tfunction ask(options: ErrorOptions): void;\n}\n"
	stubbed := "globalThis.ask = function(options: ErrorOptions) {\n\tvoid { ...options };\n};\n"
	for name, fixture := range map[string]struct {
		declarations string
		more         map[string]string
		source       string
		class        string
	}{
		"Adamic's probe, a call's result": {
			declarations: "export declare function defaults(): ErrorOptions;\n",
			source:       "import { defaults } from 'pack';\nexport const copy = { ...defaults() };\n",
			class:        "Carrier",
		},
		"Adamic's probe, a callback's parameter": {
			declarations: "export declare function each(callback: (options: ErrorOptions) => void): void;\n",
			source:       "import { each } from 'pack';\neach(function(given) {\n\tvoid { ...given };\n});\n",
			class:        "Carrier",
		},
		"a promised result, awaited and copied elsewhere": {
			declarations: "export declare function load(): Promise<ErrorOptions>;\n",
			source:       "import { load } from 'pack';\nexport const loaded = await load();\n" + copied,
			class:        "Carrier",
		},
		"a property read": {
			declarations: "export interface Settings {\n\treadonly options: ErrorOptions;\n}\n" +
				"export declare function settings(): Settings;\n",
			source: "import { settings } from 'pack';\nexport const read = settings().options;\n" + copied,
			class:  "Carrier",
		},
		"a property taken by a pattern": {
			declarations: "export interface Settings {\n\treadonly options: ErrorOptions;\n}\n" +
				"export declare function settings(): Settings;\n",
			source: "import { settings } from 'pack';\nexport const { options: read } = settings();\n" + copied,
			class:  "Carrier",
		},
		"a value the package exports": {
			declarations: "export declare const standard: ErrorOptions;\n",
			source:       "import { standard } from 'pack';\nexport const read = [standard];\n" + copied,
			class:        "Carrier",
		},
		"a value read out of the package's own generic": {
			declarations: "export interface Held<Value> {\n\treadonly value: Value;\n}\n" +
				"export declare function held(): Held<ErrorOptions>;\n",
			source: "import { held } from 'pack';\nexport const read = held().value;\n" + copied,
			class:  "Carrier",
		},
		"a callback in the package's own options": {
			declarations: "export interface Hooks {\n\tonError?: (options: ErrorOptions) => void;\n}\n" +
				"export declare function hook(hooks: Hooks): void;\n",
			source: "import { hook } from 'pack';\nhook({ onError(given) {\n\tvoid { ...given };\n} });\n",
			class:  "Carrier",
		},
		"a callback assigned to the package's property": {
			declarations: "export interface Source {\n\tonerror: ((options: ErrorOptions) => void) | null;\n}\n" +
				"export declare const source: Source;\n",
			source: "import { source } from 'pack';\nsource.onerror = function(given) {\n\tvoid { ...given };\n};\n",
			class:  "Carrier",
		},
		"a callback a method of the package's takes": {
			declarations: "export interface Source {\n\ton(callback: (options: ErrorOptions) => void): void;\n}\n" +
				"export declare const source: Source;\n",
			source: "import { source } from 'pack';\nsource.on(function(given) {\n\tvoid { ...given };\n});\n",
			class:  "Carrier",
		},
		"a function written over a method of the package's": {
			declarations: "export interface Source {\n\thandle(options: ErrorOptions): void;\n}\n" +
				"export declare const source: Source;\n",
			source: "import { source } from 'pack';\nsource.handle = function(given) {\n\tvoid { ...given };\n};\n",
			class:  "Carrier",
		},
		"a function written over a global, called by the program with a class's value": {
			declarations: askGlobal,
			source: stubbed + "export class Late {\n\tget cause(): string {\n\t\treturn 'late';\n\t}\n}\n" +
				"ask(new Late());\n",
			class: "Late",
		},
		"a function written over a global, called with no class's value": {
			declarations: askGlobal,
			source:       stubbed + "ask({ cause: 'plain' });\n",
		},
		"a function written over a global through a binding of the global object": {
			declarations: askGlobal,
			source:       "const root = globalThis;\nroot.ask = function() {};\n" + copied,
		},
		"a function written over a global through an intersection holding the global object": {
			declarations: askGlobal + "declare global {\n\tvar host: { label: string } & typeof globalThis;\n}\n",
			source:       "host.ask = function() {};\n" + copied,
		},
		"a function written over a global through a cast": {
			declarations: askGlobal,
			source:       "(globalThis as Pick<typeof globalThis, 'ask'>).ask = function() {};\n" + copied,
		},
		"a value handed over, then carried to the program's own type": {
			declarations: "export declare function defaults(): ErrorOptions;\n",
			source: "import { defaults } from 'pack';\nexport interface Mine {\n\tcause?: unknown;\n}\n" +
				"export function copiedMine(mine: Mine): object {\n\treturn { ...mine };\n}\n" +
				"export const copy = copiedMine(defaults());\n",
			class: "Carrier",
		},
		"a class of a package the one handing it over depends on": {
			more: map[string]string{
				"node_modules/outer/package.json": `{ "name": "outer", "types": "index.d.ts", ` +
					`"dependencies": { "pack": "1.0.0" } }`,
				"node_modules/outer/index.d.ts": "export declare function defaults(): ErrorOptions;\n",
			},
			source: "import { defaults } from 'outer';\nexport const copy = { ...defaults() };\n",
			class:  "Carrier",
		},
		"a site of the program carrying the class there": {
			source: "import { Carrier } from 'pack';\nexport const options: ErrorOptions = new Carrier();\n" + copied,
			class:  "Carrier",
		},
		"Adamic's probe, a package only asked for a number": {
			source: copied,
		},
		"a function that hands one over, never called": {
			declarations: "export declare function defaults(): ErrorOptions;\n",
			source:       copied,
		},
		"a value from a package that doesn't depend on the class's": {
			more: map[string]string{
				"node_modules/other/package.json": `{ "name": "other", "types": "index.d.ts" }`,
				"node_modules/other/index.d.ts":   "export declare function defaults(): ErrorOptions;\n",
			},
			source: "import { defaults } from 'other';\nexport const copy = { ...defaults() };\n",
		},
		"a value the program gave the package, handed back": {
			declarations: "export declare function same<Value extends ErrorOptions>(value: Value): Value;\n",
			source: "import { same } from 'pack';\nexport function copied(options: ErrorOptions): object {\n" +
				"\treturn { ...same(options) };\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, withFiles(withFiles(carrierPackage(fixture.declarations), fixture.more),
				map[string]string{"Case.ts": failureCase + fixture.source}), fixture.class)
		})
	}
}

// entityCase is two entities' types made by one generic, as a schema's output is, and a class whose accessor each
// admits.
const entityCase = `export type Flattened<ObjectType> = { [Key in keyof ObjectType]: ObjectType[Key] };
export interface MetricFields {
	id: string;
	total?: number;
}
export interface ProductFields {
	id: string;
	label?: string;
}
export type Metric = Flattened<MetricFields & { kind?: string }>;
export class Context {
	get id(): string {
		return 'context';
	}
}
`

// TestAGenericNamedApartByItsArguments: item 5 of Adamic's third ruling on #bhn8acw. A generic type is named by its
// declaration and its arguments, so a road to one entity's type is no road to another's, and one with a free type
// parameter in its arguments joins every instantiation.
func TestAGenericNamedApartByItsArguments(test *testing.T) {
	test.Parallel()
	narrowed := "declare function isMetric(value: unknown): value is Flattened<MetricFields>;\n" +
		"export function read(value: unknown): Flattened<MetricFields> | undefined {\n" +
		"\tif(isMetric(value)) {\n\t\treturn value;\n\t}\n\treturn undefined;\n}\n"
	for name, fixture := range map[string]struct {
		source string
		class  string
	}{
		"a narrowing to one entity, and another copied": {
			source: narrowed + "export function copied(product: Flattened<ProductFields>): object {\n" +
				"\treturn { ...product };\n}\n",
		},
		"a narrowing to one entity, and that one copied": {
			source: narrowed + "export function copied(metric: Flattened<MetricFields>): object {\n" +
				"\treturn { ...metric };\n}\n",
			class: "Context",
		},
		"a class carried to one entity's unaliased type, and another's copied": {
			source: "export type Deep<Value> = Value extends string ? Value : { readonly [Key in keyof Value]: " +
				"Value[Key] };\nexport const metric: Deep<MetricFields> = new Context();\n" +
				"export function copied(product: Deep<ProductFields>): object {\n\treturn { ...product };\n}\n",
		},
		"a class carried to one entity's unaliased type, and that one copied": {
			source: "export type Deep<Value> = Value extends string ? Value : { readonly [Key in keyof Value]: " +
				"Value[Key] };\nexport const metric: Deep<MetricFields> = new Context();\n" +
				"export function copied(product: Deep<MetricFields>): object {\n\treturn { ...product };\n}\n",
			class: "Context",
		},
		"an intersection argument, whichever way round it is written": {
			source: "export interface Held<Value> {\n\tid: string;\n\tvalue?: Value;\n}\n" +
				"export const held: Held<MetricFields & ProductFields> = new Context();\n" +
				"export function copied(other: Held<ProductFields & MetricFields>): object {\n" +
				"\treturn { ...other };\n}\n",
			class: "Context",
		},
		"a generic function's body over a type computed from its type parameter": {
			source: "export interface Box<Value> {\n\tcontent?: string;\n\theld?: Value;\n}\n" +
				"export class LazyBox {\n\tget content(): string {\n\t\treturn 'kept';\n\t}\n\theld?: number;\n}\n" +
				"export function boxed<Value extends { size: unknown }>(box: Box<Value['size']>): object {\n" +
				"\treturn { ...box };\n}\n" +
				"export const box: Box<number> = new LazyBox();\nexport const copy = boxed<{ size: number }>(box);\n",
			class: "LazyBox",
		},
		"Adamic's probe, a generic function's body over its own type parameter": {
			source: "export interface Box<Value> {\n\tcontent?: string;\n\theld?: Value;\n}\n" +
				"export class LazyBox {\n\tget content(): string {\n\t\treturn 'kept';\n\t}\n\theld?: number;\n}\n" +
				"export function boxed<Value>(box: Box<Value>): object {\n\treturn { ...box };\n}\n" +
				"export const box: Box<number> = new LazyBox();\nexport const copy = boxed(box);\n",
			class: "LazyBox",
		},
		"a value a generic function carries on, its type parameter free": {
			source: "export interface Box<Value> {\n\tid?: string;\n\theld?: Value;\n}\n" +
				"export interface Seen<Value> {\n\tid?: string;\n\tseen?: Value;\n}\n" +
				"export function passed<Value>(box: Box<Value>): Seen<Value> {\n\treturn box;\n}\n" +
				"export const box: Box<number> = new Context();\n" +
				"export function copied(seen: Seen<string>): object {\n\treturn { ...seen };\n}\n",
			class: "Context",
		},
		"a value a generic function carries on, taken from its call to a type of its own": {
			source: "export interface Box<Value> {\n\tid?: string;\n\theld?: Value;\n}\n" +
				"export interface Seen<Value> {\n\tid?: string;\n\tseen?: Value;\n}\n" +
				"export interface Plain {\n\tid?: string;\n}\n" +
				"export function passed<Value>(box: Box<Value>): Seen<Value> {\n\treturn box;\n}\n" +
				"export const box: Box<number> = new Context();\nexport const plain: Plain = passed(box);\n" +
				"export function copied(given: Plain): object {\n\treturn { ...given };\n}\n",
			class: "Context",
		},
		"a generic function's body, and a class no filling of its type parameter fits": {
			source: "export interface Box<Value> {\n\tid?: number;\n\theld?: Value;\n}\n" +
				"declare function isBox(value: unknown): value is Box<number>;\n" +
				"export function read(value: unknown): Box<number> | undefined {\n" +
				"\tif(isBox(value)) {\n\t\treturn value;\n\t}\n\treturn undefined;\n}\n" +
				"export function boxed<Value>(box: Box<Value>): object {\n\treturn { ...box };\n}\n",
		},
		"an argument nested six deep": {
			source: "export interface Held<Value> {\n\tid: string;\n\tvalue?: Value;\n}\n" +
				"export type Nested<Value> = Held<Held<Held<Held<Held<Held<Value>>>>>>;\n" +
				"export const held: Held<Held<Held<Held<Held<Held<number>>>>>> = new Context();\n" +
				"export function copied(other: Held<Held<Held<Held<Held<Held<string>>>>>>): object {\n" +
				"\treturn { ...other };\n}\n",
		},
		"an argument marked NoInfer": {
			source: "export const metric: Flattened<NoInfer<MetricFields>> = new Context();\n" +
				"export function copied(product: Flattened<ProductFields>): object {\n\treturn { ...product };\n}\n",
		},
		"a constraint that is an instantiation of the generic the call fills in": {
			source: "export interface Box<Value> {\n\tid?: string;\n\theld?: Value;\n}\n" +
				"export function named<Value, Filled extends Box<Value>>(box: Filled): string {\n" +
				"\treturn box.id ?? 'none';\n}\n" +
				"export const box: Box<number> = new Context();\nexport const name = named(box);\n" +
				"export function copied(other: Box<string>): object {\n\treturn { ...other };\n}\n",
		},
		"a generic function's body no instantiation reaches": {
			source: "export interface Box<Value> {\n\tid?: string;\n\theld?: Value;\n}\n" +
				"export function boxed<Value>(box: Box<Value>): object {\n\treturn { ...box };\n}\n" +
				"declare const box: Box<number>;\nexport const copy = boxed(box);\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, map[string]string{"Case.ts": entityCase + fixture.source}, fixture.class)
		})
	}
}

// roadCase is two generic types a value passes between and a plain one an instantiation of the first is carried to.
const roadCase = `export interface Box<Value> {
	id?: string;
	mark?: string;
	held?: Value;
}
export interface Seen<Value> {
	id?: string;
	mark?: string;
	seen?: Value;
}
export interface Plain {
	id?: string;
	mark?: string;
}
export class First {
	get id(): string {
		return 'first';
	}
}
`

// TestEveryRoadIsFollowedThoughEachIsReadOnce: a class's reach reads each site and each type once, and leaves out what
// every class reaches (flowAdmissions.reach). A type read on the way to another is not yet reached, a class's walk
// marks nothing for the next class's, and a type every class reaches ends only its own road.
func TestEveryRoadIsFollowedThoughEachIsReadOnce(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		// classes are the ones the findings name, in order.
		classes []string
	}{
		// Box<number> reads the open Box's sites first. Seen<number> then reaches the open Box itself, which is what
		// carries the value on to Box<string> and Plain.
		"an open generic read from one instantiation, then reached from another": {
			source: "export const box: Box<number> = new First();\nexport const seen: Seen<number> = new First();\n" +
				"export function unseen<Value>(value: Seen<Value>): Box<Value> {\n\treturn value;\n}\n" +
				"declare const text: Box<string>;\nexport const plain: Plain = text;\n" +
				"export function copied(given: Plain): object {\n\treturn { ...given };\n}\n",
			classes: []string{"First"},
		},
		// Each copy writes the other class's member again, so the first walks First's reach and the second Second's,
		// along the same open road.
		"an open generic reached by one class, then by another": {
			source: "export class Second {\n\tget mark(): string {\n\t\treturn 'second';\n\t}\n}\n" +
				"export const one: Box<number> = new First();\nexport const two: Box<string> = new Second();\n" +
				"export function passed<Value>(value: Box<Value>): Seen<Value> {\n\treturn value;\n}\n" +
				"export function first(given: Seen<boolean>): object {\n\treturn { ...given, mark: '' };\n}\n" +
				"export function second(given: Seen<boolean>): object {\n\treturn { ...given, id: '' };\n}\n",
			classes: []string{"First", "Second"},
		},
		"a road through what a narrowing from unknown gives, beside one that isn't": {
			source: "export interface Known {\n\tid?: string;\n\tknown?: string;\n}\n" +
				"declare function isKnown(value: unknown): value is Known;\n" +
				"export function read(value: unknown): Known {\n\tif(isKnown(value)) {\n\t\treturn value;\n\t}\n" +
				"\treturn {};\n}\nexport const either: Known | Plain = new First();\n" +
				"export function copied(given: Plain): object {\n\treturn { ...given };\n}\n",
			classes: []string{"First"},
		},
		"a type past the one a narrowing from unknown gives": {
			source: "export interface Known {\n\tid?: string;\n\tknown?: string;\n}\n" +
				"declare function isKnown(value: unknown): value is Known;\n" +
				"export function read(value: unknown): Known {\n\tif(isKnown(value)) {\n\t\treturn value;\n\t}\n" +
				"\treturn {};\n}\nexport const known: Known = new First();\nexport const plain: Plain = known;\n" +
				"export function copied(given: Plain): object {\n\treturn { ...given };\n}\n",
			classes: []string{"First"},
		},
		"a type no road leads to, beside the ones each does": {
			source: "export interface Apart {\n\tid?: string;\n\tapart?: string;\n}\n" +
				"export const box: Box<number> = new First();\n" +
				"export function passed<Value>(value: Box<Value>): Seen<Value> {\n\treturn value;\n}\n" +
				"export function copied(given: Apart): object {\n\treturn { ...given };\n}\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			result := runAdamic(test, NoPrototypeMemberCopy, roadCase+fixture.source)
			rule_testing.ExpectFindings(test, result, repeated("prototypeAccessor", len(fixture.classes))...)
			for index, diagnostic := range result.Diagnostics {
				if index < len(fixture.classes) &&
					!strings.Contains(diagnostic.Message.Description, "'"+fixture.classes[index]+"'") {
					test.Errorf("finding %d says %q, want it to name %s", index, diagnostic.Message.Description,
						fixture.classes[index])
				}
			}
		})
	}
}

// TestAnOpenGenericCarriedToItselfReachesEveryInstantiation: a value a generic function takes as a `Box<Value>` and
// writes into another `Box<Value>` is carried to every Box. That road runs from a type to itself, and is the one that
// reaches the open Box, so it is kept where a settled type's road to itself says nothing (copyPart.settle).
func TestAnOpenGenericCarriedToItselfReachesEveryInstantiation(test *testing.T) {
	test.Parallel()
	source := func(body string) map[string]string {
		return map[string]string{"Case.ts": "export interface Box<Value> {\n\tid?: string;\n\theld?: Value;\n}\n" +
			"export class Context {\n\tget id(): string {\n\t\treturn 'context';\n\t}\n}\n" +
			"export function kept<Value>(box: Box<Value>): void {\n\t" + body + "\n}\n" +
			"export const box: Box<number> = new Context();\nkept(box);\n" +
			"export function copied(other: Box<string>): object {\n\treturn { ...other };\n}\n"}
	}
	expectCarried(test, source("const again: Box<Value> = box;\n\tvoid again;"), "Context")
	expectCarried(test, source("void box;"), "")
}

// TestATypeParameterConstraintIsReachedByWhatFillsIt: Adamic's third ruling on #bhn8acw. A call fills a type parameter
// in with its argument's own type, and the function's body reads the value as the constraint, so the value is carried
// to both.
func TestATypeParameterConstraintIsReachedByWhatFillsIt(test *testing.T) {
	test.Parallel()
	for name, fixture := range map[string]struct {
		source string
		class  string
	}{
		"Adamic's probe, copied(new Lazy())": {
			source: "export function copied<T extends Style>(style: T): object {\n\treturn { ...style };\n}\n" +
				"export const copy = copied(new Lazy());\n",
			class: "Lazy",
		},
		"a list of the type parameter": {
			source: "export function copied<T extends Style>(styles: readonly T[]): object[] {\n" +
				"\treturn styles.map(function(style) {\n\t\treturn { ...style };\n\t});\n}\n" +
				"export const copy = copied([new Lazy()]);\n",
			class: "Lazy",
		},
		"a field of an options bag": {
			source: "export function copied<T extends Style>(options: { style: T }): object {\n" +
				"\treturn { ...options.style };\n}\nexport const copy = copied({ style: new Lazy() });\n",
			class: "Lazy",
		},
		"a class's type parameter": {
			source: "export class Holder<T extends Style> {\n\treadonly #style: T;\n\tconstructor(style: T) {\n" +
				"\t\tthis.#style = style;\n\t}\n\tcopy(): object {\n\t\treturn { ...this.#style };\n\t}\n}\n" +
				"export const holder = new Holder(new Lazy());\n",
			class: "Lazy",
		},
		"a type parameter with no constraint": {
			source: "export function kept<T>(value: T): T {\n\treturn value;\n}\n" +
				"export const lazy = kept(new Lazy());\n" +
				"export function copied<T extends Style>(style: T): object {\n\treturn { ...style };\n}\n",
		},
		"a constraint another function's type parameter has": {
			source: "export function painted<T extends Painted>(value: T): T {\n\treturn value;\n}\n" +
				"export const lazy = painted(new Lazy());\n" +
				"export function copied<T extends Style>(style: T): object {\n\treturn { ...style };\n}\n",
		},
		"a type parameter filled with a plain value": {
			source: "export function copied<T extends Style>(style: T): object {\n\treturn { ...style };\n}\n" +
				"declare const style: Style;\nexport const copy = copied(style);\n",
		},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectCarried(test, map[string]string{"Case.ts": styleCase + fixture.source}, fixture.class)
		})
	}
}

// durationCase is a duration whose units are accessors, handed where a plain interface of those counts is declared, as
// Nexus's time code had it: a difference's calendar is a Duration, and rounding it copies the counts to change the
// days.
const durationCase = `export interface CalendarDateCountsInterface {
	readonly years: number;
	readonly months: number;
	readonly weeks: number;
	readonly days: number;
}
export class Duration {
	readonly #counts: CalendarDateCountsInterface;
	constructor(years: number, months: number, weeks: number, days: number) {
		this.#counts = { years, months, weeks, days };
	}
	get years(): number {
		return this.#counts.years;
	}
	get months(): number {
		return this.#counts.months;
	}
	get weeks(): number {
		return this.#counts.weeks;
	}
	get days(): number {
		return this.#counts.days;
	}
}
export interface SplitDurationInterface {
	readonly calendar: CalendarDateCountsInterface;
	readonly time: bigint;
}
function until(days: number): Duration {
	return new Duration(0, 0, 0, days);
}
`

// roundedCase is the rounding that copies a split duration's counts.
const roundedCase = `export function rounded(split: SplitDurationInterface): CalendarDateCountsInterface {
	const counts = split.calendar;
	const lower = Math.trunc(counts.days);
	return { ...counts, days: lower };
}
`

// TestACopyOfADurationOfCountsIsReported: a Duration handed where a plain interface of counts is declared loses every
// count in `{ ...counts, days: lower }`, which type-checks. A difference that writes the counts out, as Nexus's fix
// does, carries no Duration there and is quiet.
func TestACopyOfADurationOfCountsIsReported(test *testing.T) {
	test.Parallel()
	expectCarried(test, map[string]string{"Case.ts": durationCase +
		"export function zonedDifference(days: number): SplitDurationInterface {\n" +
		"\treturn { calendar: until(days), time: 0n };\n}\n" + roundedCase}, "Duration")
	expectCarried(test, map[string]string{"Case.ts": durationCase +
		"export function zonedDifference(days: number): SplitDurationInterface {\n" +
		"\tconst calendar = until(days);\n\treturn {\n\t\tcalendar: {\n\t\t\tyears: calendar.years,\n" +
		"\t\t\tmonths: calendar.months,\n\t\t\tweeks: calendar.weeks,\n\t\t\tdays: calendar.days,\n\t\t},\n" +
		"\t\ttime: 0n,\n\t};\n}\n" + roundedCase}, "")
}

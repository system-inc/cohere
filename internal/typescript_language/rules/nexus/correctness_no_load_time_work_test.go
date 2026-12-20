package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/settings/workerd"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// noLoadTimeWorkSubject is the file each case judges unless it names another, a module of the product.
const noLoadTimeWorkSubject = "source/orders/Orders.ts"

// noLoadTimeWorkWorkerEntry is the fixture's worker's `main`, as its wrangler config names it.
const noLoadTimeWorkWorkerEntry = "workers/orders/OrdersWorker.ts"

// noLoadTimeWorkTsconfig is a project that reaches Nexus by its alias, as every Structure project does, and resolves
// React's types from node_modules.
const noLoadTimeWorkTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"experimentalDecorators": true,
		"jsx": "preserve",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// noLoadTimeWorkNexus are the Nexus modules the cases call: Schema's builders and schema classes carrying the
// declaration marker through BaseSchema, whose methods answer a schema or do its work, a schema helper whose return
// type carries no marker, an Api function constructor, and the four no-op helpers, each written as Nexus writes it.
var noLoadTimeWorkNexus = map[string]string{
	"libraries/nexus/source/schema/BaseSchema.ts": `
import type { DeclarationInterface } from '@nexus/source/types/Declaration';
export class BaseSchema implements DeclarationInterface {}
`,
	"libraries/nexus/source/schema/StringSchema.ts": `
import { BaseSchema } from '@nexus/source/schema/BaseSchema';
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export class StringSchema extends BaseSchema implements SchemaInterface<string> {
    optional(): StringSchema {
        return this;
    }
    in<const Values extends readonly string[]>(values: Values): this & SchemaInterface<Values[number]> {
        return Object.assign(this, { values });
    }
    parse(value: unknown): string {
        return String(value);
    }
    decode(value: unknown): { readonly outcome: 'Success'; readonly value: string } | { readonly outcome: 'Failure' } {
        return typeof value === 'string' ? { outcome: 'Success', value } : { outcome: 'Failure' };
    }
}
`,
	"libraries/nexus/source/schema/SchemaInterface.ts": `
import type { DeclarationInterface } from '@nexus/source/types/Declaration';
export interface SchemaInterface<Output> extends DeclarationInterface {
    readonly optional: () => SchemaInterface<Output | undefined>;
    readonly decode: (value: unknown) => { readonly outcome: 'Success'; readonly value: Output } | {
        readonly outcome: 'Failure';
    };
}
`,
	"libraries/nexus/source/schema/Schema.ts": `
import { BaseSchema } from '@nexus/source/schema/BaseSchema';
import { StringSchema } from '@nexus/source/schema/StringSchema';
export class ObjectSchema<Shape extends object> extends BaseSchema {
    constructor(readonly shape: Shape) {
        super();
    }
}
export class UnmarkedSchema {
    readonly unmarked = true;
}
export function string(): StringSchema {
    return new StringSchema();
}
export function object<Shape extends object>(shape: Shape): ObjectSchema<Shape> {
    return new ObjectSchema(shape);
}
export function unmarked(): UnmarkedSchema {
    return new UnmarkedSchema();
}
`,
	"libraries/nexus/source/api/ApiReadFunction.ts": `
export class ApiReadFunction {
    constructor(readonly declaration: { readonly identifier: string }) {}
}
`,
	"libraries/nexus/source/localization/Translations.ts": `
export function sameAsEnglish(value: string): string {
    return value;
}
`,
	"libraries/nexus/source/types/ObjectTypes.ts": `
export function typeOnly<Shape>(): Shape | undefined {
    return undefined;
}
`,
	"libraries/nexus/source/collections/Object.ts": `
export function objectKeyList<ObjectType extends object>(): <const KeyList extends readonly (keyof ObjectType)[]>(
    keys: KeyList,
) => KeyList {
    return function(keys) {
        return keys;
    };
}
`,
	"libraries/nexus/source/types/Declaration.ts": "export interface DeclarationInterface {}\n",
	"libraries/nexus/source/api/Api.ts": `
import type { DeclarationInterface } from '@nexus/source/types/Declaration';
export class ApiRoute implements DeclarationInterface {
    constructor(readonly path: string) {}
}
export class ApiStreamRoute extends ApiRoute {}
export interface KindInterface extends DeclarationInterface {
    readonly name: string;
}
export interface ShapeInterface {
    readonly name: string;
}
export function route(declaration: { readonly path: string }): ApiRoute {
    return new ApiRoute(declaration.path);
}
export function streamRoute(path: string): ApiStreamRoute {
    return new ApiStreamRoute(path);
}
export function kind(name: string): KindInterface {
    return { name };
}
export function shape(name: string): ShapeInterface {
    return { name };
}
export function inferredRoute(path: string) {
    return new ApiRoute(path);
}
export interface ReadAccessInterface extends DeclarationInterface {
    readonly read: true;
}
export class WriteAccess implements DeclarationInterface {
    readonly write = true;
}
export type AccessType = ReadAccessInterface | WriteAccess;
export function access(name: string): AccessType {
    return name === 'read' ? { read: true } : new WriteAccess();
}
export function accessOrName(name: string): AccessType | string {
    return name === 'write' ? new WriteAccess() : name;
}
export type DocumentFunctionType = (variables: object) => string;
export function document(text: string): DocumentFunctionType & DeclarationInterface {
    return function() {
        return text;
    };
}
export function looseDocument(text: string): DocumentFunctionType & { readonly text: string } {
    return Object.assign(function() {
        return text;
    }, { text });
}
`,
	"node_modules/next/package.json": `{ "name": "next" }`,
	"node_modules/next/dynamic.d.ts": "import dynamic from './dist/shared/lib/dynamic';\nexport default dynamic;\n",
	"node_modules/next/dist/shared/lib/dynamic.d.ts": "export default function dynamic<Loaded>(\n" +
		"    loader: () => Promise<Loaded>,\n): () => Loaded;\n",
	"node_modules/@types/react/package.json": `{ "name": "@types/react", "types": "index.d.ts" }`,
	"node_modules/@types/react/index.d.ts": `
export declare function memo<Component>(component: Component): Component;
export declare function forwardRef<Render>(render: Render): Render;
export declare function createContext<Value>(value: Value): { readonly value: Value };
export declare function cache<Work>(work: Work): Work;
`,
}

// noLoadTimeWorkHeader is the imports every case's source may use, and a few names of the product's own.
const noLoadTimeWorkHeader = "import * as Schema from '@nexus/source/schema/Schema';\n" +
	"import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';\n" +
	"import { sameAsEnglish } from '@nexus/source/localization/Translations';\n" +
	"import { typeOnly } from '@nexus/source/types/ObjectTypes';\n" +
	"import { objectKeyList } from '@nexus/source/collections/Object';\n" +
	"import * as React from 'react';\n" +
	"import { createContext, forwardRef } from 'react';\n" +
	"declare function build(): string;\n" +
	"declare function injectable(): (target: object) => void;\n" +
	"declare const ready: Promise<void>;\n" +
	"declare let counter: number;\n" +
	"export const used = [Schema, ApiReadFunction, sameAsEnglish, typeOnly, objectKeyList, React, createContext, " +
	"forwardRef, build, injectable, ready, counter];\n"

// noLoadTimeWorkCase is one source, at subject or else noLoadTimeWorkSubject, below noLoadTimeWorkHeader, and the
// findings it gives in order, none where it is silent.
type noLoadTimeWorkCase struct {
	name    string
	subject string
	source  string
	wantIds []string
}

// noLoadTimeWorkFiles is the fixture's program with source at subject.
func noLoadTimeWorkFiles(subject string, source string) map[string]string {
	files := map[string]string{"tsconfig.json": noLoadTimeWorkTsconfig}
	for name, contents := range noLoadTimeWorkNexus {
		files[name] = contents
	}
	files[subject] = source
	return files
}

// noLoadTimeWorkOptions are the options the run would hand the rule for the fixture: its one worker.
func noLoadTimeWorkOptions(directory string) WorkersOptions {
	return WorkersOptions{
		ProjectRoot: directory,
		Workers: []workerd.Worker{{
			Configuration: directory + "/workers/orders/wrangler.toml",
			Entry:         directory + "/" + noLoadTimeWorkWorkerEntry,
		}},
	}
}

// runNoLoadTimeWorkCases runs each case under the fixture's worker and expects its findings, or none.
func runNoLoadTimeWorkCases(test *testing.T, cases []noLoadTimeWorkCase) {
	test.Helper()
	for _, loadTimeWork := range cases {
		test.Run(loadTimeWork.name, func(test *testing.T) {
			test.Parallel()
			subject := loadTimeWork.subject
			if subject == "" {
				subject = noLoadTimeWorkSubject
			}
			files := noLoadTimeWorkFiles(subject, noLoadTimeWorkHeader+loadTimeWork.source)
			result := rule_testing.RunTypedFilesWithOptionsFor(test, CorrectnessNoLoadTimeWork, files, subject,
				noLoadTimeWorkOptions)
			if len(loadTimeWork.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, loadTimeWork.wantIds...)
		})
	}
}

// TestCorrectnessNoLoadTimeWorkAdmitsDeclarations: a declaration, a literal, a function value, and each call that only
// declares, known by its declaration, are what a module's top level may hold.
func TestCorrectnessNoLoadTimeWorkAdmitsDeclarations(test *testing.T) {
	test.Parallel()
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "declarations", source: "export function make(): number {\n    return 1;\n}\n" +
			"export class Order {\n    readonly created = build();\n    static readonly kind = 'Order';\n" +
			"    static make = (): Order => new Order();\n}\n" +
			"export type OrderType = { readonly id: string };\n" +
			"export interface OrderInterface {\n    id: string;\n}\n" +
			"export enum OrderKind {\n    Open = 'Open',\n}\nexport { make as makeOrder };\n" +
			"declare const ambient: number;\nexport const reach = ambient;\n"},
		{name: "a directive", source: "'use client';\nexport const kind = 'Client';\n"},
		{name: "a literal const", source: "export const Limits = { most: 10, names: ['a', `b`] } as const;\n" +
			"export const Pair = [1, 2] satisfies readonly number[];\nexport const Greeting = `hello ${'there'}`;\n" +
			"export const Pattern = /order/u;\nexport const More = { ...Limits, least: -1, kind: OrderKind.Open };\n" +
			"enum OrderKind {\n    Open = 'Open',\n}\n"},
		{name: "an arrow and a function expression", source: "export const add = (left: number): number => " +
			"left + build().length;\nexport const named = function named(): string {\n    return build();\n};\n"},
		{name: "a no-op helper", source: "export const Minimum = { label: sameAsEnglish('Minimum') };\n" +
			"export const Data = { data: typeOnly<{ readonly limit: number }>() };\n"},
		{name: "a curried no-op helper", source: "interface Shape {\n    readonly a: number;\n" +
			"    readonly b: number;\n}\n" +
			"export const ShapeKeys = objectKeyList<Shape>()(['a', 'b']);\n"},
		{name: "a helper of the module's own that answers its parameter",
			source: "const same = <Value>(value: Value): Value => value;\nfunction nothing(): void {}\n" +
				"export const Same = same('a');\nexport const Nothing = nothing();\n"},
		{name: "Schema's builders and a method answering a schema",
			source: "export const OrderSchema = Schema.object({ name: Schema.string().optional() });\n"},
		{name: "a method answering an intersection of schemas",
			source: "export const KindSchema = Schema.string().in(['Open', 'Closed']);\n"},
		{name: "a schema interface's builder", source: "import type { SchemaInterface } from " +
			"'@nexus/source/schema/SchemaInterface';\ndeclare const NameSchema: SchemaInterface<string>;\n" +
			"export const OptionalNameSchema = NameSchema.optional();\n"},
		{name: "an Api function constructor",
			source: "export const ReadOrderApiReadFunction = new ApiReadFunction({ identifier: 'ReadOrder' });\n"},
		{name: "React's declaring functions", source: "export const Button = React.memo(function Button() {\n" +
			"    return null;\n});\nexport const Field = forwardRef(function Field() {\n    return null;\n});\n" +
			"export const ThemeContext = createContext({ dark: false });\n"},
		{name: "a WeakMap and a WeakSet of literal entries", source: "const key = {};\n" +
			"export const Names = new WeakMap([[key, 1]]);\nexport const Seen = new WeakSet<object>();\n" +
			"export const Known = new WeakSet([key]);\n"},
		{name: "Next's dynamic", source: "import dynamic from 'next/dynamic';\n" +
			"export const Chart = dynamic(() => import('./OrdersChart'));\n"},
		{name: "a Map and a Set of literal entries", source: "export const Names = new Map([['a', 1], ['b', 2]]);\n" +
			"export const Kinds = new Set(['a', 'b']);\nexport const Empty = new Set<string>();\n"},
		{name: "an import naming bindings and a stylesheet's", source: "import './orders.css';\n" +
			"export { type OrderType } from './OrderTypes';\n"},
		{name: "a call whose declared return type is a declaration", source: "import { kind, route, streamRoute } " +
			"from '@nexus/source/api/Api';\nexport const OrdersRoute = route({ path: '/orders' });\n" +
			"export const OrdersStreamRoute = streamRoute('/orders/stream');\n" +
			"export const OrderKind = kind('Order');\n"},
		{name: "a union of declarations and an intersection with the marker", source: "import { access, document } " +
			"from '@nexus/source/api/Api';\nexport const ReadAccess = access('read');\n" +
			"export const OrdersDocument = document('query Orders');\n"},
		{name: "a symbol and a frozen literal", source: "export const Hold = Symbol('hold');\n" +
			"export const SharedHold = Symbol.for('nexus.hold');\n" +
			"export const Limits = Object.freeze({ most: 10, names: Object.freeze(['a']) });\n"},
		{name: "export default of a declaration", source: "export default function Orders(): null {\n" +
			"    return null;\n}\n"},
	})
}

// TestCorrectnessNoLoadTimeWorkRefusesWorkAtLoad: each shape that runs when the module loads is refused, with a message
// naming it.
func TestCorrectnessNoLoadTimeWorkRefusesWorkAtLoad(test *testing.T) {
	test.Parallel()
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a loop", source: "for (const code of ['a']) {\n    counter += code.length;\n}\n" +
			"while (counter < 0) {\n    counter = 0;\n}\n", wantIds: []string{noLoadTimeWorkLoop, noLoadTimeWorkLoop}},
		{name: "an if and a switch", source: "if (counter > 0) {\n    counter = 0;\n}\n" +
			"switch (counter) {\n    default:\n}\n", wantIds: []string{noLoadTimeWorkBranch, noLoadTimeWorkBranch}},
		{name: "a try", source: "try {\n    build();\n} catch {\n    counter = 0;\n}\n",
			wantIds: []string{noLoadTimeWorkTry}},
		{name: "a block and a throw", source: "{\n    build();\n}\nthrow new Error('never');\n",
			wantIds: []string{noLoadTimeWorkStatement, noLoadTimeWorkStatement}},
		{name: "an expression statement", source: "build();\n", wantIds: []string{noLoadTimeWorkExpression}},
		{name: "an assignment", source: "export function Order(): null {\n    return null;\n}\n" +
			"Order.displayName = 'Order';\ncounter += 1;\ncounter++;\n",
			wantIds: []string{noLoadTimeWorkAssignment, noLoadTimeWorkAssignment, noLoadTimeWorkAssignment}},
		{name: "a write to the global object", source: "(globalThis as { hold?: number }).hold = 1;\n",
			wantIds: []string{noLoadTimeWorkGlobalWrite}},
		{name: "an assignment in an initializer", source: "export const reset = (counter = 0);\n",
			wantIds: []string{noLoadTimeWorkAssignment}},
		{name: "a top-level await", source: "await ready;\nexport const value = await ready;\n",
			wantIds: []string{noLoadTimeWorkAwait, noLoadTimeWorkAwait}},
		{name: "a static block", source: "export class Order {\n    static {\n        build();\n    }\n}\n",
			wantIds: []string{noLoadTimeWorkStaticBlock}},
		{name: "a static field that computes", source: "export class Order {\n    static table = build();\n}\n",
			wantIds: []string{noLoadTimeWorkStaticField}},
		{name: "a class decorator", source: "@injectable()\nexport class Order {}\n",
			wantIds: []string{noLoadTimeWorkDecorator}},
		{name: "a member decorator", source: "declare function field(target: object, key: string): void;\n" +
			"export class Order {\n    @field\n    name = 'a';\n}\n", wantIds: []string{noLoadTimeWorkDecorator}},
		{name: "a computed key that calls", source: "export const Table = { [build()]: 1 };\n" +
			"export class Order {\n    [build()](): void {}\n}\n",
			wantIds: []string{noLoadTimeWorkComputedKey, noLoadTimeWorkComputedKey}},
		{name: "export default of a call", source: "export default build();\n",
			wantIds: []string{noLoadTimeWorkExportDefaultCall}},
		{name: "a bare import of code", source: "import './registerOrders';\n",
			wantIds: []string{noLoadTimeWorkSideEffectImport}},
		{name: "a Set filled by a call", source: "export const Kinds = new Set(build().split(','));\n" +
			"export const Copied = new Map([...new Map<string, number>()]);\n",
			wantIds: []string{noLoadTimeWorkFilledCollection, noLoadTimeWorkFilledCollection}},
		{name: "a WeakMap filled by a call", source: "declare function entries(): [object, number][];\n" +
			"export const Names = new WeakMap(entries());\n", wantIds: []string{noLoadTimeWorkFilledCollection}},
		{name: "any other call or new", source: "export const merged = build();\n" +
			"export const pattern = new RegExp('a');\nexport const later = import('./Later');\n" +
			"declare function gql(text: TemplateStringsArray): string;\nexport const query = gql`query`;\n",
			wantIds: []string{noLoadTimeWorkCall, noLoadTimeWorkCall, noLoadTimeWorkCall, noLoadTimeWorkCall}},
		{name: "a call in an admitted call's arguments",
			source:  "export const OrderSchema = Schema.object({ name: build() });\n",
			wantIds: []string{noLoadTimeWorkCall}},
		{name: "a class extending a call", source: "declare function mixin(): new () => object;\n" +
			"export class Order extends mixin() {}\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a JSX element", subject: "source/orders/OrderIcon.tsx",
			source: "declare global {\n    namespace JSX {\n        interface IntrinsicElements {\n" +
				"            readonly div: object;\n        }\n    }\n}\nexport const icon = <div />;\n",
			wantIds: []string{noLoadTimeWorkCall}},
	})
}

// TestCorrectnessNoLoadTimeWorkAdmitsByDeclarationNeverByName: a call is admitted for what the checker resolves it to,
// so a look-alike of the module's own is refused, and so is a helper whose body does more than answer its parameter.
func TestCorrectnessNoLoadTimeWorkAdmitsByDeclarationNeverByName(test *testing.T) {
	test.Parallel()
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a helper whose body does more than answer its parameter",
			source: "function counted(value: string): string {\n    counter += 1;\n    return value;\n}\n" +
				"export const Label = counted('Minimum');\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a helper whose returned arrow does work", source: "function makeRunner() {\n" +
			"    return () => {\n        (globalThis as { count?: number }).count = 1;\n        return 1;\n" +
			"    };\n}\nexport const value = makeRunner()();\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a helper whose returned function expression does work", source: "function makeRunner() {\n" +
			"    return function() {\n        (globalThis as { count?: number }).count = 1;\n        return 1;\n" +
			"    };\n}\nexport const value = makeRunner()();\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a helper whose returned function only answers its parameter", source: "function keyList() {\n" +
			"    return function(keys: readonly string[]) {\n        return keys;\n    };\n}\n" +
			"export const Keys = keyList()(['a', 'b']);\n"},
		{name: "a helper answering something else", source: "const first = (values: string[]): string | undefined => " +
			"values[0];\nexport const Label = first(['a']);\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a local object named Schema", source: "namespace Shadow {\n    const Schema = {\n" +
			"        object(shape: object): object {\n            return Object.freeze(shape);\n        },\n    };\n" +
			"    export const OrderSchema = Schema.object({});\n}\nexport const Shadowed = Shadow.OrderSchema;\n",
			wantIds: []string{noLoadTimeWorkCall}},
		{name: "a schema's work", source: "export const Name = Schema.string().parse('a');\n" +
			"export const Decoded = Schema.string().decode('a');\n",
			wantIds: []string{noLoadTimeWorkCall, noLoadTimeWorkCall}},
		{name: "a schema interface's work", source: "import type { SchemaInterface } from " +
			"'@nexus/source/schema/SchemaInterface';\ndeclare const NameSchema: SchemaInterface<string>;\n" +
			"export const Decoded = NameSchema.decode('a');\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a local class named ApiReadFunction", source: "class Local {\n" +
			"    constructor(readonly declaration: object) {}\n}\nexport const Read = new Local({});\n",
			wantIds: []string{noLoadTimeWorkCall}},
		{name: "a local function named dynamic", source: "namespace Shadow {\n" +
			"    function dynamic(loader: () => number): number {\n        return loader() + 1;\n    }\n" +
			"    export const Chart = dynamic(() => 1);\n}\nexport const Shadowed = Shadow.Chart;\n",
			wantIds: []string{noLoadTimeWorkCall}},
		{name: "another function of React's", source: "export const cached = React.cache(build);\n",
			wantIds: []string{noLoadTimeWorkCall}},
		{name: "a declaration's return type inferred", source: "import { inferredRoute } from " +
			"'@nexus/source/api/Api';\nexport const OrdersRoute = inferredRoute('/orders');\n",
			wantIds: []string{noLoadTimeWorkCall}},
		{name: "a return type that is no declaration", source: "import { shape } from '@nexus/source/api/Api';\n" +
			"export const OrderShape = shape('Order');\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a union with one unmarked member", source: "import { accessOrName } from '@nexus/source/api/Api';\n" +
			"export const ReadAccess = accessOrName('read');\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "an intersection without the marker", source: "import { looseDocument } from " +
			"'@nexus/source/api/Api';\nexport const OrdersDocument = looseDocument('query Orders');\n",
			wantIds: []string{noLoadTimeWorkCall}},
		{name: "a schema builder with no marked return type",
			source: "export const LooseSchema = Schema.unmarked();\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a declaration's argument that calls", source: "import { route } from '@nexus/source/api/Api';\n" +
			"export const OrdersRoute = route({ path: build() });\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a symbol of a computed description", source: "declare const prefix: string;\n" +
			"export const Hold = Symbol.for(prefix + '.hold');\nexport const Named = Symbol(prefix);\n",
			wantIds: []string{noLoadTimeWorkCall, noLoadTimeWorkCall}},
		{name: "a frozen value that is no literal", source: "declare const limits: object;\n" +
			"export const Limits = Object.freeze(limits);\n", wantIds: []string{noLoadTimeWorkCall}},
		{name: "a local Symbol and Object", source: "namespace Shadow {\n" +
			"    const Symbol = (name: string): string => name.repeat(2);\n" +
			"    const Object = { freeze: (value: object): object => ({ ...value, at: build() }) };\n" +
			"    export const Hold = Symbol('hold');\n    export const Frozen = Object.freeze({});\n}\n" +
			"export const Shadowed = [Shadow.Hold, Shadow.Frozen];\n",
			wantIds: []string{noLoadTimeWorkCall, noLoadTimeWorkCall}},
	})
}

// TestCorrectnessNoLoadTimeWorkLeavesEntries: an entry's top level is its program's start, so Next's route, layout and
// page files, a test file and a worker's main are left, and the same source anywhere else is refused.
func TestCorrectnessNoLoadTimeWorkLeavesEntries(test *testing.T) {
	test.Parallel()
	const work = "if (counter > 0) {\n    build();\n}\n"
	runNoLoadTimeWorkCases(test, []noLoadTimeWorkCase{
		{name: "a Next page", subject: "app/orders/page.ts", source: work},
		{name: "a Next layout", subject: "app/layout.ts", source: work},
		{name: "a Next route", subject: "app/api/orders/route.ts", source: work},
		{name: "a test file", subject: "source/orders/Orders.Test.ts", source: work},
		{name: "a worker's main", subject: noLoadTimeWorkWorkerEntry, source: work},
		{name: "Nexus's Test module", subject: "libraries/nexus/source/test/Test.ts", source: work},
		{name: "a module beside Nexus's Test module", subject: "libraries/nexus/source/test/TestReads.ts",
			source: work, wantIds: []string{noLoadTimeWorkBranch}},
		{name: "a module beside a worker's main", subject: "workers/orders/OrdersRoutes.ts", source: work,
			wantIds: []string{noLoadTimeWorkBranch}},
		{name: "a file named page outside app", subject: "source/orders/page.ts", source: work,
			wantIds: []string{noLoadTimeWorkBranch}},
	})
}

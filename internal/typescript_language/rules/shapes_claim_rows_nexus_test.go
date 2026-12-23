package rules

// nexusShapesClaimRows are the nexus plugin's rows.
var nexusShapesClaimRows = []shapesClaimRow{
	// A key another file's type declares is named there, and one its type only allows is named here.
	{
		rule: "nexus/consistency-no-abbreviated-identifier",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export interface OrderType {\n\tmsg: string;\n}\n",
			"Caller.ts": "import type { OrderType } from './Order';\n" +
				"export const order: OrderType = { msg: 'late' };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport type OrderType = Record<string, string>;\n",
		},
	},
	// A field starts from a name when the name holds a schema, which the file that declares it says.
	{
		rule: "nexus/consistency-require-schema-field-by-reference",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/schema/SchemaInterface.ts": "export const shop = 'corner';\n" +
				"// What every schema is.\nexport interface SchemaInterface<Output> {\n" +
				"\tdecode(value: unknown): Output;\n}\n",
			"libraries/nexus/source/schema/Schema.ts": "import type { SchemaInterface } from " +
				"'@nexus/source/schema/SchemaInterface';\n// What a request holds.\n" +
				"export declare function input(fields: Record<string, SchemaInterface<unknown>>): " +
				"SchemaInterface<unknown>;\n",
			"Post.ts": "import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';\n" +
				"// A post's title.\nexport interface Title extends SchemaInterface<string> {\n" +
				"\tshort(): SchemaInterface<string>;\n}\nexport declare const title: Title;\n",
			"Caller.ts": "import * as Schema from '@nexus/source/schema/Schema';\nimport { title } from './Post';\n" +
				"export const PostInputSchema = Schema.input({ title: title.short() });\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Post.ts": "import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';\n" +
				"export interface Title {\n\tshort(): SchemaInterface<string>;\n}\n" +
				"export declare const title: Title;\n",
		},
	},
	// A call is the platform's fetch when only declaration files declare it, so every declaration's file is asked for.
	{
		rule: "nexus/correctness-require-response-status-check",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"Platform.ts": "export const shop = 'corner';\n// The shop's own, which throws on an error status.\n" +
				"declare global {\n\tfunction fetch(address: string): Promise<Response>;\n}\n",
			"Caller.ts": "import { shop } from './Platform';\n" +
				"export async function load(): Promise<unknown> {\n\tconst response = await fetch(shop);\n" +
				"\treturn response.json();\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{"Platform.ts": "export const shop = 'corner';\n"},
	},
	// A member typed by reference to another's takes the kind the other's declaration gives it, a state or an option.
	{
		rule: "nexus/consistency-require-boolean-name",
		files: map[string]string{
			"Row.ts": "export const shop = 'corner';\n// An order as it is stored.\n" +
				"export interface OrderRow {\n\topen: boolean;\n}\n",
			"Caller.ts": "import type { OrderRow } from './Row';\n" +
				"export interface Order {\n\tavailable: OrderRow['open'];\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Row.ts": "export const shop = 'corner';\nexport interface OrderOptions {\n\topen: boolean;\n}\n" +
				"export type OrderRow = OrderOptions;\n",
		},
	},
	// A component's boolean property is state by its change handler, wherever the handler is declared.
	{
		rule: "nexus/consistency-require-boolean-name",
		files: map[string]string{
			"Handlers.ts": "export const shop = 'corner';\n// What a panel reports.\n" +
				"export interface PanelHandlers {\n\tonOpenChange(open: boolean): void;\n}\n",
			"Panel.tsx": "import type { PanelHandlers } from './Handlers';\n" +
				"export interface PanelProperties extends PanelHandlers {\n\topen: boolean;\n}\n" +
				"export function Panel(properties: PanelProperties) {\n\treturn properties.open;\n}\n",
		},
		judged: "Panel.tsx",
		edited: map[string]string{
			"Handlers.ts": "export const shop = 'corner';\n" +
				"export interface PanelHandlers {\n\tonOpenChange(term: string): void;\n}\n",
		},
	},
	// A const is a schema by the interface nexus declares, wherever the const's own type comes from.
	{
		rule: "nexus/consistency-require-schema-name",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/schema/SchemaInterface.ts": "export const shop = 'corner';\n" +
				"// What every schema is.\nexport interface SchemaInterface<Output> {\n\treadonly id: string;\n" +
				"\tof?: Output;\n}\n",
			"Caller.ts": "export const order = { id: 'order' };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"libraries/nexus/source/schema/SchemaInterface.ts": "export const shop = 'corner';\n" +
				"export interface SchemaInterface<Output> {\n\tdecode(): string;\n\tof?: Output;\n}\n",
		},
	},
	// A value is a Date by its type, which the file that declares it gives.
	{
		rule: "nexus/correctness-no-date",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/time/Instant.ts": "export interface InstantType {\n\treadonly instant: true;\n}\n" +
				"export declare const Instant: { fromDate(at: unknown): InstantType };\n",
			"Near.ts":   "export const shop = 'corner';\n// When it opened.\nexport declare const at: Date;\n",
			"Caller.ts": "import { at } from './Near';\nexport const held = [at];\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Near.ts": "export const shop = 'corner';\nexport declare const at: number;\n",
		},
	},
	// The member is read off the interface that declares it, so a class of the project's own with the same method is
	// not a date.
	{
		rule: "nexus/consistency-no-iso-string-date-cut",
		files: map[string]string{
			"Order.ts": "// What a customer placed.\nexport interface Order {\n\tplacedAt: Date;\n}\n",
			"Caller.ts": "import type { Order } from './Order';\ndeclare const order: Order;\n" +
				"export const day = order.placedAt.toISOString().slice(0, 10);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "declare class Moment {\n\ttoISOString(): string;\n}\n" +
				"export interface Order {\n\tplacedAt: Moment;\n}\n",
		},
	},
	// A class is an adapter when a class it extends implements an adapter interface.
	{
		rule: "nexus/consistency-require-adapter-name",
		files: map[string]string{
			"source/time/Clock.ts": "export const shop = 'corner';\n// What tells the time.\n" +
				"export interface ClockAdapterInterface {\n\treadonly nowInMilliseconds: () => number;\n}\n" +
				"export abstract class ClockTemplate implements ClockAdapterInterface {\n" +
				"\tabstract readonly nowInMilliseconds: () => number;\n}\n",
			"source/orders/Orders.ts": "import { ClockTemplate } from '../time/Clock';\n" +
				"export class StoppedWatch extends ClockTemplate {\n\treadonly nowInMilliseconds = (): number => 0;\n" +
				"}\n",
		},
		judged: "source/orders/Orders.ts",
		edited: map[string]string{
			"source/time/Clock.ts": "export const shop = 'corner';\nexport abstract class ClockTemplate {\n" +
				"\tabstract readonly nowInMilliseconds: () => number;\n}\n",
		},
	},
	// A method the project also declares may do more than the library's, so every declaration's file is asked for.
	{
		rule: "nexus/correctness-no-discarded-pure-result",
		files: map[string]string{
			"Customer.ts": "// Who placed the order.\nexport const customer: string = ' Ada ';\n",
			"Caller.ts":   "import { customer } from './Customer';\ncustomer.trim();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Customer.ts": "export const customer: string = ' Ada ';\n" +
				"declare global {\n\tinterface String {\n\t\ttrim(): string;\n\t}\n}\n",
		},
	},
	// The method is Node's by the interface that holds it and the module around that.
	{
		rule: "nexus/correctness-no-mock-on-module-namespace",
		files: map[string]string{
			"Node.d.ts": "// The slice of Node the test uses.\n" +
				"declare module \"node:test\" {\n\tinterface MockTracker {\n" +
				"\t\tmethod(object: object, methodName: string, implementation?: Function): void;\n\t}\n" +
				"\texport const mock: MockTracker;\n}\n" +
				"declare module \"node:fs\" {\n\texport function readFileSync(path: string): string;\n}\n",
			"Orders.test.ts": "import { mock } from 'node:test';\nimport * as NodeFileSystem from 'node:fs';\n" +
				"mock.method(NodeFileSystem, 'readFileSync', () => 'order');\n",
		},
		judged: "Orders.test.ts",
		edited: map[string]string{
			"Node.d.ts": "declare module \"node:test\" {\n\tinterface Recorder {\n" +
				"\t\tmethod(object: object, methodName: string, implementation?: Function): void;\n\t}\n" +
				"\texport const mock: Recorder;\n}\n" +
				"declare module \"node:fs\" {\n\texport function readFileSync(path: string): string;\n}\n",
		},
	},
	// The function is a shell's by the module its declaration sits in.
	{
		rule: "nexus/security-no-interpolated-shell-command",
		files: map[string]string{
			"Node.d.ts": "// The slice of Node the caller uses.\n" +
				"declare module \"node:child_process\" {\n\texport function execSync(command: string): string;\n}\n",
			"Caller.ts": "import { execSync } from 'node:child_process';\n" +
				"export function print(label: string): string {\n\treturn execSync(`lp ${label}`);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Node.d.ts": "declare module \"printer\" {\n\texport function execSync(command: string): string;\n}\n" +
				"declare module \"node:child_process\" {\n\texport { execSync } from \"printer\";\n}\n",
		},
	},
	// A value is safe when the `const` it names was escaped, and a script's `const` is in another file.
	{
		rule: "nexus/security-no-interpolated-sql-string",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Customer.ts": "// A name that can't close the string it is written in.\n" +
				"declare const customer: string;\n" +
				`const escapedName = customer.replaceAll('\\', '\\\\').replaceAll("'", "''");` + "\n",
			"Query.ts": "export const query = `SELECT id FROM Customer WHERE name = '${escapedName}'`;\n",
		},
		judged: "Query.ts",
		edited: map[string]string{
			"Customer.ts": "declare const customer: string;\nconst escapedName = customer.trim();\n",
		},
	},
}

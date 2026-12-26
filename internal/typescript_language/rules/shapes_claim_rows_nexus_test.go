package rules

// nexusShapesClaimRows are the nexus plugin's rows.
var nexusShapesClaimRows = []shapesClaimRow{
	// A caller's array is changed by the library's own `push`, and another type's `push` is that type's to answer for.
	{
		rule: "nexus/correctness-no-caller-data-mutation",
		files: map[string]string{
			"Orders.ts": "export const shop = 'corner';\n// Every order placed.\nexport type OrdersType = number[];\n",
			"Caller.ts": "import type { OrdersType } from './Orders';\n" +
				"export function place(orders: OrdersType): OrdersType {\n\torders.push(1);\n\treturn orders;\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Orders.ts": "export const shop = 'corner';\nexport interface OrdersType {\n" +
				"\tpush(order: number): void;\n}\n",
		},
	},
	// A helper that only changes what it was handed is quiet, until what it reads is a getter, which runs code.
	{
		rule: "nexus/correctness-no-caller-data-mutation",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// One order.\nexport class Order {\n" +
				"\tlines: number[] = [];\n\ttotal = 0;\n}\n",
			"Caller.ts": "import type { Order } from './Order';\n" +
				"export function close(order: Order): void {\n\torder.lines.push(order.total);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport class Order {\n" +
				"\tlines: number[] = [];\n\tget total(): number {\n\t\treturn this.lines.length;\n\t}\n}\n",
		},
	},
	// A module enters an environment by a call at its top level, read in the module's own file.
	{
		rule: "nexus/correctness-no-enter-module-outside-entry",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/environment/Environment.ts": "export const shop = 'corner';\n" +
				"// Makes the environment the program's.\nexport function enterEnvironment(): void {}\n",
			"EnterShop.ts": "import { enterEnvironment } from '@nexus/source/environment/Environment';\n" +
				"// The shop's own.\nenterEnvironment();\nexport const isEntered = true;\n",
			"Caller.ts": "import './EnterShop';\nexport const order = 1;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"EnterShop.ts": "import { enterEnvironment } from '@nexus/source/environment/Environment';\n" +
				"export const enterLater = (): void => enterEnvironment();\n",
		},
	},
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
	// An interface describes a thing by any piece of it, wherever the piece is declared.
	{
		rule: "nexus/consistency-no-boolean-outcome",
		files: map[string]string{
			"Piece.ts": "export const shop = 'corner';\n// What a parcel holds too.\n" +
				"declare module './Caller' {\n\tinterface Parcel {\n\t\tnote?: string;\n\t}\n}\n",
			"Caller.ts": "export interface Parcel {\n\tsuccess: boolean;\n\terror?: string;\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Piece.ts": "export const shop = 'corner';\n" +
				"declare module './Caller' {\n\tinterface Parcel {\n\t\tid: string;\n\t}\n}\n",
		},
	},
	// An interface describes a thing by what it inherits, wherever its base is declared.
	{
		rule: "nexus/consistency-no-boolean-outcome",
		files: map[string]string{
			"Base.ts": "export const shop = 'corner';\n// What every reply holds.\n" +
				"export interface BaseReply {\n\tnote?: string;\n}\n",
			"Caller.ts": "import type { BaseReply } from './Base';\n" +
				"export interface SendReply extends BaseReply {\n\tsuccess: boolean;\n\terror?: string;\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Base.ts": "export const shop = 'corner';\n" +
				"export interface BaseReply {\n\tnote?: string;\n\tid: string;\n}\n",
		},
	},
	// An output's field is a flag by the type its schema holds, wherever the schema is built.
	{
		rule: "nexus/consistency-no-boolean-outcome",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/schema/SchemaInterface.ts": "export const shop = 'corner';\n" +
				"// What every schema is.\nexport interface SchemaInterface<Output> {\n" +
				"\tdecode(value: unknown): Output;\n}\n",
			"libraries/nexus/source/schema/Schema.ts": "import type { SchemaInterface } from " +
				"'@nexus/source/schema/SchemaInterface';\n// What a request answers.\n" +
				"export declare function output(fields: Record<string, SchemaInterface<unknown>>): " +
				"SchemaInterface<unknown>;\n",
			"Payment.ts": "import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';\n" +
				"// How a payment went.\nexport declare const isSuccessful: SchemaInterface<boolean>;\n",
			"Caller.ts": "import * as Schema from '@nexus/source/schema/Schema';\n" +
				"import { isSuccessful } from './Payment';\n" +
				"export const PayOutputSchema = Schema.output({ isSuccessful });\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Payment.ts": "import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';\n" +
				"export declare const isSuccessful: SchemaInterface<string>;\n",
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
	// A binding only its own function writes keeps the path still, and a `let` another file declares may change at any
	// moment.
	{
		rule: "nexus/concurrency-no-check-then-write",
		files: map[string]string{
			"Node.d.ts": "// The slice of Node the caller uses.\n" +
				"declare module \"node:fs\" {\n\texport function existsSync(path: string): boolean;\n" +
				"\texport function writeFileSync(path: string, data: string): void;\n}\n",
			"Folder.ts": "export const shop = 'corner';\n// Where its photos are kept.\n" +
				"export const folder: string = 'photos';\n",
			"Caller.ts": "import { existsSync, writeFileSync } from 'node:fs';\nimport { folder } from './Folder';\n" +
				"export function save(photo: string): void {\n\tlet index = 0;\n" +
				"\twhile (existsSync(`${folder}/${index}.png`)) {\n\t\tindex++;\n\t}\n" +
				"\twriteFileSync(`${folder}/${index}.png`, photo);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Folder.ts": "export const shop = 'corner';\nexport let folder: string = 'photos';\n",
		},
	},
	// Two functions share a store when one file declares both, wherever the caller imports them from.
	{
		rule: "nexus/concurrency-no-lost-update",
		files: map[string]string{
			"Writer.ts": "export const desk = 'back';\n// Another store's.\n" +
				"export declare function updateSettings(name: string, settings: { count: number }): void;\n",
			"Settings.ts": "export const shop = 'corner';\n// How the shop is set up.\n" +
				"export declare function getSettings(name: string): Promise<{ count: number }>;\n" +
				"export declare function updateSettings(name: string, settings: { count: number }): void;\n",
			"Caller.ts": "import { getSettings, updateSettings } from './Settings';\n" +
				"export async function add(name: string, opening: Promise<void>): Promise<void> {\n" +
				"\tconst settings = await getSettings(name);\n\tawait opening;\n" +
				"\tupdateSettings(name, { count: settings.count + 1 });\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Settings.ts": "export const shop = 'corner';\n" +
				"export declare function getSettings(name: string): Promise<{ count: number }>;\n" +
				"export { updateSettings } from './Writer';\n",
		},
	},
	// A getter computes, so a local that holds what it gave is no alias, and the class that declares it says so.
	{
		rule: "nexus/consistency-no-property-alias",
		files: map[string]string{
			"Account.ts": "export const shop = 'corner';\n// Who is signed in.\n" +
				"export class Account {\n\treadonly email: string = 'ada';\n}\n",
			"Caller.ts": "import type { Account } from './Account';\n" +
				"export function read(account: Account): string {\n\tconst email = account.email;\n" +
				"\treturn email;\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Account.ts": "export const shop = 'corner';\n" +
				"export class Account {\n\tget email(): string {\n\t\treturn 'ada';\n\t}\n}\n",
		},
	},
	// A key another file's type declares is named there, and one its type only allows is named here.
	{
		rule: "nexus/consistency-no-replaced-word",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export interface OrderType {\n\tfetch: string;\n}\n",
			"Caller.ts": "import type { OrderType } from './Order';\n" +
				"export const order: OrderType = { fetch: 'late' };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport type OrderType = Record<string, string>;\n",
		},
	},
	// A member the implemented interface declares is named there, and one it doesn't is named here.
	{
		rule: "nexus/consistency-no-uppercase-initialism",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export interface Order {\n\tuserID?: string;\n}\n",
			"Caller.ts": "import type { Order } from './Order';\n" +
				"export class PaperOrder implements Order {\n\tcustomer = 'ada';\n\tuserID = 'ada';\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport interface Order {\n\tcustomer?: string;\n}\n",
		},
	},
	// A method the implemented interface declares is named there, and one it doesn't is named here.
	{
		rule: "nexus/consistency-require-identifier-casing",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export interface Order {\n\tplace_order?(): void;\n}\n",
			"Caller.ts": "import type { Order } from './Order';\n" +
				"export class PaperOrder implements Order {\n\tcustomer = 'ada';\n\tplace_order(): void {}\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport interface Order {\n\tcustomer?: string;\n}\n",
		},
	},
	// A literal's spelling is an outside system's when the property it types is one's too, by the name of the interface
	// that declares it, here inside another file's function.
	{
		rule: "nexus/consistency-require-pascal-case-string-literal",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// Places an order.\nexport function place() {\n" +
				"\tinterface PlacedExternalInterface {\n\t\tstatus: 'open';\n\t}\n" +
				"\tconst placed: PlacedExternalInterface = { status: 'open' };\n\treturn placed;\n}\n",
			"Caller.ts": "import type { place } from './Order';\n" +
				"export type OrderType = ReturnType<typeof place> & { status: 'open' };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport function place() {\n" +
				"\tinterface PlacedInterface {\n\t\tstatus: 'open';\n\t}\n" +
				"\tconst placed: PlacedInterface = { status: 'open' };\n\treturn placed;\n}\n",
		},
	},
	// A name says a time when it holds a number, which the value it starts from gives it.
	{
		rule: "nexus/consistency-require-time-unit",
		files: map[string]string{
			"Oven.ts":   "export const shop = 'corner';\n// How long it bakes.\nexport declare const baking: number;\n",
			"Caller.ts": "import { baking } from './Oven';\nexport const timeout = baking;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Oven.ts": "export const shop = 'corner';\nexport declare const baking: string;\n",
		},
	},
	// A parameter is a callback when its type can be called, which the file that declares the type says.
	{
		rule: "nexus/correctness-no-callback-in-parse-try",
		files: map[string]string{
			"Handler.ts": "export const shop = 'corner';\n// Hears each order.\n" +
				"export type HandlerType = (order: unknown) => void;\n",
			"Caller.ts": "import type { HandlerType } from './Handler';\n" +
				"export function read(line: string, onOrder: HandlerType): void {\n\ttry {\n" +
				"\t\tonOrder(JSON.parse(line));\n\t} catch {\n\t\treturn;\n\t}\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Handler.ts": "export const shop = 'corner';\nexport type HandlerType = any;\n",
		},
	},
	// An assertion names a particular control by the type its alias stands for, in the file that declares it.
	{
		rule: "nexus/correctness-no-global-listener-target-assertion",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"Field.ts": "export const shop = 'corner';\n// Where a note is typed.\n" +
				"export type FieldType = HTMLTextAreaElement;\n",
			"Caller.ts": "import type { FieldType } from './Field';\n" +
				"document.addEventListener('keydown', (event) => {\n" +
				"\tconst field = event.target as FieldType;\n\tfield.focus();\n});\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Field.ts": "export const shop = 'corner';\nexport type FieldType = HTMLElement;\n",
		},
	},
	// A call writes when the body of the function it calls does, read in the file that declares it.
	{
		rule: "nexus/correctness-no-process-exit-after-output",
		files: map[string]string{
			"Node.d.ts": "// The slice of Node the callers use.\ndeclare namespace NodeJS {\n" +
				"\tinterface WriteStream {\n\t\twrite(text: string): boolean;\n\t}\n" +
				"\tinterface Process {\n\t\tstdout: WriteStream;\n\t\texit(code?: number): never;\n\t}\n}\n" +
				"declare var process: NodeJS.Process;\n",
			"Help.ts": "export const shop = 'corner';\n// Says when the shop is open.\n" +
				"export function showHelp(): void {\n\tprocess.stdout.write('Open at nine.');\n}\n",
			"Caller.ts": "import { showHelp } from './Help';\n" +
				"export function main(): void {\n\tshowHelp();\n\tprocess.exit(0);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Help.ts": "export const shop = 'corner';\nexport function showHelp(): void {}\n",
		},
	},
	// A method the project also declares may do more than the library's, so every declaration's file is asked for.
	{
		rule: "nexus/correctness-no-test-on-global-regex",
		files: map[string]string{
			"Shelf.ts": "export const shop = 'corner';\n// The shelf by the door.\nexport const shelf = 'A1';\n",
			"Caller.ts": "import { shelf } from './Shelf';\nconst pattern = /[A-Z]1/g;\n" +
				"export function isShelf(): boolean {\n\treturn pattern.test(shelf);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shelf.ts": "export const shop = 'corner';\nexport const shelf = 'A1';\n" +
				"declare global {\n\tinterface RegExp {\n\t\ttest(text: string): boolean;\n\t}\n}\n",
		},
	},
	// A timer is the platform's when only declaration files declare it, so every declaration's file is asked for.
	{
		rule: "nexus/correctness-no-uncleared-race-timeout",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"Wait.ts": "export const shop = 'corner';\n// How long an order may take.\n" +
				"export const wait = 1000;\n",
			"Caller.ts": "import { wait } from './Wait';\n" +
				"export function load(order: Promise<string>): Promise<string> {\n\treturn Promise.race([\n" +
				"\t\torder,\n\t\tnew Promise<string>((_resolve, reject) => {\n" +
				"\t\t\tsetTimeout(() => reject(new Error('late')), wait);\n\t\t}),\n\t]);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Wait.ts": "export const shop = 'corner';\nexport const wait = 1000;\n" +
				"declare global {\n\tfunction setTimeout(run: () => void, milliseconds: number): number;\n}\n",
		},
	},
	// A method the project also declares may read the collection, so every declaration's file is asked for.
	{
		rule: "nexus/correctness-no-write-only-collection",
		files: map[string]string{
			"Names.ts": "export const shop = 'corner';\n// Who has ordered.\nexport const names = ['ada'];\n",
			"Caller.ts": "import { names } from './Names';\nexport function visit(): void {\n" +
				"\tconst seen: string[] = [];\n\tfor (const name of names) {\n\t\tseen.push(name);\n\t}\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Names.ts": "export const shop = 'corner';\nexport const names = ['ada'];\n" +
				"declare global {\n\tinterface Array<T> {\n\t\tpush(...items: T[]): number;\n\t}\n}\n",
		},
	},
	// A listener is for `'error'` by the type of the name it is given, which the file that declares the name gives.
	{
		rule: "nexus/correctness-require-child-process-error-listener",
		files: map[string]string{
			"Node.d.ts": "// The slice of Node the caller uses.\ndeclare module \"node:child_process\" {\n" +
				"\tinterface ChildProcess {\n\t\ton(event: string, listener: () => void): this;\n\t}\n" +
				"\texport function spawn(command: string): ChildProcess;\n}\n",
			"Event.ts": "export const shop = 'corner';\n// What the shop listens for.\nexport const heard = 'exit';\n",
			"Caller.ts": "import { spawn } from 'node:child_process';\nimport { heard } from './Event';\n" +
				"export function print(done: () => void): void {\n\tconst printer = spawn('lp');\n" +
				"\tprinter.on(heard, done);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Event.ts": "export const shop = 'corner';\nexport const heard = 'error';\n",
		},
	},
	// A stream is a pipe by the type of the value `stdio` is given, which the file that declares the value gives.
	{
		rule: "nexus/correctness-require-drained-child-output",
		files: map[string]string{
			"Node.d.ts": "// The slice of Node the caller uses.\ndeclare module \"node:child_process\" {\n" +
				"\tinterface ChildProcess {\n\t\ton(event: string, listener: () => void): this;\n\t}\n" +
				"\texport function spawn(command: string, options?: { stdio?: string }): ChildProcess;\n}\n",
			"Output.ts": "export const shop = 'corner';\n// Where the printer's words go.\n" +
				"export const output = 'pipe';\n",
			"Caller.ts": "import { spawn } from 'node:child_process';\nimport { output } from './Output';\n" +
				"export function print(done: () => void): void {\n" +
				"\tconst printer = spawn('lp', { stdio: output });\n\tprinter.on('close', done);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Output.ts": "export const shop = 'corner';\nexport const output = 'ignore';\n",
		},
	},
}

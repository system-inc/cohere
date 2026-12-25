package rules

// scriptsTsconfig is a project whose files with no import or export are scripts, so what one declares at its top is
// global. The harness's own tsconfig makes every `.ts` file a module, whose declarations another file's names never
// resolve to directly.
const scriptsTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "auto",
		"types": []
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// typedJavaScriptTsconfig is a project whose JavaScript is checked, the one place a function takes its whole
// signature from a type another file declares.
const typedJavaScriptTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"allowJs": true,
		"checkJs": true,
		"noEmit": true,
		"types": []
	},
	"include": ["**/*.ts", "**/*.js"]
}`

// typescriptShapesClaimRows are the TypeScript plugin's rows.
var typescriptShapesClaimRows = []shapesClaimRow{
	// `includes` stands in for `indexOf` only where the type that declares both gives them the same parameters.
	{
		rule: "@typescript-eslint/prefer-includes",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"List.ts": "export const shop = 'corner';\n// The orders placed.\nexport interface ListInterface {\n" +
				"\tindexOf(/* which */ order: string): number;\n\tincludes(order: string): boolean;\n}\n",
			"Caller.ts": "import type { ListInterface } from './List';\n" +
				"export const isHeld = (list: ListInterface): boolean => list.indexOf('a') !== -1;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"List.ts": "export const shop = 'corner';\nexport interface ListInterface {\n" +
				"\tindexOf(order: string): number;\n\tincludes(order: number): boolean;\n}\n",
		},
	},
	// An arrow may give nothing back where the function it's handed to is declared to want nothing.
	{
		rule: "@typescript-eslint/no-confusing-void-expression",
		files: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n// Runs once the shop is closed.\n" +
				"export declare function afterClosing(/* what to do */ run: () => void): void;\n",
			"Caller.ts": "import { afterClosing } from './Shop';\ndeclare function lock(): void;\n" +
				"afterClosing(() => lock());\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n" +
				"export declare function afterClosing(run: () => unknown): void;\n",
		},
	},
	// What a function given by name gives back is declared beside it, and a boolean of our own is an answer.
	{
		rule: "@typescript-eslint/strict-void-return",
		files: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n// Whether the shop is open.\n" +
				"export declare function isOpen(/* when */ hour?: number): boolean;\n",
			"Caller.ts": "import { isOpen } from './Shop';\ndeclare function later(run: () => void): void;\n" +
				"later(() => isOpen());\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "export const shop = 'corner';\nexport declare function isOpen(hour?: number): number;\n",
		},
	},
	// An `any` nobody reads is left to strict-void-return where that rule reports it, which it does only while the
	// place is declared to want nothing back. Both types here are ones no-unsafe-return reports by itself.
	{
		rule:           "@typescript-eslint/no-unsafe-return",
		isBesideGuards: true,
		files: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n// Runs once the shop is closed.\n" +
				"export declare function afterClosing(/* what to do */ run: () => void): void;\n",
			"Caller.ts": "import { afterClosing } from './Shop';\ndeclare const order: any;\n" +
				"afterClosing(() => order.price);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n" +
				"export declare function afterClosing(run: () => void | boolean): void;\n",
		},
	},
	// An `any` that is assigned is left alone where the place wants nothing back, whichever rules are on.
	{
		rule: "@typescript-eslint/no-unsafe-return",
		files: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n// Runs once the shop is closed.\n" +
				"export declare function afterClosing(/* what to do */ run: () => void): void;\n",
			"Caller.ts": "import { afterClosing } from './Shop';\ndeclare const order: any;\nlet last: string;\n" +
				"afterClosing(() => (last = order.price));\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n" +
				"export declare function afterClosing(run: () => void | boolean): void;\n",
		},
	},
	// A name shadows a global the library declares, and any file can bring in more of the library.
	{
		rule: "@typescript-eslint/no-shadow",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Page.ts":       "declare const shop: string;\n// What the page is called.\ndeclare const page: string;\n",
			"Caller.ts":     "export function count(NodeListOf: number): number {\n\treturn NodeListOf;\n}\n",
		},
		judged: "Caller.ts",
		option: `{ "builtinGlobals": true }`,
		edited: map[string]string{
			"Page.ts": "/// <reference lib=\"dom\" />\ndeclare const shop: string;\ndeclare const page: string;\n",
		},
	},
	// A name the environment declares may have no value yet, and one nothing declares is judged as a mistake.
	{
		rule: "@typescript-eslint/no-non-null-asserted-nullish-coalescing",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Environment.d.ts": "declare const shop: string;\n// Who is shopping.\n" +
				"declare var visitor: string;\n",
			"Caller.ts": "export const label = visitor! ?? 'guest';\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{"Environment.d.ts": "declare const shop: string;\n"},
	},
	// A getter over a base class's own can't become a field, which turns on what the base declares.
	{
		rule: "@typescript-eslint/class-literal-property-style",
		files: map[string]string{
			"Shelf.ts": "export const shop = 'corner';\n// What every shelf is.\n" +
				"export class Shelf {\n\tget kind(): string {\n\t\treturn 'shelf';\n\t}\n}\n",
			"BookShelf.ts": "import { Shelf } from './Shelf';\n" +
				"export class BookShelf extends Shelf {\n\tget kind(): string {\n\t\treturn 'books';\n\t}\n}\n",
		},
		judged: "BookShelf.ts",
		edited: map[string]string{
			"Shelf.ts": "export const shop = 'corner';\n" +
				"export abstract class Shelf {\n\tabstract get kind(): string;\n}\n",
		},
	},
	// An index signature can't become a record when the type it holds leads back to it, through another file's members.
	{
		rule: "@typescript-eslint/consistent-indexed-object-style",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Shelf.ts": "declare const shop: string;\n// The stores a shelf came from.\n" +
				"interface ShelfType {\n\t[name: string]: StoreType;\n}\n",
			"Store.ts": "interface StoreType {\n\t[name: string]: ShelfType;\n}\n",
		},
		judged: "Store.ts",
		edited: map[string]string{
			"Shelf.ts": "declare const shop: string;\ninterface ShelfType {\n\tname: string;\n}\n",
		},
	},
	// Whether an exported name is a type or a value is read where it is declared.
	{
		rule: "@typescript-eslint/consistent-type-exports",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\n" +
				"export interface Order {\n\tprice: number;\n}\n",
			"Orders.ts": "export { Order } from './Order';\n",
		},
		judged: "Orders.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport class Order {\n\tprice = 1;\n}\n",
		},
	},
	// A method stays a method while an argument passed to it fits no function property, by the argument's own type.
	{
		rule: "@typescript-eslint/method-signature-style",
		files: map[string]string{
			"Greeter.ts": "export const shop = 'corner';\n// Greets the one customer it knows.\n" +
				"export const greeter = {\n\tgreet(name: 'Ada'): void {\n\t\tvoid name;\n\t},\n};\n",
			"Caller.ts": "import { greeter } from './Greeter';\n" +
				"function welcome(target: { greet(name: string): void }): void {\n\ttarget.greet('Ada');\n}\n" +
				"welcome(greeter);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Greeter.ts": "export const shop = 'corner';\n" +
				"export const greeter = {\n\tgreet(name: string): void {\n\t\tvoid name;\n\t},\n};\n",
		},
	},
	// An interface may be empty when it extends the marker, which is one only while its own declaration is empty.
	{
		rule: "@typescript-eslint/no-empty-object-type",
		files: map[string]string{
			"Markers.ts": "export const shop = 'corner';\n// What an interface other files add to extends.\n" +
				"export interface AugmentationTargetInterface {}\n",
			"Products.ts": "import type { AugmentationTargetInterface } from './Markers';\n" +
				"export interface ProductsInterface extends AugmentationTargetInterface {}\n",
		},
		judged: "Products.ts",
		edited: map[string]string{
			"Markers.ts": "export const shop = 'corner';\n" +
				"export interface AugmentationTargetInterface {\n\towner: string;\n}\n",
		},
	},
	// A script's name is taken when the library declares it, and any file can bring in more of the library.
	{
		rule: "@typescript-eslint/no-redeclare",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Page.ts":       "declare const shop: string;\n// What the page is called.\ndeclare const page: string;\n",
			"Caller.ts":     "type NodeListOf = 1;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Page.ts": "/// <reference lib=\"dom\" />\ndeclare const shop: string;\ndeclare const page: string;\n",
		},
	},
	// A type parameter is used again in a return type nobody wrote, which another file's function decides.
	{
		rule: "@typescript-eslint/no-unnecessary-type-parameters",
		files: map[string]string{
			"Wrap.ts": "export const shop = 'corner';\n// Hands back what it is given.\n" +
				"export function wrap<Held>(held: Held): Held {\n\treturn held;\n}\n",
			"Caller.ts": "import { wrap } from './Wrap';\n" +
				"export function boxed<Item>(item: Item) {\n\treturn wrap(item);\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Wrap.ts": "export const shop = 'corner';\n" +
				"export function wrap<Held>(held: Held): void {\n\tvoid held;\n}\n",
		},
	},
	// A reason is an Error by what its class extends, wherever that is declared.
	{
		rule: "@typescript-eslint/prefer-promise-reject-errors",
		files: map[string]string{
			"Failure.ts": "export const shop = 'corner';\n// What the caller sees.\nexport class Failure {}\n",
			"Caller.ts": "import { Failure } from './Failure';\n" +
				"export const failed = Promise.reject(new Failure());\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Failure.ts": "export const shop = 'corner';\nexport class Failure extends Error {}\n",
		},
	},
	// A pattern's flags are read off the `const` that holds it, which a script in another file can declare.
	{
		rule: "@typescript-eslint/prefer-regexp-exec",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Pattern.ts": "declare const shop: string;\n// What a wheel is called.\n" +
				"const wheelPattern = /wheel/;\n",
			"Caller.ts": "export const found = 'two wheels'.match(wheelPattern);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Pattern.ts": "declare const shop: string;\nconst wheelPattern = /wheel/g;\n",
		},
	},
	// An object's method is safe apart from its object when its body reads no `this`, in the file that writes it.
	{
		rule: "@typescript-eslint/unbound-method",
		files: map[string]string{
			"Light.ts": "export const shop = 'corner';\n// The light over the door.\n" +
				"export const light = {\n\tisOn: false,\n\ttoggle(): boolean {\n\t\treturn true;\n\t},\n};\n",
			"Caller.ts": "import { light } from './Light';\nexport const toggle = light.toggle;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Light.ts": "export const shop = 'corner';\nexport const light = {\n\tisOn: false,\n" +
				"\ttoggle(): boolean {\n\t\treturn !this.isOn;\n\t},\n};\n",
		},
	},
	{
		rule: "@typescript-eslint/only-throw-error",
		files: map[string]string{
			"Failure.ts": "export const shop = 'corner';\n// What the caller sees.\nexport class Failure {}\n",
			"Caller.ts":  "import { Failure } from './Failure';\nthrow new Failure();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Failure.ts": "export const shop = 'corner';\nexport class Failure extends Error {}\n",
		},
	},
	{
		rule: "@typescript-eslint/no-base-to-string",
		files: map[string]string{
			"Order.ts":  "export const shop = 'corner';\n// What a customer placed.\nexport class Order {\n\tprice = 1;\n}\n",
			"Caller.ts": "import { Order } from './Order';\nexport const label = String(new Order());\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport class Order {\n\tprice = 1;\n" +
				"\ttoString() {\n\t\treturn 'order';\n\t}\n}\n",
		},
	},
	// The tag is read off the declaration a call resolves to.
	{
		rule: "@typescript-eslint/no-deprecated",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// Sends the order to the warehouse.\n" +
				"export function submitOrder(): void {}\n",
			"Caller.ts": "import { submitOrder } from './Order';\nsubmitOrder();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\n/** @deprecated Use placeOrder. */\n" +
				"export function submitOrder(): void {}\n",
		},
	},
	// A member that restates a package's own `any` is excused, which rests on the package's declaration of it. The
	// interface is global, since a member written in `declare module 'ledger'` is excused before that is read.
	{
		rule: "@typescript-eslint/no-explicit-any",
		files: map[string]string{
			"node_modules/ledger/package.json": `{ "name": "ledger", "version": "1.0.0", "types": "index.d.ts" }`,
			"node_modules/ledger/index.d.ts": "// The books.\nexport {};\n" +
				"declare global {\n\tinterface Ledger {\n\t\tpost(entry: any): void;\n\t}\n}\n",
			"Books.ts": "import 'ledger';\n" +
				"declare global {\n\tinterface Ledger {\n\t\tpost(entry: any): void;\n\t}\n}\n",
		},
		judged: "Books.ts",
		edited: map[string]string{
			"node_modules/ledger/index.d.ts": "export {};\n" +
				"declare global {\n\tinterface Ledger {\n\t\tpost(entry: string): void;\n\t}\n}\n",
		},
	},
	// A specifier's `path` is compared with the file the type is declared in.
	{
		rule: "@typescript-eslint/no-floating-promises",
		files: map[string]string{
			"Queue.ts": "export const shop = 'corner';\n// A write the queue finishes by itself.\n" +
				"export class SafeWrite extends Promise<void> {}\n" +
				"export declare function write(): SafeWrite;\n",
			"Caller.ts": "import { write } from './Queue';\nwrite();\n",
		},
		judged: "Caller.ts",
		option: `{ "allowForKnownSafePromises": [{ "from": "file", "name": "SafeWrite", "path": "Queue.ts" }] }`,
		edited: map[string]string{
			"Queue.ts": "export { SafeWrite, write } from './Store';\n",
			"Store.ts": "export const shop = 'corner';\nexport class SafeWrite extends Promise<void> {}\n" +
				"export declare function write(): SafeWrite;\n",
		},
	},
	// A call that catches everything itself has words of its own while it has no answer, which may come from another
	// file.
	{
		rule: "@typescript-eslint/no-floating-promises",
		files: map[string]string{
			"Shop.ts": "export const shop = 'corner';\n// The orders.\n" +
				"export declare function load(/* when */ hour?: number): Promise<void>;\n",
			"Caller.ts": "import { load } from './Shop';\n" +
				"const pay = async () => { try { return await load(); } catch { return undefined; } };\n" +
				"export const begin = () => { pay(); };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "export const shop = 'corner';\nexport declare function load(hour?: number): Promise<string>;\n",
		},
	},
	// Whether a test is Node's own is read through the file that hands it on.
	{
		rule: "@typescript-eslint/no-floating-promises",
		files: map[string]string{
			"node.d.ts": "declare module 'node:test' {\n" +
				"\texport function test(name: string, run: () => void): Promise<void>;\n}\n",
			"Checks.ts": "export const shop = 'corner';\n// What every check runs with.\nexport { test } from 'node:test';\n",
			"Caller.ts": "import { test } from './Checks';\ntest('a', () => {});\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Checks.ts": "export const shop = 'corner';\n" +
				"export declare function test(name: string, run: () => void): Promise<void>;\n",
		},
	},
	// So is whether the `exit` a file of tests calls is Node's.
	{
		rule: "@typescript-eslint/no-floating-promises",
		files: map[string]string{
			"node.d.ts": "declare module 'node:test' {\n" +
				"\texport function test(name: string, run: () => void): Promise<void>;\n}\n" +
				"declare namespace NodeJS {\n\tinterface Process {\n\t\texit(code?: number): never;\n\t}\n}\n" +
				"declare var process: NodeJS.Process;\ndeclare module 'node:process' {\n\texport = process;\n}\n",
			"Leave.ts": "export const shop = 'corner';\n// How every program ends.\nexport { exit } from 'node:process';\n",
			"Caller.ts": "import { test } from 'node:test';\nimport { exit } from './Leave';\n" +
				"test('a', () => {});\nexit();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Leave.ts": "export const shop = 'corner';\nexport declare function exit(): void;\n",
		},
	},
	// Whether the callback lands in a rest parameter is read off the parameter's dots.
	{
		rule: "@typescript-eslint/no-misused-promises",
		files: map[string]string{
			"Window.ts": "// Runs each listener when the window closes.\n" +
				"export function onClose(...listeners: (() => void)[]): void {}\n",
			"Caller.ts": "import { onClose } from './Window';\nonClose(async () => {});\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Window.ts": "export function onClose(listeners: (() => void)[]): void {}\n",
		},
	},
	// Node's `off` never runs the function it's handed, and one of ours may. Which of the two a caller reaches is
	// written in another file.
	{
		rule: "@typescript-eslint/no-misused-promises",
		files: map[string]string{
			"tsconfig.json": nodeTypesTsconfig,
			"node_modules/@types/node/package.json": `{ "name": "@types/node", "version": "26.6.12", ` +
				`"types": "index.d.ts" }`,
			"node_modules/@types/node/index.d.ts": "declare module 'node:events' {\n\texport class EventEmitter {\n" +
				"\t\toff(name: string, listener: () => void): this;\n\t}\n}\n",
			"Own.ts": "export const shop = 'corner';\n// Tells the shop what happens.\n" +
				"export declare class EventEmitter {\n\toff(name: string, listener: () => void): this;\n}\n",
			"Shop.ts": "import type { EventEmitter } from 'node:events';\n// Hears of each sale.\n" +
				"export declare const sales: EventEmitter;\n",
			"Caller.ts": "import { sales } from './Shop';\ndeclare function save(): Promise<void>;\n" +
				"sales.off('sold', save);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "import type { EventEmitter } from './Own';\nexport declare const sales: EventEmitter;\n",
		},
	},
	// A promise's own `finally` waits for the function it's handed, and one of ours may not.
	{
		rule: "@typescript-eslint/strict-void-return",
		files: map[string]string{
			"Own.ts": "export const shop = 'corner';\n// Work the shop has begun.\n" +
				"export interface Promise<Given> extends PromiseLike<Given> {\n" +
				"\tfinally(run: () => void): Promise<Given>;\n}\n",
			"Shop.ts": "export const shop = 'corner';\n// The day's sales.\n" +
				"export declare const sales: Promise<void>;\n",
			"Caller.ts": "import { sales } from './Shop';\ndeclare function save(): Promise<void>;\n" +
				"await sales.finally(save);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shop.ts": "import type { Promise } from './Own';\nexport const shop = 'corner';\n" +
				"export declare const sales: Promise<void>;\n",
		},
	},
	// Spreading an instance loses its methods, so the class's members are read where it is declared.
	{
		rule: "@typescript-eslint/no-misused-spread",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// What a customer placed.\nexport class Order {\n" +
				"\tprice = 1;\n}\n",
			"Caller.ts": "import { Order } from './Order';\nexport const copy = { ...new Order() };\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Order.ts": "export const shop = 'corner';\nexport class Order {\n\tprice = 1;\n\ttotal() {\n" +
				"\t\treturn this.price;\n\t}\n}\n",
		},
	},
	// An enum merged across two files takes its kind from the other file's first member.
	{
		rule: "@typescript-eslint/no-mixed-enums",
		files: map[string]string{
			"Status.ts": "export const shop = 'corner';\n// Where an order stands.\nexport enum Status {\n" +
				"\tPlaced = 1,\n}\n",
			"Refunds.ts": "import { Status } from './Status';\n" +
				"declare module './Status' {\n\tenum Status {\n\t\tRefunded = 'refunded',\n\t}\n}\n" +
				"export const placed = Status.Placed;\n",
		},
		judged: "Refunds.ts",
		edited: map[string]string{
			"Status.ts": "export const shop = 'corner';\nexport enum Status {\n\tPlaced = 'placed',\n}\n",
		},
	},
	// A script's own `require` shadows Node's, and an ambient one does not.
	{
		rule: "@typescript-eslint/no-require-imports",
		files: map[string]string{
			"tsconfig.json": scriptsTsconfig,
			"Loader.ts": "declare const shop: string;\n// Finds a part by its name.\n" +
				"function require(name: string) {\n\treturn name;\n}\n",
			"Caller.ts": "export const part = require('wheel');\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Loader.ts": "declare const shop: string;\ndeclare function require(name: string): string;\n",
		},
	},
	// Which parameter an argument fills turns on whether the last one is a rest.
	{
		rule: "@typescript-eslint/no-unsafe-argument",
		files: map[string]string{
			"Ledger.ts": "// Adds each amount to the books.\nexport function record(...amounts: number[]): void {}\n",
			"Caller.ts": "import { record } from './Ledger';\ndeclare const input: any;\nrecord(1, input);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{"Ledger.ts": "export function record(amounts: number): void {}\n"},
	},
	// The enum a member belongs to is the parent of its declaration.
	{
		rule: "@typescript-eslint/no-unsafe-enum-comparison",
		files: map[string]string{
			"Status.ts": "export const shop = 'corner';\n// Where an order stands.\nenum Status {\n\tPlaced,\n" +
				"\tShipped,\n}\n" +
				"export const placed: Status = Status.Placed;\nexport const shipped: Status = Status.Shipped;\n",
			"Caller.ts": "import { placed, shipped } from './Status';\nexport const same = placed === shipped;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Status.ts": "export const shop = 'corner';\nenum Status {\n\tPlaced,\n\tShipped,\n}\nenum Delivery {\n" +
				"\tWaiting,\n\tShipped,\n}\n" +
				"export const placed: Status = Status.Placed;\nexport const shipped: Delivery = Delivery.Shipped;\n",
		},
	},
	// A default for a rest parameter's value is judged differently from one for an ordinary parameter.
	{
		rule: "@typescript-eslint/no-useless-default-assignment",
		files: map[string]string{
			"Formatter.ts": "// Writes amounts on a receipt.\n" +
				"export type Formatter = (...amounts: number[][]) => string;\n",
			"Receipt.ts": "import type { Formatter } from './Formatter';\n" +
				"export const format: Formatter = (amounts = []) => amounts.join();\n",
		},
		judged: "Receipt.ts",
		edited: map[string]string{
			"Formatter.ts": "export type Formatter = (amounts: number[]) => string;\n",
		},
	},
	// An array of a type parameter is an array of strings when its constraint, read off its declaration, is.
	{
		rule:   "@typescript-eslint/require-array-sort-compare",
		option: `{ "ignoreStringArrays": true }`,
		files: map[string]string{
			"Shelf.ts": "// Puts the items in order.\n" +
				"export declare function arranged(arrange: <Item extends string>(items: Item[]) => Item[]): void;\n",
			"Caller.ts": "import { arranged } from './Shelf';\narranged((items) => items.sort());\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Shelf.ts": "export declare function arranged(arrange: <Item extends number>(items: Item[]) => Item[]): void;\n",
		},
	},
	// A specifier's `path` is compared with the file the type is declared in.
	{
		rule: "@typescript-eslint/restrict-template-expressions",
		files: map[string]string{
			"Order.ts": "export const shop = 'corner';\n// The number printed on the order.\n" +
				"export class OrderNumber {\n\tdigits = '1';\n}\n",
			"Caller.ts": "import { OrderNumber } from './Order';\n" +
				"export const label = `order ${new OrderNumber()}`;\n",
		},
		judged: "Caller.ts",
		option: `{ "allow": [{ "from": "file", "name": "OrderNumber", "path": "Order.ts" }] }`,
		edited: map[string]string{
			"Order.ts":       "export { OrderNumber } from './OrderNumber';\n",
			"OrderNumber.ts": "export const shop = 'corner';\nexport class OrderNumber {\n\tdigits = '1';\n}\n",
		},
	},
	// In JavaScript a callback takes its whole signature from the type its comment names, dots and all.
	{
		rule: "@typescript-eslint/use-unknown-in-catch-callback-variable",
		files: map[string]string{
			"tsconfig.json": typedJavaScriptTsconfig,
			"Handler.ts": "// Hears of every failure.\nexport type Handler = (...errors: unknown[]) => void;\n" +
				"export declare function load(): Promise<void>;\n",
			"Caller.js": "import { load } from './Handler';\n" +
				"load().catch(/** @type {import('./Handler').Handler} */ (error) => {});\n",
		},
		judged: "Caller.js",
		edited: map[string]string{
			"Handler.ts": "export type Handler = (errors: unknown[]) => void;\n" +
				"export declare function load(): Promise<void>;\n",
		},
	},
}

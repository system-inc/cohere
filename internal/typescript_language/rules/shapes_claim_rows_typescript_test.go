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

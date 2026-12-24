package rules

// nodeTypesTsconfig is a project that imports nexus by its alias and has Node's types installed.
const nodeTypesTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": ["node"],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// nexusFingerprintedShapesClaimRows are the rows of the nexus plugin's rules that have a program fingerprint.
var nexusFingerprintedShapesClaimRows = []shapesClaimRow{
	// A worker loads a file when an import on the way to it is used as a value, which the importing file says.
	{
		rule: "nexus/boundary-no-worker-translations-import",
		files: map[string]string{
			"translations/en.ts": "export const shop = 'corner';\n// An order's words.\n" +
				"export const Words = 'Order';\n",
			"WorkerMain.ts": "import { Region } from './Region';\n// Answers a request.\n" +
				"export default { Region };\n",
			"Region.ts": "import { Words } from './translations/en';\nexport const Region = Words;\n",
		},
		judged: "Region.ts",
		worker: "WorkerMain.ts",
		edited: map[string]string{
			"WorkerMain.ts": "import { Region } from './Region';\nexport type RegionType = typeof Region;\n" +
				"export default {};\n",
		},
	},
	// A worker's main enters by the module it imports first where that module enters first, which its own file says.
	{
		rule: "nexus/correctness-require-environment-entered-first",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/environment/EnterCloudflareWorkerEnvironment.ts": "// Enters it.\nexport {};\n",
			"Setup.ts": "// The worker's own.\nimport '@nexus/source/environment/EnterCloudflareWorkerEnvironment';\n" +
				"export const shop = 'corner';\n",
			"WorkerMain.ts": "import './Setup';\nexport default {};\n",
		},
		judged: "WorkerMain.ts",
		worker: "WorkerMain.ts",
		edited: map[string]string{
			"Setup.ts": "export const shop = 'corner';\n",
		},
	},
	// Node's globals are missing in a file a worker loads, which the files on the way to it say as above.
	{
		rule: "nexus/correctness-no-node-global-on-workerd",
		files: map[string]string{
			"WorkerMain.ts": "import { Region } from './Region';\n// Answers a request.\n" +
				"export default { Region };\n",
			"Region.ts": "export const Region = process.env.REGION;\n",
		},
		judged: "Region.ts",
		worker: "WorkerMain.ts",
		edited: map[string]string{
			"WorkerMain.ts": "import { Region } from './Region';\nexport type RegionType = typeof Region;\n" +
				"export default {};\n",
		},
	},
	// The call that replaces `Buffer.from` is named by the encoding it is given, whose type another file declares.
	{
		rule: "nexus/consistency-no-node-buffer",
		files: map[string]string{
			"tsconfig.json":                         nodeTypesTsconfig,
			"node_modules/@types/node/package.json": `{ "name": "@types/node", "types": "index.d.ts" }`,
			"node_modules/@types/node/index.d.ts": "interface BufferConstructor {\n" +
				"\tfrom(text: string, encoding?: string): Uint8Array;\n}\ndeclare var Buffer: BufferConstructor;\n",
			"libraries/nexus/source/encoding/ByteEncoding.ts": "export const shop = 'corner';\n" +
				"// Reads bytes out of text.\nexport declare function base64ToBytes(text: string): Uint8Array;\n",
			"Encoding.ts": "export const shop = 'corner';\n// How an order's text holds its bytes.\n" +
				"export const Encoding = 'base64';\n",
			"Caller.ts": "import { Encoding } from './Encoding';\n" +
				"export const decode = (text: string): Uint8Array => Buffer.from(text, Encoding);\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Encoding.ts": "export const shop = 'corner';\nexport const Encoding = 'hex';\n",
		},
	},
	// A construction is an API function when the class it names extends nexus's, which the class's own file says.
	{
		rule: "nexus/consistency-require-api-function-export-name",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/api/ApiFunction.ts": "export const shop = 'corner';\n" +
				"// What every request is declared with.\nexport class ApiFunction {\n" +
				"\tconstructor(readonly options: { readonly identifier: string }) {}\n}\n",
			"libraries/nexus/source/api/ApiReadFunction.ts": "import { ApiFunction } from './ApiFunction';\n" +
				"// A request that only reads.\nexport class ApiReadFunction extends ApiFunction {}\n",
			"Caller.ts": "import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';\n" +
				"export const GetPost = new ApiReadFunction({ identifier: 'Post' });\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"libraries/nexus/source/api/ApiReadFunction.ts": "export class ApiReadFunction {\n" +
				"\tconstructor(readonly options: { readonly identifier: string }) {}\n}\n",
		},
	},
	// An instance is a declaration, and so exported data, when its class says so where it is declared.
	{
		rule: "nexus/consistency-require-constant-casing",
		files: map[string]string{
			"Declaration.ts": "export const shop = 'corner';\n// What a class of declarations implements.\n" +
				"export interface DeclarationInterface {}\n",
			"Read.ts": "import type { DeclarationInterface } from './Declaration';\n// A request that only reads.\n" +
				"export class ReadFunction implements DeclarationInterface {}\n",
			"Caller.ts": "import { ReadFunction } from './Read';\nexport const PostRead = new ReadFunction();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{"Read.ts": "export class ReadFunction {}\n"},
	},
	// An import used only as a type loads nothing, so whether two files load each other is read in both.
	{
		rule: "nexus/correctness-no-import-cycle-load-time-read",
		files: map[string]string{
			"Limit.ts": "import { Doubled } from './Caller';\n// The most an order holds.\nexport const Limit = 2;\n" +
				"export const read = (): number => Doubled;\n",
			"Caller.ts": "import { Limit } from './Limit';\nexport const Doubled: number = Limit * 2;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Limit.ts": "import { Doubled } from './Caller';\nexport const Limit = 2;\n" +
				"export type DoubledType = typeof Doubled;\n",
		},
	},
	// A value is an instant by its type, which the file that declares it gives.
	{
		rule: "nexus/correctness-no-instant-operator",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/time/Instant.ts": "export interface InstantType {\n\treadonly instant: true;\n}\n" +
				"export declare const Instant: { fromDate(at: unknown): InstantType };\n",
			"Hours.ts": "export const shop = 'corner';\n// When the shop opened and closed.\n" +
				"export declare const opened: Date;\nexport declare const closed: Date;\n",
			"Caller.ts": "import { closed, opened } from './Hours';\nexport const isOpen = closed < opened;\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Hours.ts": "export const shop = 'corner';\nexport declare const opened: number;\n" +
				"export declare const closed: number;\n",
		},
	},
	// A file only next.config loads is never bundled, so what next.config imports is read there.
	{
		rule: "nexus/correctness-no-load-time-import-meta-path",
		files: map[string]string{
			"next.config.ts": "import { Here } from './Here';\n// Where the shop's pages are.\n" +
				"export default { Here };\n",
			"Here.ts": "export const Here = import.meta.dirname;\n",
		},
		judged: "Here.ts",
		edited: map[string]string{"next.config.ts": "export default {};\n"},
	},
	// The message names the calls nexus's Json has, and the interface that types it is in a file of its own.
	{
		rule: "nexus/correctness-no-raw-json",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/serialization/JsonInterface.ts": "export const shop = 'corner';\n" +
				"// How JSON text is written and read.\nexport interface JsonInterface {\n" +
				"\tserialize(value: unknown): string;\n\tdeserialize(text: string): unknown;\n" +
				"\tdeserializeOrThrow(text: string): unknown;\n}\n",
			"libraries/nexus/source/serialization/Json.ts": "import type { JsonInterface } from './JsonInterface';\n" +
				"// The one place JSON text is read.\nexport declare const Json: JsonInterface;\n",
			"Caller.ts": "export const order: unknown = JSON.parse('{}');\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"libraries/nexus/source/serialization/JsonInterface.ts": "export const shop = 'corner';\n" +
				"export interface JsonInterface {}\n",
		},
	},
	// A read of `getTime` is an instant's by the type of the value it is read off, which another file declares.
	{
		rule: "nexus/correctness-no-unitless-instant-number",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/time/Instant.ts": "export interface InstantType {\n\treadonly instant: true;\n}\n" +
				"export declare const Instant: { fromDate(at: unknown): InstantType };\n",
			"Hours.ts": "export const shop = 'corner';\n// When the shop opened.\n" +
				"export declare const opened: Date;\n",
			"Caller.ts": "import { opened } from './Hours';\nexport const read = opened.getTime();\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Hours.ts": "export const shop = 'corner';\nexport declare const opened: { getTime(): number };\n",
		},
	},
	// A call narrows what a catch handles when it answers a boolean, which the function's own file says.
	{
		rule: "nexus/correctness-require-narrow-catch",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/errors/Bug.ts": "export const shop = 'corner';\n// Sends a bug on up.\n" +
				"export declare function rethrowIfBug(error: unknown): void;\n",
			"Errors.ts": "export const shop = 'corner';\n// Whether an order was never placed.\n" +
				"export declare function isMissing(error: unknown): boolean;\n",
			"Caller.ts": "import { isMissing } from './Errors';\n" +
				"export function read(load: () => string): string {\n\ttry {\n\t\treturn load();\n" +
				"\t} catch(error) {\n\t\tif(isMissing(error)) return '';\n\t\tthrow error;\n\t}\n}\n",
		},
		judged: "Caller.ts",
		edited: map[string]string{
			"Errors.ts": "export const shop = 'corner';\n" +
				"export declare function isMissing(error: unknown): string;\n",
		},
	},
	// A file next.config loads may import Node, so what next.config imports is read there.
	{
		rule: "nexus/import-no-node-builtin",
		files: map[string]string{
			"tsconfig.json": nexusPathsTsconfig,
			"libraries/nexus/source/file-system/File.ts": "export const shop = 'corner';\n// Reads a file.\n" +
				"export declare function read(path: string): string;\n",
			"next.config.ts": "import './Settings';\n// How the shop's pages are built.\nexport default {};\n",
			"Settings.ts":    "import * as NodeFileSystem from 'node:fs';\nexport const Files = NodeFileSystem;\n",
		},
		judged: "Settings.ts",
		edited: map[string]string{"next.config.ts": "export default {};\n"},
	},
}

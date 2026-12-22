package rules

// The modules nexus's API functions sit in, where the configuration's `paths` map the module the rule reads.
const (
	fingerprintRowApiFunction        = "libraries/nexus/source/api/ApiFunction.ts"
	fingerprintRowApiFunctionExports = "libraries/nexus/source/api/ApiFunctionExports.ts"
	fingerprintRowApiFunctionClass   = "libraries/nexus/source/api/ApiFunctionClass.ts"
)

// nexusSchemaFingerprintRows are the rows of nexus's derived rules that judge by the schema types and the API function
// class nexus exports. Each keeps what the mapped module exports in a file that module reaches and the judged one
// doesn't, so only a fingerprint that follows the module's imports sees the edit.
var nexusSchemaFingerprintRows = []fingerprintRow{
	{
		rule: "nexus/consistency-require-api-function-export-name",
		data: "a barrel between ApiFunction.ts and the class",
		files: map[string]string{
			fingerprintRowApiFunction:        "export * from './ApiFunctionExports';\n",
			fingerprintRowApiFunctionExports: "export {};\n",
			fingerprintRowApiFunctionClass: "export class ApiFunction {\n" +
				"    constructor(readonly options: { readonly identifier: string }) {}\n}\n",
		},
		judged: "source/orders/Orders.ts",
		source: "import { ApiFunction } from '@nexus/source/api/ApiFunctionClass';\n" +
			"export const list = new ApiFunction({ identifier: 'listOrders' });\n",
		edit: writing(fingerprintRowApiFunctionExports, "export { ApiFunction } from './ApiFunctionClass';\n"),
	},
	{
		rule: "nexus/consistency-require-schema-field-by-reference",
		data: "a barrel between SchemaInterface.ts and the interface",
		files: map[string]string{
			fingerprintRowSchemaInterface: "export * from './SchemaExports';\n",
			fingerprintRowSchemaExports:   "export {};\n",
			fingerprintRowSchemaTypes:     "export interface SchemaInterface<Output> { decode(): Output }\n",
			"libraries/nexus/source/schema/Schema.ts": "export declare function input(fields: object): object;\n" +
				"export declare function string(): object;\n",
		},
		judged: "source/orders/Orders.ts",
		source: "import * as Schema from '@nexus/source/schema/Schema';\n" +
			"export const OrderInputSchema = Schema.input({ title: Schema.string() });\n",
		edit: writing(fingerprintRowSchemaExports, "export type { SchemaInterface } from './SchemaTypes';\n"),
	},
	{
		rule: "nexus/consistency-require-schema-name",
		data: "a supertype of SchemaInterface",
		files: map[string]string{
			fingerprintRowSchemaInterface: "import type { DecodingInterface } from './SchemaTypes';\n" +
				"export interface SchemaInterface<Output> extends DecodingInterface { decode(): Output }\n",
			fingerprintRowSchemaTypes: "export interface DecodingInterface { readonly encoding: string }\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const order = { decode: (): string => 'order' };\n",
		edit:   writing(fingerprintRowSchemaTypes, "export interface DecodingInterface {}\n"),
	},
	{
		// SchemaInterface.ts imports both declaration files either way, and before `kit`, so no file's name, text or
		// place in the load order moves with `types`.
		rule: "nexus/consistency-require-schema-name",
		data: "where the module's import resolves, among files it already reaches",
		files: map[string]string{
			fingerprintRowSchemaInterface: "export type { LooseMarker } from 'kit/loose';\n" +
				"export type { StrictMarker } from 'kit/strict';\nexport type { SchemaInterface } from 'kit';\n",
			"node_modules/kit/package.json": `{ "name": "kit", "types": "strict.d.ts" }`,
			"node_modules/kit/loose.d.ts": "export interface SchemaInterface<T> { readonly id: string; of?: T }\n" +
				"export interface LooseMarker {}\n",
			"node_modules/kit/strict.d.ts": "export interface SchemaInterface<T> { decode(): string; of?: T }\n" +
				"export interface StrictMarker {}\n",
		},
		judged: "source/orders/Orders.ts",
		source: "export const order = { id: 'order' };\n",
		edit:   writing("node_modules/kit/package.json", `{ "name": "kit", "types": "loose.d.ts" }`),
	},
}

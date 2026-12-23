package rules

import "strings"

// The modules nexus's API functions sit in, where the configuration's `paths` map the module the rule reads.
const (
	fingerprintRowApiFunction        = "libraries/nexus/source/api/ApiFunction.ts"
	fingerprintRowApiFunctionExports = "libraries/nexus/source/api/ApiFunctionExports.ts"
	fingerprintRowApiFunctionClass   = "libraries/nexus/source/api/ApiFunctionClass.ts"
)

// The files the schema rows added below share: nexus's schema folder, the builders and the class they return, a schema
// interface a plain object meets and one nothing here meets, and a judged file declaring neither.
const (
	fingerprintRowSchemaFolder     = "libraries/nexus/source/schema/"
	fingerprintRowNamedSchema      = "export const orderSchema = { id: 'order' };\n"
	fingerprintRowSchemaMet        = "export interface SchemaInterface<Output> { readonly id: string; of?: Output }\n"
	fingerprintRowSchemaUnmet      = "export interface SchemaInterface<Output> { decode(): string; of?: Output }\n"
	fingerprintRowSchemaExportsMet = "export type { MetInterface as SchemaInterface } from './Met';\n"
	fingerprintRowStringSchema     = "export class StringSchema {\n    readonly kind: string = 'String';\n" +
		"    optional(): StringSchema {\n        return this;\n    }\n}\n" +
		"export function string(): StringSchema {\n    return new StringSchema();\n}\n"
	fingerprintRowInputBuilder = "export function input<Fields>(fields: Fields): Fields {\n    return fields;\n}\n"
	fingerprintRowKindSchema   = "export interface SchemaInterface<Output> { readonly kind: string; of?: Output }\n"
	fingerprintRowOptionalPost = "const postTitle = string();\n" +
		"export const CreatePost = input({ title: postTitle.optional() });\n"
	fingerprintRowPostFromSchema = "import { input, string } from '@nexus/source/schema/Schema';\n" +
		fingerprintRowOptionalPost
	fingerprintRowFormFolder = "libraries/structure/source/components/forms/hooks/"
)

// schemaNameFingerprintRow is a row of nexus/consistency-require-schema-name over nexus's schema folder: files are
// named from that folder, and so is edited.
func schemaNameFingerprintRow(
	data string,
	files map[string]string,
	source string,
	edited string,
	after string,
) fingerprintRow {
	return schemaFingerprintRow("nexus/consistency-require-schema-name", data, files, source, edited, after)
}

// schemaFieldFingerprintRow is schemaNameFingerprintRow for nexus/consistency-require-schema-field-by-reference.
func schemaFieldFingerprintRow(
	data string,
	files map[string]string,
	source string,
	edited string,
	after string,
) fingerprintRow {
	return schemaFingerprintRow("nexus/consistency-require-schema-field-by-reference", data, files, source, edited,
		after)
}

// schemaFieldFormFingerprintRow is a row where the file declaring useForm turns its parameter's schema from nexus's
// ObjectSchema into any schema, so the judged file's call stops being a form's. That file and between are in
// Structure's forms folder, and the judged file imports useForm.ts there.
func schemaFieldFormFingerprintRow(data string, between map[string]string, declaring string) fingerprintRow {
	files := map[string]string{
		fingerprintRowSchemaInterface: fingerprintRowKindSchema,
		fingerprintRowSchemaFolder + "ObjectSchema.ts": "export class ObjectSchema {\n" +
			"    readonly kind: string = 'Object';\n    constructor(readonly fields: object) {}\n}\n",
		fingerprintRowSchemaFolder + "Schema.ts": "import { ObjectSchema } from './ObjectSchema';\n" +
			"export function object(fields: object): ObjectSchema {\n    return new ObjectSchema(fields);\n}\n" +
			fingerprintRowStringSchema,
		fingerprintRowFormFolder + declaring: "import type { ObjectSchema } from " +
			"'@nexus/source/schema/ObjectSchema';\n" +
			"export declare function useForm(options: { readonly schema: ObjectSchema }): unknown;\n",
	}
	for name, text := range between {
		files[fingerprintRowFormFolder+name] = text
	}
	return fingerprintRow{
		rule:   "nexus/consistency-require-schema-field-by-reference",
		data:   data,
		files:  files,
		judged: "source/orders/Orders.ts",
		source: "import { object, string } from '@nexus/source/schema/Schema';\n" +
			"import { useForm } from '@structure/source/components/forms/hooks/useForm';\n" +
			"export const Form = useForm({ schema: object({ title: string() }) });\n",
		edit: writing(fingerprintRowFormFolder+declaring,
			"import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';\n"+
				"export declare function useForm(options: { readonly schema: SchemaInterface<string> }): unknown;\n"),
		movesTypes: true,
	}
}

// schemaFingerprintRow is ruleName's row over nexus's schema folder, judging a file of the project's.
func schemaFingerprintRow(
	ruleName string,
	data string,
	files map[string]string,
	source string,
	edited string,
	after string,
) fingerprintRow {
	held := map[string]string{}
	for name, text := range files {
		held[fingerprintRowSchemaFolder+name] = text
	}
	return fingerprintRow{
		rule:   ruleName,
		data:   data,
		files:  held,
		judged: "source/orders/Orders.ts",
		source: source,
		edit:   writing(fingerprintRowSchemaFolder+edited, after),
	}
}

// movingTypes is row, saying its edit moves the judged file's type fingerprint.
func movingTypes(row fingerprintRow) fingerprintRow {
	row.movesTypes = true
	return row
}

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
	schemaNameFingerprintRow("a barrel between SchemaInterface.ts and the interface",
		map[string]string{
			"SchemaInterface.ts": "export * from './SchemaExports';\n",
			"SchemaExports.ts":   fingerprintRowSchemaExportsMet,
			"Met.ts":             "export interface MetInterface<Output> { readonly id: string; of?: Output }\n",
			"Unmet.ts":           "export interface UnmetInterface<Output> { decode(): string; of?: Output }\n",
		},
		fingerprintRowNamedSchema, "SchemaExports.ts",
		"export type { UnmetInterface as SchemaInterface } from './Unmet';\n"),
	schemaNameFingerprintRow("the class entity returns",
		map[string]string{
			"DraftEntity.ts": "export class DraftEntity {\n    readonly kind = 'Draft';\n}\n",
			"KeptEntity.ts":  "export class KeptEntity {\n    readonly kind = 'Kept';\n}\n",
			"Builders.ts": "import type { DraftEntity } from './DraftEntity';\n" +
				"export declare function entity(): DraftEntity;\n",
			"Schema.ts": "export * from './Builders';\n",
		},
		"import { KeptEntity } from '@nexus/source/schema/KeptEntity';\n"+
			"export const AccountStore = new KeptEntity();\n",
		"Builders.ts", "import type { KeptEntity } from './KeptEntity';\n"+
			"export declare function entity(): KeptEntity;\n"),
	schemaNameFingerprintRow("the interface belongsTo takes its target as",
		map[string]string{
			"DraftEntity.ts": "export interface DraftEntityInterface { readonly name: string }\n",
			"KeptEntity.ts":  "export interface KeptEntityInterface { readonly name: string }\n",
			"Builders.ts": "import type { DraftEntityInterface } from './DraftEntity';\n" +
				"export declare function belongsTo(target: () => DraftEntityInterface): object;\n",
			"Schema.ts": "export * from './Builders';\n",
		},
		"import type { KeptEntityInterface } from '@nexus/source/schema/KeptEntity';\n"+
			"class AccountEntity implements KeptEntityInterface {\n    readonly name = 'Account';\n}\n"+
			"export const AccountStore = new AccountEntity();\n",
		"Builders.ts", "import type { KeptEntityInterface } from './KeptEntity';\n"+
			"export declare function belongsTo(target: () => KeptEntityInterface): object;\n"),
	schemaNameFingerprintRow("a barrel between SchemaInterface.ts and the output type",
		map[string]string{
			"DraftOutput.ts":     "export type DraftOutputType<Schema> = { readonly draft: Schema };\n",
			"KeptOutput.ts":      "export type KeptOutputType<Schema> = { readonly kept: Schema };\n",
			"Outputs.ts":         "export type { DraftOutputType as SchemaOutputType } from './DraftOutput';\n",
			"SchemaInterface.ts": "export * from './Outputs';\n",
		},
		"import type { KeptOutputType } from '@nexus/source/schema/KeptOutput';\n"+
			"export type Account = KeptOutputType<string>;\n",
		"Outputs.ts", "export type { KeptOutputType as SchemaOutputType } from './KeptOutput';\n"),
	schemaNameFingerprintRow("the file SchemaInterface's name maps to", nil, fingerprintRowNamedSchema,
		"SchemaInterface.ts", fingerprintRowSchemaUnmet),
	movingTypes(schemaNameFingerprintRow("the type of the value the judged const holds",
		map[string]string{
			"SchemaInterface.ts": fingerprintRowSchemaMet,
			"Build.ts":           "export function build() {\n    return { id: 'order' };\n}\n",
		},
		"import { build } from '@nexus/source/schema/Build';\nexport const orderSchema = build();\n",
		"Build.ts", "export function build() {\n    return { size: 1 };\n}\n")),
	schemaFieldFingerprintRow("a supertype of SchemaInterface",
		map[string]string{
			"SchemaInterface.ts": "import type { ShapeInterface } from './Shape';\n" +
				"export interface SchemaInterface<Output> extends ShapeInterface { of?: Output }\n",
			"Shape.ts":  "export interface ShapeInterface { readonly kind: string }\n",
			"Schema.ts": fingerprintRowStringSchema + fingerprintRowInputBuilder,
		},
		fingerprintRowPostFromSchema, "Shape.ts",
		"export interface ShapeInterface { readonly kind: string; decode(): string }\n"),
	schemaFieldFingerprintRow("a barrel between Schema.ts and a builder",
		map[string]string{
			"SchemaInterface.ts": fingerprintRowKindSchema,
			"Strings.ts":         fingerprintRowStringSchema,
			"Input.ts":           fingerprintRowInputBuilder,
			"DraftInput.ts":      "export function draftInput(fields: object): object {\n    return fields;\n}\n",
			"Builders.ts":        "export { draftInput as input } from './DraftInput';\n",
			"Schema.ts":          "export * from './Builders';\n",
		},
		"import { input } from '@nexus/source/schema/Input';\nimport { string } from '@nexus/source/schema/Strings';\n"+
			"export const CreatePost = input({ title: string() });\n",
		"Builders.ts", "export { input } from './Input';\n"),
	schemaFieldFingerprintRow("the class a builder returns, through the module",
		map[string]string{
			"SchemaInterface.ts": fingerprintRowKindSchema,
			"Strings.ts":         fingerprintRowStringSchema,
			"PlainSchema.ts":     "export class PlainSchema {\n    readonly kind = 'Plain';\n}\n",
			"InputSchema.ts": "export class InputSchema {\n    readonly kind = 'Input';\n" +
				"    merge(fields: object): InputSchema {\n        void fields;\n        return this;\n    }\n}\n",
			"Builders.ts": "import { PlainSchema } from './PlainSchema';\n" +
				"export declare function input(fields: object): PlainSchema;\n",
			"Schema.ts": "export * from './Builders';\n",
		},
		"import { InputSchema } from '@nexus/source/schema/InputSchema';\n"+
			"import { string } from '@nexus/source/schema/Strings';\n"+
			"export const CreatePost = new InputSchema().merge({ title: string() });\n",
		"Builders.ts", "import { InputSchema } from './InputSchema';\n"+
			"export declare function input(fields: object): InputSchema;\n"),
	schemaFieldFormFingerprintRow("what a form's parameter takes, in the file that declares the form", nil,
		"useForm.ts"),
	schemaFieldFormFingerprintRow("what a form's parameter takes, through a file that exports the form again",
		map[string]string{"useForm.ts": "export { useForm } from './FormHook';\n"}, "FormHook.ts"),
	movingTypes(schemaFieldFingerprintRow("the type of the schema a field is chained from",
		map[string]string{
			"SchemaInterface.ts": fingerprintRowKindSchema,
			"Strings.ts":         fingerprintRowStringSchema,
			"Input.ts":           fingerprintRowInputBuilder,
			"Schema.ts":          "export { input } from './Input';\n",
		},
		"import { input } from '@nexus/source/schema/Input';\nimport { string } from '@nexus/source/schema/Strings';\n"+
			fingerprintRowOptionalPost,
		"Strings.ts", strings.ReplaceAll(fingerprintRowStringSchema, "readonly kind", "readonly size"))),
	{
		rule: "nexus/consistency-require-api-function-export-name",
		data: "a base of the class the export is made from",
		files: map[string]string{
			fingerprintRowApiFunction: "export class ApiFunction {\n" +
				"    constructor(readonly options: { readonly identifier: string }) {}\n}\n",
			"libraries/nexus/source/api/ReadBase.ts": "export class ReadBase {\n" +
				"    constructor(readonly options: { readonly identifier: string }) {}\n}\n",
			"libraries/nexus/source/api/ApiReadFunction.ts": "import { ReadBase } from './ReadBase';\n" +
				"export class ApiReadFunction extends ReadBase {}\n",
		},
		judged: "source/orders/Orders.ts",
		source: "import { ApiReadFunction } from '@nexus/source/api/ApiReadFunction';\n" +
			"export const list = new ApiReadFunction({ identifier: 'listOrders' });\n",
		edit: writing("libraries/nexus/source/api/ReadBase.ts",
			"import { ApiFunction } from './ApiFunction';\nexport class ReadBase extends ApiFunction {}\n"),
		movesTypes: true,
	},
}

package rules

import (
	"maps"
	"strings"
)

// The files the serialization rows share: nexus's `Json` and its schema types, each declared in a file beside the
// module the rule reads, so a judged file reaches it without importing that module.
const (
	fingerprintRowJsonObject  = "libraries/nexus/source/serialization/JsonObject.ts"
	fingerprintRowJsonExports = "libraries/nexus/source/serialization/JsonExports.ts"
	fingerprintRowBaseSchema  = "libraries/nexus/source/schema/BaseSchema.ts"
	fingerprintRowBaseClass   = "libraries/nexus/source/schema/BaseClass.ts"
	fingerprintRowStamp       = "libraries/nexus/source/schema/Stamp.ts"
	fingerprintRowTextType    = "source/orders/TextType.ts"

	fingerprintRowJsonHeld = "export const Json = {\n    encode: (value: unknown): string => String(value),\n" +
		"    decodeOrThrow: (text: string): unknown => text,\n};\n"
	fingerprintRowReexportsJson  = "export { Json } from './JsonObject';\n"
	fingerprintRowCrossingSchema = "export interface SchemaInterface<Output> {\n" +
		"    encode(value: unknown): unknown;\n" +
		"    decode(value: unknown): Output;\n    serialize(value: unknown): string;\n}\n"
	fingerprintRowReexportsSchema = "export type { SchemaInterface } from './SchemaTypes';\n"
	fingerprintRowBaseHeld        = "export class BaseSchema {\n    encode(value: unknown): unknown {\n" +
		"        return value;\n    }\n" +
		"    serialize(value: unknown): string {\n        return String(value);\n    }\n}\n"
	fingerprintRowReexportsBase = "export { BaseSchema } from './BaseClass';\n"

	fingerprintRowImportsJson    = "import { Json } from '@nexus/source/serialization/JsonObject';\n"
	fingerprintRowWritesCrossing = fingerprintRowImportsJson +
		"import type { SchemaInterface } from '@nexus/source/schema/SchemaTypes';\n" +
		"export const write = (schema: SchemaInterface<string>, value: object): string =>\n" +
		"    Json.encode(schema.encode(value));\n"
	fingerprintRowWritesThroughBase = fingerprintRowImportsJson +
		"import type { BaseSchema } from '@nexus/source/schema/BaseClass';\n" +
		"export const write = (schema: BaseSchema, value: object): string => Json.encode(schema.encode(value));\n"
	fingerprintRowWritesStamp = fingerprintRowImportsJson +
		"import type { StampSchema } from '@nexus/source/schema/Stamp';\n" +
		"export const write = (schema: StampSchema, value: object): string => Json.encode(schema.encode(value));\n"
)

// schemaSerializationFingerprintRow is a row of nexus/correctness-require-schema-serialization, over a program whose
// two modules export `Json` and SchemaInterface from the files beside them. An empty text among files leaves one out.
func schemaSerializationFingerprintRow(
	data string,
	files map[string]string,
	source string,
	edited string,
	after string,
) fingerprintRow {
	held := map[string]string{
		fingerprintRowJson:            fingerprintRowReexportsJson,
		fingerprintRowJsonObject:      fingerprintRowJsonHeld,
		fingerprintRowSchemaInterface: fingerprintRowReexportsSchema,
		fingerprintRowSchemaTypes:     fingerprintRowCrossingSchema,
	}
	maps.Copy(held, files)
	maps.DeleteFunc(held, func(_ string, text string) bool { return text == "" })
	return fingerprintRow{
		rule:   "nexus/correctness-require-schema-serialization",
		data:   data,
		files:  held,
		judged: "source/orders/Orders.ts",
		source: source,
		edit:   writing(edited, after),
	}
}

// nexusSerializationFingerprintRows are the rows of the rule that sends a crossing to a schema's own serialize and
// deserialize. A crossing's value is an `object`, which may have no JSON text, so none of the findings carries a fix
// that would keep its file out of the cache.
var nexusSerializationFingerprintRows = []fingerprintRow{
	schemaSerializationFingerprintRow("the file Json's name maps to", map[string]string{fingerprintRowJson: ""},
		fingerprintRowWritesCrossing, fingerprintRowJson, fingerprintRowReexportsJson),
	schemaSerializationFingerprintRow("a barrel between Json.ts and Json",
		map[string]string{
			fingerprintRowJson:        "export * from './JsonExports';\n",
			fingerprintRowJsonExports: "export {};\n",
		},
		fingerprintRowWritesCrossing, fingerprintRowJsonExports, fingerprintRowReexportsJson),
	schemaSerializationFingerprintRow("the file SchemaInterface's name maps to",
		map[string]string{fingerprintRowSchemaInterface: ""},
		fingerprintRowWritesCrossing, fingerprintRowSchemaInterface, fingerprintRowReexportsSchema),
	schemaSerializationFingerprintRow("a barrel between SchemaInterface.ts and the interface",
		map[string]string{
			fingerprintRowSchemaInterface: "export * from './SchemaExports';\n",
			fingerprintRowSchemaExports:   "export {};\n",
		},
		fingerprintRowWritesCrossing, fingerprintRowSchemaExports, fingerprintRowReexportsSchema),
	schemaSerializationFingerprintRow("the file BaseSchema's name maps to",
		map[string]string{fingerprintRowBaseClass: fingerprintRowBaseHeld},
		fingerprintRowWritesThroughBase, fingerprintRowBaseSchema, fingerprintRowReexportsBase),
	schemaSerializationFingerprintRow("a barrel between BaseSchema.ts and the class",
		map[string]string{
			fingerprintRowBaseSchema:    "export * from './SchemaExports';\n",
			fingerprintRowSchemaExports: "export {};\n",
			fingerprintRowBaseClass:     fingerprintRowBaseHeld,
		},
		fingerprintRowWritesThroughBase, fingerprintRowSchemaExports, fingerprintRowReexportsBase),
	schemaSerializationFingerprintRow("the members of a schema the judged file doesn't import", nil,
		fingerprintRowImportsJson+
			"export const read = (text: string): string => Json.decodeOrThrow(text) as string;\n",
		fingerprintRowSchemaTypes, strings.Replace(fingerprintRowCrossingSchema, "    serialize(",
			"    deserialize(text: string): Output;\n    serialize(", 1)),
	movingTypes(schemaSerializationFingerprintRow("the members of the schema a crossing is written with",
		map[string]string{
			fingerprintRowSchemaTypes: strings.Replace(fingerprintRowCrossingSchema,
				"    serialize(value: unknown): string;\n", "", 1),
		},
		fingerprintRowWritesCrossing, fingerprintRowSchemaTypes, fingerprintRowCrossingSchema)),
	movingTypes(schemaSerializationFingerprintRow("the members Json has",
		map[string]string{fingerprintRowJsonObject: "export const Json = {};\n"},
		fingerprintRowWritesCrossing, fingerprintRowJsonObject, fingerprintRowJsonHeld)),
	movingTypes(schemaSerializationFingerprintRow("a base of the schema's class",
		map[string]string{
			fingerprintRowBaseSchema: fingerprintRowReexportsBase,
			fingerprintRowBaseClass:  fingerprintRowBaseHeld,
			fingerprintRowStamp: "export class StampSchema {\n    encode(value: unknown): unknown {\n" +
				"        return [value];\n    }\n}\n",
		},
		fingerprintRowWritesStamp, fingerprintRowStamp,
		"import { BaseSchema } from './BaseClass';\nexport class StampSchema extends BaseSchema {\n"+
			"    override encode(value: unknown): unknown {\n        return [value];\n    }\n}\n")),
	movingTypes(schemaSerializationFingerprintRow("the type a crossing's site declares for its text",
		map[string]string{fingerprintRowTextType: "export type TextType = string | undefined;\n"},
		"import type { TextType } from './TextType';\n"+
			strings.Replace(fingerprintRowWritesCrossing, "): string =>", "): TextType =>", 1),
		fingerprintRowTextType, "export type TextType = string;\n")),
}

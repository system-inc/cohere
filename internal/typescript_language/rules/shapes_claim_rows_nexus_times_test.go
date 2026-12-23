package rules

// nexusTimeShapesClaimRows are the rows of the nexus rules that judge what a value is by a type another file gives it:
// a time, a transport's outcome and a schema. Each edit changes that type where it is declared. The first is of the
// rule that reads the English table beside a file.
var nexusTimeShapesClaimRows = []shapesClaimRow{
	// A French value is untranslated while it is the English one, which the table beside it gives.
	{
		rule: "nexus/localization-no-untranslated-value",
		files: map[string]string{
			"tsconfig.json":             fingerprintRowConfiguration,
			"source/translations/en.ts": "// What the shop says.\n" + fingerprintRowEnglishOther,
			"source/translations/fr.ts": fingerprintRowFrench,
		},
		judged: "source/translations/fr.ts",
		edited: map[string]string{"source/translations/en.ts": fingerprintRowEnglishSame},
	},
	// A property holds a Duration by its type, which the file that names it gives.
	{
		rule: "nexus/consistency-no-duration-at-name",
		files: map[string]string{
			"tsconfig.json": fingerprintRowConfiguration,
			"libraries/nexus/source/time/Duration.ts": "export declare class Duration {\n" +
				"\tprivate readonly held: number;\n}\n",
			"source/Length.ts": "import type { Duration } from '@nexus/source/time/Duration';\n" +
				"export const shop = 'corner';\n// How long an order takes.\nexport type LengthType = Duration;\n",
			"source/orders/Orders.ts": "import type { LengthType } from '../Length';\n" +
				"export interface OrderInterface {\n\tstartedAt: LengthType;\n}\n",
		},
		judged: "source/orders/Orders.ts",
		edited: map[string]string{
			"source/Length.ts": "export const shop = 'corner';\nexport type LengthType = number;\n",
		},
	},
	// A time turned into a number and back is one only while what is turned is the time, which another file declares.
	{
		rule: "nexus/correctness-no-time-round-trip",
		files: map[string]string{
			"tsconfig.json": fingerprintRowConfiguration,
			"libraries/nexus/source/time/Instant.ts": "export declare class Instant {\n" +
				"\tprivate readonly held: number;\n\tstatic fromSecondsSinceUnixEpoch(count: number): Instant;\n" +
				"\ttoSecondsSinceUnixEpoch(): number;\n}\n",
			"source/Held.ts": "import { Instant } from '@nexus/source/time/Instant';\n" +
				"export const shop = 'corner';\n// When the shop opened.\n" +
				"export declare const held: Instant;\n",
			"source/orders/Orders.ts": "import { Instant } from '@nexus/source/time/Instant';\n" +
				"import { held } from '../Held';\n" +
				"export const same: Instant = Instant.fromSecondsSinceUnixEpoch(held.toSecondsSinceUnixEpoch());\n",
		},
		judged: "source/orders/Orders.ts",
		edited: map[string]string{
			"source/Held.ts": "export const shop = 'corner';\n" +
				"export declare const held: { toSecondsSinceUnixEpoch(): number };\n",
		},
	},
	// A value named an answer is a transport's outcome by the marker its type carries where it is declared.
	{
		rule: "nexus/consistency-no-answer-in-outcome-name",
		files: map[string]string{
			"tsconfig.json": fingerprintRowConfiguration,
			"source/Outcomes.ts": "export const shop = 'corner';\n// What a request comes back as.\n" +
				"export interface TransportOutcomeInterface {}\n" +
				"export interface ServerResponseInterface extends TransportOutcomeInterface {\n" +
				"\tstatus: number;\n}\n" +
				"export declare function serve(path: string): ServerResponseInterface;\n",
			"source/orders/Orders.ts": "import { serve } from '../Outcomes';\n" +
				"export const answer = serve('/orders');\n",
		},
		judged: "source/orders/Orders.ts",
		edited: map[string]string{
			"source/Outcomes.ts": "export const shop = 'corner';\nexport interface TransportOutcomeInterface {}\n" +
				"export interface ServerResponseInterface {\n\tstatus: number;\n}\n" +
				"export declare function serve(path: string): ServerResponseInterface;\n",
		},
	},
	// Text is made by hand from a schema's value only while what encodes it is a schema, which another file declares.
	{
		rule: "nexus/correctness-require-schema-serialization",
		files: map[string]string{
			"tsconfig.json":               fingerprintRowConfiguration,
			fingerprintRowJson:            fingerprintRowReexportsJson,
			fingerprintRowJsonObject:      fingerprintRowJsonHeld,
			fingerprintRowSchemaInterface: fingerprintRowReexportsSchema,
			fingerprintRowSchemaTypes:     fingerprintRowCrossingSchema,
			"source/orders/OrderSchema.ts": "import type { SchemaInterface } " +
				"from '@nexus/source/schema/SchemaTypes';\n" +
				"export const shop = 'corner';\n// What an order is.\n" +
				"export declare const orderSchema: SchemaInterface<string>;\n",
			"source/orders/Orders.ts": fingerprintRowImportsJson + "import { orderSchema } from './OrderSchema';\n" +
				"export const write = (value: object): string => Json.encode(orderSchema.encode(value));\n",
		},
		judged: "source/orders/Orders.ts",
		edited: map[string]string{
			"source/orders/OrderSchema.ts": "export const shop = 'corner';\n" +
				"export declare const orderSchema: { encode(value: unknown): unknown };\n",
		},
	},
}

package nexus

import (
	"crypto/sha256"
	"maps"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// Where the fixture's `paths` map nexus's modules, and the file each case judges.
const (
	schemaSerializationSubject       = "source/orders/Orders.ts"
	schemaSerializationJsonFile      = "libraries/nexus/source/serialization/Json.ts"
	schemaSerializationInterfaceFile = "libraries/nexus/source/schema/SchemaInterface.ts"
	schemaSerializationBaseFile      = "libraries/nexus/source/schema/BaseSchema.ts"
	schemaSerializationObjectFile    = "libraries/nexus/source/schema/ObjectSchema.ts"
	schemaSerializationOrderFile     = "source/orders/OrderSchema.ts"
)

// schemaSerializationJsonFixture is nexus's Json module in its own shape: encode is the platform's stringify, decode
// and decodeOrThrow are overloaded on whether they were handed a schema, and all are members of one object.
const schemaSerializationJsonFixture = `import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';

export type JsonDecodeOutcomeType<ValueType = unknown> =
    { outcome: 'Decoded'; value: ValueType } | { outcome: 'Invalid'; message: string };

function decode(text: string, context?: string): JsonDecodeOutcomeType;
function decode<ValueType>(
    text: string,
    context: string,
    expectedValueSchema: SchemaInterface<ValueType>,
): JsonDecodeOutcomeType<ValueType>;
function decode<ValueType>(
    text: string,
    context = 'JSON text',
    expectedValueSchema?: SchemaInterface<ValueType>,
): JsonDecodeOutcomeType {
    let value: unknown;
    try {
        value = JSON.parse(text);
    }
    catch {
        return { outcome: 'Invalid', message: context };
    }
    if(expectedValueSchema === undefined) {
        return { outcome: 'Decoded', value };
    }
    const expected = expectedValueSchema.decode(value);
    return expected.outcome === 'Failure'
        ? { outcome: 'Invalid', message: expected.message }
        : { outcome: 'Decoded', value: expected.value };
}

function decodeOrThrow(text: string, context?: string): unknown;
function decodeOrThrow<ValueType>(
    text: string,
    context: string,
    expectedValueSchema: SchemaInterface<ValueType>,
): ValueType;
function decodeOrThrow<ValueType>(
    text: string,
    context = 'JSON text',
    expectedValueSchema?: SchemaInterface<ValueType>,
): unknown {
    const result =
        expectedValueSchema === undefined ? decode(text, context) : decode(text, context, expectedValueSchema);
    if(result.outcome === 'Invalid') throw new Error(result.message);
    return result.value;
}

const encode = JSON.stringify;

export const Json = {
    encode,
    decode,
    decodeOrThrow,
};
`

// schemaSerializationInterfaceFixture is nexus's SchemaInterface with the members a crossing reads.
const schemaSerializationInterfaceFixture = `export interface SchemaDecodeFailureInterface {
    readonly outcome: 'Failure';
    readonly message: string;
}

export type SchemaDecodeResultType<Output> =
    { readonly outcome: 'Success'; readonly value: Output } | SchemaDecodeFailureInterface;

export interface SchemaDecodeOptionsInterface {
    readonly isLenient?: boolean;
}

export function decodeFailure(message: string): SchemaDecodeFailureInterface {
    return { outcome: 'Failure', message };
}

export interface SchemaInterface<Output> {
    readonly decode: (value: unknown, options?: SchemaDecodeOptionsInterface) => SchemaDecodeResultType<Output>;
    readonly encode: (value: unknown) => unknown;
    readonly serialize: (value: unknown) => string;
    readonly deserialize: (text: string, options?: SchemaDecodeOptionsInterface) => SchemaDecodeResultType<Output>;
}
`

// schemaSerializationBaseFixture is nexus's BaseSchema, where serialize and deserialize are written as the two steps.
const schemaSerializationBaseFixture = `import {
    decodeFailure,
    type SchemaDecodeOptionsInterface,
    type SchemaDecodeResultType,
    type SchemaInterface,
} from '@nexus/source/schema/SchemaInterface';
import { Json } from '@nexus/source/serialization/Json';

export abstract class BaseSchema<Output> implements SchemaInterface<Output> {
    protected abstract decodeType(value: unknown): SchemaDecodeResultType<Output>;

    encode(value: unknown): unknown {
        return value;
    }

    serialize(value: unknown): string {
        return Json.encode(this.encode(value));
    }

    decode(value: unknown, options?: SchemaDecodeOptionsInterface): SchemaDecodeResultType<Output> {
        return options?.isLenient === true ? decodeFailure('lenient') : this.decodeType(value);
    }

    deserialize(text: string, options?: SchemaDecodeOptionsInterface): SchemaDecodeResultType<Output> {
        const read = Json.decode(text);
        if(read.outcome === 'Invalid') {
            return decodeFailure(read.message);
        }
        return this.decode(read.value, options);
    }

    parse(value: unknown): Output {
        const decoded = this.decode(value);
        if(decoded.outcome === 'Failure') {
            throw new Error(decoded.message);
        }
        return decoded.value;
    }
}
`

// schemaSerializationObjectFixture is one of the classes extending BaseSchema, which inherits its encode and decode.
const schemaSerializationObjectFixture = `import { BaseSchema } from '@nexus/source/schema/BaseSchema';
import { decodeFailure, type SchemaDecodeResultType } from '@nexus/source/schema/SchemaInterface';

export class ObjectSchema<Output> extends BaseSchema<Output> {
    constructor(private readonly isOutput: (value: unknown) => value is Output) {
        super();
    }

    protected override decodeType(value: unknown): SchemaDecodeResultType<Output> {
        return this.isOutput(value) ? { outcome: 'Success', value } : decodeFailure('not the shape');
    }
}
`

// schemaSerializationOrderFixture is the product's own schemas: one as nexus builds it, and one of a subclass that
// overrides encode.
const schemaSerializationOrderFixture = `import { ObjectSchema } from '@nexus/source/schema/ObjectSchema';

export interface OrderInterface {
    readonly id: string;
    readonly note?: string;
}

function isOrder(value: unknown): value is OrderInterface {
    return typeof value === 'object' && value !== null && 'id' in value;
}

export const OrderSchema = new ObjectSchema<OrderInterface>(isOrder);

export class StampedSchema<Output> extends ObjectSchema<Output> {
    override encode(value: unknown): unknown {
        return { stamped: super.encode(value) };
    }
}

export const StampedOrderSchema = new StampedSchema<OrderInterface>(isOrder);
`

// schemaSerializationImports opens a judged file with nexus's Json and the product's schema.
const schemaSerializationImports = "import { Json } from '@nexus/source/serialization/Json';\n" +
	"import { OrderSchema, type OrderInterface } from './OrderSchema';\n\n"

// schemaSerializationInterfaceImport brings in the type a schema is held at.
const schemaSerializationInterfaceImport = "import type { SchemaInterface } from " +
	"'@nexus/source/schema/SchemaInterface';\n"

// schemaSerializationFiles is the fixture's program with source as the subject, and changes over it, an empty text
// leaving a file out.
func schemaSerializationFiles(source string, changes map[string]string) map[string]string {
	files := map[string]string{
		"tsconfig.json":                  rawJsonTsconfig,
		schemaSerializationJsonFile:      schemaSerializationJsonFixture,
		schemaSerializationInterfaceFile: schemaSerializationInterfaceFixture,
		schemaSerializationBaseFile:      schemaSerializationBaseFixture,
		schemaSerializationObjectFile:    schemaSerializationObjectFixture,
		schemaSerializationOrderFile:     schemaSerializationOrderFixture,
		schemaSerializationSubject:       source,
	}
	maps.Copy(files, changes)
	maps.DeleteFunc(files, func(_ string, text string) bool { return text == "" })
	return files
}

// schemaSerializationWithoutHelpers is the program of a nexus from before a schema had serialize and deserialize.
func schemaSerializationWithoutHelpers() map[string]string {
	base := schemaSerializationBaseFixture
	return map[string]string{
		schemaSerializationInterfaceFile: strings.NewReplacer(
			"    readonly serialize: (value: unknown) => string;\n", "",
			"    readonly deserialize: (text: string, options?: SchemaDecodeOptionsInterface) => "+
				"SchemaDecodeResultType<Output>;\n", "",
		).Replace(schemaSerializationInterfaceFixture),
		schemaSerializationBaseFile: "import {\n    decodeFailure,\n    type SchemaDecodeOptionsInterface,\n" +
			"    type SchemaDecodeResultType,\n    type SchemaInterface,\n" +
			"} from '@nexus/source/schema/SchemaInterface';\n\n" +
			base[strings.Index(base, "export abstract class"):strings.Index(base, "    serialize(")] +
			base[strings.Index(base, "    decode(value"):strings.Index(base, "    deserialize(")] +
			base[strings.Index(base, "    parse("):],
	}
}

// schemaSerializationRenamed is the program whose Json spells its calls serialize, deserialize and deserializeOrThrow.
func schemaSerializationRenamed() map[string]string {
	renamed := strings.NewReplacer("function decodeOrThrow", "function deserializeOrThrow",
		"function decode", "function deserialize", "? decode(", "? deserialize(", ": decode(", ": deserialize(",
		"const encode", "const serialize", "    encode,\n    decode,\n    decodeOrThrow,",
		"    serialize,\n    deserialize,\n    deserializeOrThrow,")
	return map[string]string{
		schemaSerializationJsonFile: renamed.Replace(schemaSerializationJsonFixture),
		schemaSerializationBaseFile: strings.NewReplacer("Json.encode(", "Json.serialize(", "Json.decode(",
			"Json.deserialize(").Replace(schemaSerializationBaseFixture),
	}
}

// schemaSerializationCase is one file the rule reports once: the span and id of its finding, and what it offers. A
// case with a suggestion names its id, one with neither the note that says why, and written is the source after either
// edit, which must type-check.
type schemaSerializationCase struct {
	name       string
	source     string
	changes    map[string]string
	id         string
	span       string
	suggestion string
	note       string
	written    string
}

// schemaSerializationWriteOf is a file writing one value of a type through a schema.
func schemaSerializationWriteOf(valueType string, call string) string {
	return schemaSerializationImports + "export function write(value: " + valueType + "): string {\n    return " +
		call + ";\n}\nexport type Kept = OrderInterface;\n"
}

// schemaSerializationWriteCases are the writes: each way `Json` and a schema are reached, each type of value, and each
// reason an edit is withheld.
func schemaSerializationWriteCases() []schemaSerializationCase {
	pair, helper := "Json.encode(OrderSchema.encode(value))", "OrderSchema.serialize(value)"
	fixed := func(name string, source string, span string, written string) schemaSerializationCase {
		return schemaSerializationCase{name: "write: " + name, source: source, id: "write", span: span,
			written: strings.Replace(source, span, written, 1)}
	}
	valued := func(valueType string, suggestion string) schemaSerializationCase {
		source := schemaSerializationWriteOf(valueType, pair)
		valueCase := fixed("a value of "+valueType, source, pair, helper)
		valueCase.suggestion = suggestion
		return valueCase
	}
	joined := fixed("a value of a type parameter's joined to an object",
		strings.Replace(schemaSerializationWriteOf("Value & { readonly id: string }", pair), "write(value:",
			"write<Value>(value:", 1), pair, helper)
	joined.suggestion = "missingText"
	cases := []schemaSerializationCase{
		valued("OrderInterface", ""),
		valued("string", ""),
		valued("number | boolean | null", ""),
		valued("readonly OrderInterface[]", ""),
		valued("Record<string, number>", ""),
		valued("Date", ""),
		valued("string & { readonly mark?: () => 'Id' }", ""),
		valued("string & {}", ""),
		valued("{ readonly toJSON: () => string }", ""),
		valued("unknown", "missingText"),
		valued("any", "missingText"),
		valued("object", "missingText"),
		valued("{}", "missingText"),
		valued("symbol", "missingText"),
		valued("OrderInterface | undefined", "missingText"),
		valued("{ (): string; readonly mark: string }", "missingText"),
		valued("{ new (): OrderInterface; readonly mark: string }", "missingText"),
		valued("{ readonly toJSON: () => string | undefined }", "missingText"),
		fixed("Json imported under another name",
			strings.Replace(schemaSerializationWriteOf("OrderInterface", "Text.encode(OrderSchema.encode(value))"),
				"{ Json }", "{ Json as Text }", 1),
			"Text.encode(OrderSchema.encode(value))", helper),
		fixed("Json read off a namespace import",
			strings.Replace(schemaSerializationWriteOf("OrderInterface",
				"JsonModule.Json.encode(OrderSchema.encode(value))"), "{ Json }", "* as JsonModule", 1),
			"JsonModule.Json.encode(OrderSchema.encode(value))", helper),
		fixed("through parentheses",
			schemaSerializationWriteOf("OrderInterface", "(Json).encode((OrderSchema.encode(value)))"),
			"(Json).encode((OrderSchema.encode(value)))", helper),
		fixed("over several lines with a trailing comma",
			schemaSerializationWriteOf("OrderInterface", "Json.encode(\n        OrderSchema.encode(value),\n    )"),
			"Json.encode(\n        OrderSchema.encode(value),\n    )", helper),
		fixed("a comment inside the value",
			schemaSerializationWriteOf("OrderInterface",
				"Json.encode(OrderSchema.encode({ ...value, id: 'a' /* kept */ }))"),
			"Json.encode(OrderSchema.encode({ ...value, id: 'a' /* kept */ }))",
			"OrderSchema.serialize({ ...value, id: 'a' /* kept */ })"),
		fixed("a schema held as a SchemaInterface",
			schemaSerializationInterfaceImport+strings.Replace(schemaSerializationWriteOf("OrderInterface",
				"Json.encode(schema.encode(value))"), "(value:", "(schema: SchemaInterface<OrderInterface>, value:", 1),
			"Json.encode(schema.encode(value))", "schema.serialize(value)"),
		joined,
		fixed("a schema of a type parameter's",
			schemaSerializationInterfaceImport+strings.Replace(schemaSerializationWriteOf("OrderInterface",
				"Json.encode(schema.encode(value))"), "write(value:",
				"write<Schema extends SchemaInterface<unknown>>(schema: Schema, value:", 1),
			"Json.encode(schema.encode(value))", "schema.serialize(value)"),
		fixed("a subclass that overrides encode",
			strings.Replace(schemaSerializationWriteOf("OrderInterface",
				"Json.encode(StampedOrderSchema.encode(value))"), "{ OrderSchema,", "{ StampedOrderSchema,", 1),
			"Json.encode(StampedOrderSchema.encode(value))", "StampedOrderSchema.serialize(value)"),
		fixed("a union of schemas",
			strings.Replace(strings.Replace(schemaSerializationWriteOf("OrderInterface",
				"Json.encode(schema.encode(value))"), "{ OrderSchema,", "{ OrderSchema, StampedOrderSchema,", 1),
				"(value:", "(schema: typeof OrderSchema | typeof StampedOrderSchema, value:", 1),
			"Json.encode(schema.encode(value))", "schema.serialize(value)"),
		fixed("into a member that may be left out",
			schemaSerializationImports+"export function request(value: OrderInterface): { readonly body?: string } {\n"+
				"    return { body: "+pair+" };\n}\n", pair, helper),
		fixed("a const nothing tests",
			schemaSerializationImports+"export function size(value: OrderInterface): number {\n"+
				"    const text = "+pair+";\n    return text.length;\n}\n", pair, helper),
	}
	renamed := fixed("Json spelled serialize", schemaSerializationWriteOf("OrderInterface",
		"Json.serialize(OrderSchema.encode(value))"), "Json.serialize(OrderSchema.encode(value))", helper)
	renamed.changes = schemaSerializationRenamed()
	changesType := fixed("a Json whose write may answer undefined",
		schemaSerializationImports+"export function write(value: OrderInterface): unknown {\n    return "+pair+
			";\n}\n", pair, helper)
	changesType.suggestion = "typeChange"
	changesType.changes = map[string]string{
		schemaSerializationJsonFile: strings.Replace(schemaSerializationJsonFixture, "const encode = JSON.stringify;",
			"const encode: (value: unknown) => string | undefined = JSON.stringify;", 1),
		schemaSerializationBaseFile: strings.Replace(schemaSerializationBaseFixture,
			"return Json.encode(this.encode(value));", "return Json.encode(this.encode(value)) ?? '';", 1),
	}
	commented := "Json.encode(/* the wire's */ OrderSchema.encode(value))"
	optional := "Json.encode(schema?.encode(value))"
	return append(cases, renamed, changesType,
		schemaSerializationCase{name: "write: a comment the edit would drop", id: "write", span: commented,
			source: schemaSerializationWriteOf("OrderInterface", commented),
			note:   "no fix: a comment inside the crossing"},
		schemaSerializationCase{name: "write: an optional schema", id: "write", span: optional,
			source: strings.Replace(schemaSerializationWriteOf("OrderInterface", optional), "(value:",
				"(schema: typeof OrderSchema | undefined, value:", 1),
			note: "no fix: an optional call"},
		schemaSerializationCase{name: "write: a schema with no serialize", id: "write", span: pair,
			source: schemaSerializationWriteOf("OrderInterface", pair), changes: schemaSerializationWithoutHelpers(),
			note: "no fix: the schema has no serialize"},
	)
}

// schemaSerializationReadOf is a function reading text with body.
func schemaSerializationReadOf(body string) string {
	return "import { decodeFailure } from '@nexus/source/schema/SchemaInterface';\n" + schemaSerializationImports +
		"export function read(text: string): unknown {\n" + body +
		"}\nexport type Kept = OrderInterface;\nexport const kept = [Json, OrderSchema, decodeFailure];\n" +
		"export declare function report(words: unknown): void;\n"
}

// The openings of a read a const holds, each with the test that leaves on a failure: one that answers the schema's own
// Failure, as nexus's JsonTextSchema does, and one that answers nothing, as its UrlQuery does.
const (
	schemaSerializationHeld = "    const parsed = Json.decode(text, 'an order');\n" +
		"    if(parsed.outcome === 'Invalid') {\n        return decodeFailure('not JSON');\n    }\n"
	schemaSerializationHeldForNothing = "    const parsed = Json.decode(text, 'an order');\n" +
		"    if(parsed.outcome === 'Invalid') {\n        return undefined;\n    }\n"
)

// schemaSerializationReadCases are the reads: each way what `Json` read reaches a schema's decode, and each reason an
// edit is withheld.
func schemaSerializationReadCases() []schemaSerializationCase {
	decode := "OrderSchema.decode(parsed.value)"
	suggested := func(
		name string,
		body string,
		span string,
		suggestion string,
		written string,
	) schemaSerializationCase {
		return schemaSerializationCase{name: "read: " + name, source: schemaSerializationReadOf(body), id: "read",
			span: span, suggestion: suggestion, written: schemaSerializationReadOf(written)}
	}
	unedited := func(name string, body string, note string) schemaSerializationCase {
		return schemaSerializationCase{name: "read: " + name, source: schemaSerializationReadOf(body), id: "read",
			span: decode, note: note}
	}
	apart := "no fix: the read, its test and the decode aren't three statements in a row"
	throws := "OrderSchema.decode(Json.decodeOrThrow(text, 'an order'))"
	cases := []schemaSerializationCase{
		suggested("the throwing read, handed straight on", "    return "+throws+";\n", throws, "readThrow",
			"    return OrderSchema.deserialize(text);\n"),
		suggested("the throwing read, through a const",
			"    const order = Json.decodeOrThrow(text);\n    return OrderSchema.decode(order);\n",
			"OrderSchema.decode(order)", "readThrow", "    return OrderSchema.deserialize(text);\n"),
		suggested("the throwing read, whose wrong shape throws too",
			"    const order = "+throws+";\n    if(order.outcome === 'Failure') {\n"+
				"        const words = order.message;\n        report(words);\n"+
				"        throw new Error(words);\n    }\n    return order.value;\n", throws,
			"readThrow", "    const order = OrderSchema.deserialize(text);\n    if(order.outcome === 'Failure') {\n"+
				"        const words = order.message;\n        report(words);\n"+
				"        throw new Error(words);\n    }\n    return order.value;\n"),
		suggested("the throwing read, whose wrong shape throws past the test",
			"    const order = "+throws+";\n    if(order.outcome === 'Success') return order.value;\n"+
				"    throw new Error(order.message);\n", throws, "readThrow",
			"    const order = OrderSchema.deserialize(text);\n"+
				"    if(order.outcome === 'Success') return order.value;\n    throw new Error(order.message);\n"),
		suggested("the throwing read, handed on whole", "    const order = "+throws+";\n    report(order);\n"+
			"    return order;\n", throws, "readThrow", "    const order = OrderSchema.deserialize(text);\n"+
			"    report(order);\n    return order;\n"),
		suggested("the throwing read, never tested", "    const order = "+throws+";\n    return kept;\n", throws,
			"readThrow", "    const order = OrderSchema.deserialize(text);\n    return kept;\n"),
		suggested("an outcome, its test and a return", schemaSerializationHeld+"    return "+decode+";\n", decode,
			"readOutcome", "    return OrderSchema.deserialize(text);\n"),
		suggested("a decode given options",
			schemaSerializationHeld+"    return OrderSchema.decode(parsed.value, { isLenient: true });\n",
			"OrderSchema.decode(parsed.value, { isLenient: true })", "readOutcome",
			"    return OrderSchema.deserialize(text, { isLenient: true });\n"),
		suggested("a test for anything but success",
			strings.Replace(schemaSerializationHeld, "=== 'Invalid'", "!== 'Decoded'", 1)+"    return "+decode+";\n",
			decode, "readOutcome", "    return OrderSchema.deserialize(text);\n"),
		suggested("the word written first",
			strings.Replace(schemaSerializationHeld, "parsed.outcome === 'Invalid'", "'Invalid' === parsed.outcome", 1)+
				"    return "+decode+";\n", decode, "readOutcome", "    return OrderSchema.deserialize(text);\n"),
		suggested("both failures answered alike, the second by a conditional",
			schemaSerializationHeldForNothing+"    const order = "+decode+";\n"+
				"    return order.outcome === 'Success' ? order.value : undefined;\n", decode, "readOutcome",
			"    const order = OrderSchema.deserialize(text);\n"+
				"    return order.outcome === 'Success' ? order.value : undefined;\n"),
		suggested("both failures answered alike, each with its own message",
			"    const parsed = Json.decode(text);\n"+
				"    if(parsed.outcome === 'Invalid') throw new Error(parsed.message);\n"+
				"    const order = "+decode+";\n"+
				"    if(order.outcome === 'Failure') {\n        throw new Error(order.message);\n    }\n"+
				"    return order.value;\n", decode, "readOutcome",
			"    const order = OrderSchema.deserialize(text);\n"+
				"    if(order.outcome === 'Failure') {\n        throw new Error(order.message);\n    }\n"+
				"    return order.value;\n"),
		suggested("both failures answered alike, laid out apart",
			"    const parsed = Json.decode(text);\n    if(parsed.outcome === 'Invalid') {\n"+
				"        return [ 'failed',\n            parsed.message ];\n    }\n    const order = "+decode+";\n"+
				"    return order.outcome === 'Failure' ? ['failed', order.message] : order.value;\n", decode,
			"readOutcome", "    const order = OrderSchema.deserialize(text);\n"+
				"    return order.outcome === 'Failure' ? ['failed', order.message] : order.value;\n"),
		suggested("both failures answered alike, the second by what follows",
			schemaSerializationHeldForNothing+"    const order = "+decode+";\n"+
				"    if(order.outcome === 'Success') {\n        return order.value;\n    }\n    return undefined;\n",
			decode, "readOutcome", "    const order = OrderSchema.deserialize(text);\n"+
				"    if(order.outcome === 'Success') {\n        return order.value;\n    }\n    return undefined;\n"),
		unedited("a conditional around the decode",
			"    const parsed = Json.decode(text);\n    return parsed.outcome === 'Decoded' ? "+decode+
				" : decodeFailure('not JSON');\n", apart),
		unedited("a decode inside the test's own block",
			"    const parsed = Json.decode(text);\n    if(parsed.outcome === 'Decoded') {\n        return "+decode+
				";\n    }\n    return decodeFailure('not JSON');\n", apart),
		unedited("a decode in the test's else",
			"    const parsed = Json.decode(text);\n    if(parsed.outcome === 'Invalid') {\n"+
				"        return decodeFailure('not JSON');\n    }\n"+
				"    else {\n        return "+decode+";\n    }\n", apart),
		unedited("a test whose else does something",
			strings.TrimSuffix(schemaSerializationHeld, "\n")+" else {\n        kept.reverse();\n    }\n"+
				"    return "+decode+";\n", apart),
		unedited("a test for success whose failure is its else",
			"    const parsed = Json.decode(text);\n    if(parsed.outcome === 'Decoded') {\n        kept.reverse();\n"+
				"    }\n    else {\n        return decodeFailure('not JSON');\n    }\n    return "+decode+";\n", apart),
		unedited("a statement between the test and the decode",
			schemaSerializationHeld+"    kept.reverse();\n    return "+decode+";\n", apart),
		unedited("a const declared beside another",
			strings.Replace(schemaSerializationHeld, "'an order')", "'an order'), count = kept.length", 1)+
				"    return "+decode+";\n", apart),
		unedited("a decode declared beside another const",
			schemaSerializationHeldForNothing+"    const order = "+decode+", count = kept.length;\n"+
				"    return order.outcome === 'Success' ? [order.value, count] : undefined;\n", apart),
		unedited("a comment the edit would drop",
			strings.Replace(schemaSerializationHeld, "        return", "        // Not ours.\n        return", 1)+
				"    return "+decode+";\n", "no fix: a comment inside the crossing"),
	}
	commented := "OrderSchema.decode(Json.decodeOrThrow(text /* the body */))"
	withoutHelper := unedited("a schema with no deserialize", schemaSerializationHeld+"    return "+decode+";\n",
		"no fix: the schema has no deserialize")
	withoutHelper.changes = schemaSerializationWithoutHelpers()
	renamed := suggested("Json spelled deserialize",
		strings.Replace(schemaSerializationHeld, "Json.decode(", "Json.deserialize(", 1)+"    return "+decode+";\n",
		decode, "readOutcome", "    return OrderSchema.deserialize(text);\n")
	renamed.changes = schemaSerializationRenamed()
	renamedThrows := strings.Replace(throws, "decodeOrThrow", "deserializeOrThrow", 1)
	renamedThrow := suggested("Json spelled deserializeOrThrow", "    return "+renamedThrows+";\n", renamedThrows,
		"readThrow", "    return OrderSchema.deserialize(text);\n")
	renamedThrow.changes = schemaSerializationRenamed()
	return append(cases, withoutHelper, renamed, renamedThrow,
		schemaSerializationCase{name: "read: a comment beside the text", id: "read", span: commented,
			source: schemaSerializationReadOf("    return " + commented + ";\n"),
			note:   "no fix: a comment inside the crossing"},
		schemaSerializationCase{name: "read: a schema that may not be there", id: "read",
			span: "schema?.decode(Json.decodeOrThrow(text))",
			source: strings.Replace(schemaSerializationReadOf(
				"    return schema?.decode(Json.decodeOrThrow(text));\n"), "(text: string)",
				"(text: string, schema?: typeof OrderSchema)", 1),
			note: "no fix: an optional call"})
}

// TestCorrectnessRequireSchemaSerializationReportsEachCrossing is the positive baseline: each write and read is
// reported once over its span, with the edit or the note it should have, and what an edit writes type-checks.
func TestCorrectnessRequireSchemaSerializationReportsEachCrossing(test *testing.T) {
	test.Parallel()
	for _, reportedCase := range append(schemaSerializationWriteCases(), schemaSerializationReadCases()...) {
		test.Run(reportedCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaSerializationFiles(reportedCase.source, reportedCase.changes)
			expectFixedProgramTypeChecks(test, files, schemaSerializationSubject, reportedCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireSchemaSerialization, files,
				schemaSerializationSubject)
			rule_testing.ExpectFindings(test, result, reportedCase.id)
			found := result.Diagnostics[0]
			source := result.SourceFile.Text()
			if reported := source[found.Range.Pos():found.Range.End()]; reported != reportedCase.span {
				test.Fatalf("the finding spans %q, want %q", reported, reportedCase.span)
			}
			if reportedCase.note != "" && result.Notes[reportedCase.note] != 1 {
				test.Fatalf("want the note %q, got %v", reportedCase.note, result.Notes)
			}
			expectSchemaSerializationEdit(test, files, reportedCase, found, source)
		})
	}
}

// expectSchemaSerializationEdit holds a finding to the one edit its case wants, delivered as it wants, or to none.
func expectSchemaSerializationEdit(
	test *testing.T,
	files map[string]string,
	reportedCase schemaSerializationCase,
	found rule.Diagnostic,
	source string,
) {
	test.Helper()
	if reportedCase.written == "" {
		if len(found.Fixes) != 0 || len(found.Suggestions) != 0 {
			test.Fatalf("want no edit, got %+v", found)
		}
		return
	}
	chosen := found
	if reportedCase.suggestion == "" {
		if len(found.Fixes) != 1 || len(found.Suggestions) != 0 {
			test.Fatalf("want a fix alone, got %d fixes and %+v", len(found.Fixes), found.Suggestions)
		}
	} else {
		if len(found.Fixes) != 0 || len(found.Suggestions) != 1 ||
			found.Suggestions[0].Message.Id != reportedCase.suggestion {
			test.Fatalf("want the suggestion %s alone, got %+v", reportedCase.suggestion, found)
		}
		chosen.Fixes = found.Suggestions[0].Fixes
	}
	written, plan := edit.Apply(source, edit.ProposalsFrom([]rule.Diagnostic{chosen}))
	if len(plan.Rejected) != 0 {
		test.Fatalf("the edit doesn't apply: %+v", plan.Rejected)
	}
	if want := rule_testing.FixtureText(reportedCase.written); written != want {
		test.Fatalf("the edit writes:\n%s\nwant:\n%s", written, want)
	}
	expectFixedProgramTypeChecks(test, files, schemaSerializationSubject, written)
}

// schemaSerializationSilentCase is one file the rule leaves alone, in a program with changes over the fixture's.
type schemaSerializationSilentCase struct {
	name    string
	source  string
	changes map[string]string
	// isNoted is whether the rule notes that it couldn't show the read's two failures to be answered alike.
	isNoted bool
}

// schemaSerializationSilentWrites are the writes the rule leaves alone.
func schemaSerializationSilentWrites() []schemaSerializationSilentCase {
	pair := "Json.encode(OrderSchema.encode(value))"
	write := func(name string, returned string, body string) schemaSerializationSilentCase {
		return schemaSerializationSilentCase{name: "write: " + name, source: schemaSerializationImports +
			"export function write(value: OrderInterface): " + returned + " {\n" + body + "}\n"}
	}
	handled := func(name string, expression string) schemaSerializationSilentCase {
		return write("a site that handles no text: "+name, "unknown", "    return "+expression+";\n")
	}
	tested := func(name string, expression string) schemaSerializationSilentCase {
		return write("a const that handles no text: "+name, "unknown",
			"    const text = "+pair+";\n    return "+expression+";\n")
	}
	other := "const Other = { encode: (value: unknown): string => String(value) };\n"
	return []schemaSerializationSilentCase{
		handled("??", pair+" ?? ''"),
		handled("??, through parentheses", "("+pair+") ?? ''"),
		handled("||", pair+" || ''"),
		handled("&&", pair+" && value"),
		handled("=== undefined", pair+" === undefined"),
		handled("undefined !==", "undefined !== "+pair),
		handled("== null", pair+" == null"),
		handled("!= null", pair+" != null"),
		handled("!", "!"+pair),
		handled("typeof", "typeof "+pair),
		handled("a conditional", pair+" ? 1 : 2"),
		write("a site that handles no text: an if", "number", "    if("+pair+") {\n        return 1;\n    }\n"+
			"    return 2;\n"),
		tested("??", "text ?? ''"),
		tested("=== undefined", "text === undefined ? '' : text"),
		write("a const declared to hold undefined", "unknown",
			"    const text: string | undefined = "+pair+";\n    return text;\n"),
		write("a function declared to answer undefined", "string | undefined", "    return "+pair+";\n"),
		{name: "write: a promise declared to answer undefined", source: schemaSerializationImports +
			"export async function write(value: OrderInterface): Promise<string | undefined> {\n    return " + pair +
			";\n}\n"},
		{name: "write: an arrow declared to answer undefined", source: schemaSerializationImports +
			"export const write = (value: OrderInterface): string | undefined => " + pair + ";\n"},
		write("an indent", "string", "    return Json.encode(OrderSchema.encode(value), null, 4);\n"),
		write("a replacer", "string", "    return Json.encode(OrderSchema.encode(value), ['id']);\n"),
		write("the encoded value alone", "unknown", "    return [OrderSchema.encode(value), Json];\n"),
		write("a value no schema encoded", "string", "    return Json.encode(value ?? OrderSchema);\n"),
		write("a value changed after its schema encoded it", "string",
			"    return Json.encode([OrderSchema.encode(value)]);\n"),
		write("a value one branch encodes", "string",
			"    return Json.encode(value.note === undefined ? value : OrderSchema.encode(value));\n"),
		write("the schema's own serialize", "unknown", "    return [OrderSchema.serialize(value), Json];\n"),
		{name: "write: arguments spread", source: schemaSerializationImports +
			"export function write(values: [OrderInterface]): string {\n" +
			"    return Json.encode(OrderSchema.encode(...values));\n}\n"},
		{name: "write: an encode of another class", source: schemaSerializationImports +
			"class Codec {\n    encode(value: unknown): unknown {\n        return value;\n    }\n" +
			"    serialize(value: unknown): string {\n        return String(value);\n    }\n}\n" +
			"export function write(codec: Codec, value: OrderInterface): unknown {\n" +
			"    return [Json.encode(codec.encode(value)), OrderSchema];\n}\n"},
		{name: "write: a union of a schema and another class", source: schemaSerializationImports +
			"class Codec {\n    encode(value: unknown): unknown {\n        return value;\n    }\n}\n" +
			"export function write(codec: Codec | typeof OrderSchema, value: OrderInterface): string {\n" +
			"    return Json.encode(codec.encode(value));\n}\n"},
		{name: "write: another object's encode", source: schemaSerializationImports + other +
			"export function write(value: OrderInterface): unknown {\n" +
			"    return [Other.encode(OrderSchema.encode(value)), Json];\n}\n"},
		{name: "write: a Json of the project's own", source: strings.Replace(schemaSerializationImports,
			"import { Json } from '@nexus/source/serialization/Json';\n", "", 1) +
			strings.Replace(other, "Other", "Json", 1) +
			"export function write(value: OrderInterface): string {\n    return " + pair + ";\n}\n"},
	}
}

// schemaSerializationSilentReads are the reads the rule leaves alone.
func schemaSerializationSilentReads() []schemaSerializationSilentCase {
	read := func(name string, body string) schemaSerializationSilentCase {
		return schemaSerializationSilentCase{name: name, source: schemaSerializationReadOf(body)}
	}
	noted := func(name string, body string) schemaSerializationSilentCase {
		notedCase := read("read: "+name, body)
		notedCase.isNoted = true
		return notedCase
	}
	decode := "    return OrderSchema.decode(parsed.value);\n"
	held := "    const order = OrderSchema.decode(parsed.value);\n"
	throws := "OrderSchema.decode(Json.decodeOrThrow(text, 'an order'))"
	parsed := "    const parsed = Json.decode(text);\n"
	failed := "        return decodeFailure('not JSON');\n    }\n"
	withoutOptions := read("read: options a deserialize doesn't take",
		schemaSerializationHeld+"    return OrderSchema.decode(parsed.value, { isLenient: true });\n")
	withoutOptions.changes = map[string]string{
		schemaSerializationInterfaceFile: strings.Replace(schemaSerializationInterfaceFixture,
			"(text: string, options?: SchemaDecodeOptionsInterface)", "(text: string)", 1),
		schemaSerializationBaseFile: strings.NewReplacer(
			"deserialize(text: string, options?: SchemaDecodeOptionsInterface)", "deserialize(text: string)",
			"this.decode(read.value, options)", "this.decode(read.value)").Replace(schemaSerializationBaseFixture),
	}
	return []schemaSerializationSilentCase{
		read("read: a parse of the throwing read",
			"    return OrderSchema.parse(Json.decodeOrThrow(text, 'an order'));\n"),
		read("read: a value read again", schemaSerializationHeld+"    void parsed.value;\n"+decode),
		read("read: a thrown read's const used again",
			"    const order = Json.decodeOrThrow(text);\n    void order;\n    return OrderSchema.decode(order);\n"),
		read("read: an outcome handed on whole", schemaSerializationHeld+"    void parsed;\n"+decode),
		read("read: another member of the outcome", schemaSerializationHeld+"    parsed.toString();\n"+decode),
		read("read: a value changed before the schema reads it",
			schemaSerializationHeld+"    return OrderSchema.decode([parsed.value]);\n"),
		read("read: a value Json was handed a schema for",
			"    const parsed = Json.decode(text, 'an order', OrderSchema);\n"+
				"    if(parsed.outcome === 'Invalid') {\n"+failed+decode),
		read("read: a let", strings.Replace(schemaSerializationHeld, "const parsed", "let parsed", 1)+decode),
		{name: "read: an exported const", source: schemaSerializationImports +
			"export const order = Json.decodeOrThrow('{}');\nexport const decoded = OrderSchema.decode(order);\n" +
			"export type Kept = OrderInterface;\n"},
		{name: "read: a parameter", source: strings.Replace(schemaSerializationReadOf(
			"    return OrderSchema.decode(value);\n"), "(text: string)", "(value: unknown)", 1)},
		read("read: a value no Json read", "    const parsed = { outcome: 'Decoded', value: text };\n"+decode),
		withoutOptions,
		noted("a throwing read whose wrong shape is started over from", "    const order = "+throws+";\n"+
			"    if(order.outcome === 'Failure') {\n        report('started over');\n    }\n"+
			"    return [order.outcome === 'Success' ? order.value : undefined, 'more'];\n"),
		noted("a throwing read whose wrong shape is a default", "    const order = "+throws+";\n"+
			"    return order.outcome === 'Success' ? order.value : 0;\n"),
		noted("a throwing read through a const whose wrong shape is a default",
			"    const value = Json.decodeOrThrow(text);\n    const order = OrderSchema.decode(value);\n"+
				"    return order.outcome === 'Success' ? order.value : 0;\n"),
		noted("a throwing read tested with no const", "    return ("+throws+").outcome === 'Success' ? 1 : 0;\n"),
		noted("a throwing read whose outcome is handed on",
			"    const order = "+throws+";\n    return order.outcome;\n"),
		noted("a throwing read whose wrong shape may return before it throws", "    const order = "+throws+";\n"+
			"    if(order.outcome === 'Failure') {\n"+
			"        if(text === '') {\n            return undefined;\n        }\n"+
			"        throw new Error(order.message);\n    }\n    return order.value;\n"),
		noted("a throwing read whose wrong shape does nothing", "    const order = "+throws+";\n"+
			"    kept.forEach(() => {\n        if(order.outcome === 'Success') {\n            report(order.value);\n"+
			"        }\n    });\n    return kept;\n"),
		noted("a throwing read tested twice, one of them throwing", "    const order = "+throws+";\n"+
			"    if(order.outcome === 'Failure') {\n        report('started over');\n    }\n"+
			"    if(order.outcome === 'Failure') throw new Error(order.message);\n    return order.value;\n"),
		noted("an outcome tested twice",
			parsed+"    if(parsed.outcome === 'Decoded') {\n        kept.reverse();\n    }\n"+
				"    if(parsed.outcome === 'Invalid') {\n"+failed+decode),
		noted("an outcome tested as part of a condition",
			parsed+"    if(parsed.outcome === 'Invalid' || text === '') {\n"+failed+decode),
		noted("an outcome compared with a name", parsed+"    const decoded = 'Decoded';\n"+
			"    if(parsed.outcome !== decoded) {\n"+failed+decode),
		noted("an outcome a switch tests", parsed+"    switch(parsed.outcome) {\n        case 'Decoded':\n"+
			"            return OrderSchema.decode(parsed.value);\n        default:\n"+
			"            return decodeFailure('not JSON');\n    }\n"),
		noted("a socket that tells its peer which went wrong", parsed+
			"    if(parsed.outcome === 'Invalid') {\n"+
			"        report({ errorType: 'SyntaxError', message: parsed.message });\n        return;\n    }\n"+
			held+"    if(order.outcome === 'Failure') {\n"+
			"        report({ errorType: 'InvalidMessageType', message: 'not an order' });\n"+
			"        return;\n    }\n    return order.value;\n"),
		noted("one thing said in different words", parsed+
			"    if(parsed.outcome === 'Invalid') {\n        return 'not a usable order';\n    }\n"+
			held+"    return order.outcome === 'Failure' ? 'no usable order' : order.value;\n"),
		noted("one thing said with other spacing in its words", parsed+
			"    if(parsed.outcome === 'Invalid') {\n        return 'not an order';\n    }\n"+
			held+"    return order.outcome === 'Failure' ? 'not  an order' : order.value;\n"),
		noted("one failure logged and not the other", parsed+
			"    if(parsed.outcome === 'Invalid') {\n        report('not JSON');\n        return undefined;\n    }\n"+
			held+"    return order.outcome === 'Failure' ? undefined : order.value;\n"),
		noted("the second failure held where the first returned", schemaSerializationHeldForNothing+held+
			"    const value = order.outcome === 'Success' ? order.value : undefined;\n    return [value];\n"),
		noted("the second failure answered otherwise by what follows", schemaSerializationHeldForNothing+held+
			"    if(order.outcome === 'Success') {\n        return order.value;\n    }\n    return 'not an order';\n"),
		noted("nothing returned for bad text and the schema's failure for a wrong shape",
			schemaSerializationHeldForNothing+decode),
		noted("a success returned for bad text", "    const fallback = OrderSchema.decode({ id: 'none' });\n"+
			"    if(fallback.outcome === 'Failure') {\n        return fallback;\n    }\n"+parsed+
			"    if(parsed.outcome === 'Invalid') {\n        return fallback;\n    }\n"+decode),
		noted("a conditional that answers bad text with nothing",
			parsed+"    return parsed.outcome === 'Decoded' ? OrderSchema.decode(parsed.value) : undefined;\n"),
		noted("a decode inside a larger value",
			schemaSerializationHeld+"    return [OrderSchema.decode(parsed.value)];\n"),
		noted("a decode in a function of its own",
			schemaSerializationHeld+"    return (): unknown => {\n    "+decode+"    };\n"),
		noted("a failure of another shape", parsed+"    if(parsed.outcome === 'Invalid') {\n"+
			"        return { outcome: 'Failure', reason: 'not JSON' } as const;\n    }\n"+decode),
		noted("a result nothing reads", schemaSerializationHeldForNothing+held+"    return kept;\n"),
		noted("a result nothing tests", schemaSerializationHeld+held+"    return order;\n"),
		noted("the schema's outcome handed on", schemaSerializationHeld+held+"    return order.outcome;\n"),
		noted("a result handed on beside its test", schemaSerializationHeldForNothing+held+
			"    void order;\n    return order.outcome === 'Success' ? order.value : undefined;\n"),
		noted("a result tested in a function of its own", schemaSerializationHeldForNothing+held+
			"    return (): unknown => {\n"+
			"        return order.outcome === 'Success' ? order.value : undefined;\n    };\n"),
		noted("two failures that go on past their blocks", parsed+
			"    kept.forEach(() => {\n        const each = Json.decode(text);\n"+
			"        if(each.outcome === 'Decoded') {\n            const order = OrderSchema.decode(each.value);\n"+
			"            if(order.outcome === 'Success') {\n                kept.reverse();\n            }\n"+
			"        }\n    });\n    return parsed;\n"),
	}
}

// TestCorrectnessRequireSchemaSerializationStaysSilent: none of these is a crossing a schema's own helper can stand in
// for, and each is code the compiler takes, so none is quiet for a type that didn't resolve.
func TestCorrectnessRequireSchemaSerializationStaysSilent(test *testing.T) {
	test.Parallel()
	for _, silentCase := range append(schemaSerializationSilentWrites(), schemaSerializationSilentReads()...) {
		test.Run(silentCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaSerializationFiles(silentCase.source, silentCase.changes)
			expectFixedProgramTypeChecks(test, files, schemaSerializationSubject, silentCase.source)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireSchemaSerialization, files,
				schemaSerializationSubject)
			rule_testing.ExpectClean(test, result)
			if isNoted := result.Notes[failuresNotShownAlike] == 1; isNoted != silentCase.isNoted {
				test.Fatalf("noted as failures not shown alike: %t, want %t, among %v", isNoted, silentCase.isNoted,
					result.Notes)
			}
		})
	}
}

// TestCorrectnessRequireSchemaSerializationLeavesAnUntestedOutcome: code that reads an outcome's value with no test of
// it doesn't type-check, and is linted all the same, so the rule leaves it to the compiler and doesn't stop there.
func TestCorrectnessRequireSchemaSerializationLeavesAnUntestedOutcome(test *testing.T) {
	test.Parallel()
	source := schemaSerializationReadOf(
		"    const parsed = Json.decode(text);\n    return OrderSchema.decode(parsed.value);\n")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessRequireSchemaSerialization,
		schemaSerializationFiles(source, nil), schemaSerializationSubject))
}

// schemaSerializationEveryCrossing is a file with a write and a read.
const schemaSerializationEveryCrossing = schemaSerializationImports +
	"export function write(value: OrderInterface): string {\n    return Json.encode(OrderSchema.encode(value));\n}\n" +
	"export function read(text: string): unknown {\n    return OrderSchema.decode(Json.decodeOrThrow(text));\n}\n"

// TestCorrectnessRequireSchemaSerializationReadsTheProgramsModules: a program is judged where its `paths` map nexus's
// JSON module to a file exporting `Json` and one of the schema modules to a file, whatever members either has, and the
// two modules the helpers are written in are the only files left alone.
func TestCorrectnessRequireSchemaSerializationReadsTheProgramsModules(test *testing.T) {
	test.Parallel()
	every := []string{"write", "read"}
	unmapped := strings.Replace(rawJsonTsconfig, `"@nexus/*": ["./libraries/nexus/*"]`,
		`"@library/*": ["./libraries/nexus/*"]`, 1)
	aliased := strings.NewReplacer("@nexus/", "@library/")
	unmappedFiles := map[string]string{"tsconfig.json": unmapped}
	for name, text := range schemaSerializationFiles(schemaSerializationEveryCrossing, nil) {
		if name != "tsconfig.json" {
			unmappedFiles[name] = aliased.Replace(text)
		}
	}
	jsonCrossing := "\nexport function write(schema: SchemaInterface<unknown>, value: object): string {\n" +
		"    return Json.encode(schema.encode(value));\n}\n"
	beside := "import { decodeFailure, type SchemaDecodeResultType, type SchemaInterface } from " +
		"'@nexus/source/schema/SchemaInterface';\nimport { Json } from '@nexus/source/serialization/Json';\n\n" +
		"export function decodeText<Value>(schema: SchemaInterface<Value>, text: string): " +
		"SchemaDecodeResultType<Value> {\n    const parsed = Json.decode(text, 'text holding JSON');\n" +
		"    if(parsed.outcome === 'Invalid') {\n        return decodeFailure('not JSON');\n    }\n" +
		"    return schema.decode(parsed.value);\n}\n"
	besideFile := "libraries/nexus/source/schema/JsonTextSchema.ts"
	for _, programCase := range []struct {
		name    string
		changes map[string]string
		subject string
		wantIds []string
	}{
		{"every module", nil, schemaSerializationSubject, every},
		{"a nexus the paths name otherwise", unmappedFiles, schemaSerializationSubject, nil},
		{"no Json module", map[string]string{schemaSerializationJsonFile: ""}, schemaSerializationSubject, nil},
		{"a Json that is a type alone", map[string]string{schemaSerializationJsonFile: "export type Json = " +
			"{ encode: () => string };\n"}, schemaSerializationSubject, nil},
		{"no schema module", map[string]string{schemaSerializationInterfaceFile: "", schemaSerializationBaseFile: ""},
			schemaSerializationSubject, nil},
		{"SchemaInterface with no BaseSchema module", map[string]string{schemaSerializationBaseFile: "",
			schemaSerializationOrderFile: "import type { SchemaInterface } from " +
				"'@nexus/source/schema/SchemaInterface';\nexport interface OrderInterface { readonly id: string }\n" +
				"export declare const OrderSchema: SchemaInterface<OrderInterface>;\n"},
			schemaSerializationSubject, every},
		{"BaseSchema with no SchemaInterface module", map[string]string{schemaSerializationInterfaceFile: ""},
			schemaSerializationSubject, every},
		{"a Json with none of its members", map[string]string{schemaSerializationJsonFile: "export const Json = " +
			"{ renamed: (): number => 0 };\n"}, schemaSerializationSubject, every},
		{"BaseSchema's own file", nil, schemaSerializationBaseFile, nil},
		{"Json's own file", map[string]string{schemaSerializationJsonFile: schemaSerializationJsonFixture +
			jsonCrossing}, schemaSerializationJsonFile, nil},
		{"nexus's source beside them", map[string]string{besideFile: beside}, besideFile, []string{"read"}},
		{"a test", map[string]string{"source/orders/Orders.Test.ts": schemaSerializationEveryCrossing},
			"source/orders/Orders.Test.ts", every},
	} {
		test.Run(programCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaSerializationFiles(schemaSerializationEveryCrossing, programCase.changes)
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireSchemaSerialization, files,
				programCase.subject)
			if len(programCase.wantIds) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, programCase.wantIds...)
		})
	}
}

// The rule's messages as a reader sees them, each naming the schema's member, and naming none in a program whose
// schemas have none.
var (
	schemaSerializationMessagesWithHelper = []string{
		"This writes a schema's value as JSON text in two steps, the schema's `encode` and then `Json`. Use the " +
			"schema's own `serialize`, which does both. It always answers text, and throws for a value JSON has no " +
			"text for.",
		"This reads a schema's value from JSON text in two steps, `Json` and then the schema's `decode`. Use the " +
			"schema's own `deserialize`, which does both and answers one outcome, a `Failure` where the text isn't " +
			"JSON or isn't the schema's.",
	}
	schemaSerializationMessagesWithNone = []string{
		"This writes a schema's value as JSON text in two steps, the schema's `encode` and then `Json`. Let the " +
			"schema write its own JSON text. This program's schemas have no member this rule knows for it, so there " +
			"is no fix.",
		"This reads a schema's value from JSON text in two steps, `Json` and then the schema's `decode`. Let the " +
			"schema read its own JSON text. This program's schemas have no member this rule knows for it, so there " +
			"is no fix.",
	}
)

// TestCorrectnessRequireSchemaSerializationNamesTheProgramsMembers holds each finding's words, and each suggestion's.
func TestCorrectnessRequireSchemaSerializationNamesTheProgramsMembers(test *testing.T) {
	test.Parallel()
	for _, messageCase := range []struct {
		name    string
		changes map[string]string
		want    []string
	}{
		{"a schema with the helpers", nil, schemaSerializationMessagesWithHelper},
		{"a schema without them", schemaSerializationWithoutHelpers(), schemaSerializationMessagesWithNone},
	} {
		test.Run(messageCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(test, CorrectnessRequireSchemaSerialization,
				schemaSerializationFiles(schemaSerializationEveryCrossing, messageCase.changes),
				schemaSerializationSubject)
			rule_testing.ExpectFindings(test, result, "write", "read")
			for index, found := range result.Diagnostics {
				if found.Message.Description != messageCase.want[index] {
					test.Errorf("finding %d reads:\n%s\nwant:\n%s", index, found.Message.Description,
						messageCase.want[index])
				}
			}
		})
	}
	suggested := map[string]string{
		"missingText": "Write `OrderSchema.serialize` here. It throws for a value JSON has no text for, such as " +
			"`undefined`, where the two calls answered `undefined`, so check that this value always has some.",
		"typeChange": "Write `OrderSchema.serialize` here. The value becomes `string` where it was `string | " +
			"undefined`, so what reads it must change too.",
		"readThrow": "Write `OrderSchema.deserialize` here. Text that isn't JSON is then the schema's `Failure`, " +
			"where `Json` threw an error naming the input, so check what this code does with a failure.",
		"readOutcome": "Write `OrderSchema.deserialize` here. Text that isn't JSON is then the schema's `Failure`, " +
			"where it was `Invalid` from `Json`, and its message no longer names the input, so check what this code " +
			"does with a failure.",
	}
	for _, suggestedCase := range append(schemaSerializationWriteCases(), schemaSerializationReadCases()...) {
		want, isWanted := suggested[suggestedCase.suggestion]
		if !isWanted {
			continue
		}
		delete(suggested, suggestedCase.suggestion)
		result := rule_testing.RunTypedFiles(test, CorrectnessRequireSchemaSerialization,
			schemaSerializationFiles(suggestedCase.source, suggestedCase.changes), schemaSerializationSubject)
		if said := result.Diagnostics[0].Suggestions[0].Message.Description; said != want {
			test.Errorf("the suggestion %s reads:\n%s\nwant:\n%s", suggestedCase.suggestion, said, want)
		}
	}
	if len(suggested) != 0 {
		test.Errorf("no case suggests %v", suggested)
	}
}

// TestCorrectnessRequireSchemaSerializationFingerprintsEachModule: a finding's words and its edit rest on what the
// three modules export, with the judged file's bytes unchanged, so an edit to each of them moves the program
// fingerprint, and one to a file the rule never reads holds it.
func TestCorrectnessRequireSchemaSerializationFingerprintsEachModule(test *testing.T) {
	test.Parallel()
	fingerprintOf := func(test *testing.T, changes map[string]string) [sha256.Size]byte {
		test.Helper()
		var fingerprint [sha256.Size]byte
		probe := CorrectnessRequireSchemaSerialization
		probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
			fingerprint = CorrectnessRequireSchemaSerialization.ProgramFingerprint(ruleContext.Program, options)
			return nil
		}
		rule_testing.RunTypedFiles(test, probe, schemaSerializationFiles(schemaSerializationEveryCrossing, changes),
			schemaSerializationSubject)
		if fingerprint == ([sha256.Size]byte{}) {
			test.Fatal("the probe never ran, so no fingerprint was read")
		}
		return fingerprint
	}
	base := fingerprintOf(test, nil)
	for name, text := range map[string]string{
		schemaSerializationJsonFile:      schemaSerializationJsonFixture,
		schemaSerializationInterfaceFile: schemaSerializationInterfaceFixture,
		schemaSerializationBaseFile:      schemaSerializationBaseFixture,
	} {
		if fingerprintOf(test, map[string]string{name: text + "export type Added = string;\n"}) == base {
			test.Errorf("an edit to %s holds the fingerprint", name)
		}
	}
	unread := map[string]string{schemaSerializationOrderFile: schemaSerializationOrderFixture +
		"export type Added = string;\n"}
	if fingerprintOf(test, unread) != base {
		test.Error("an edit to a file the rule never reads moves the fingerprint")
	}
}

// An answer with a name that isn't written yet isn't the answer the other failure gives, so the read is left alone.
func TestCorrectnessRequireSchemaSerializationReadsAnUnfinishedAnswer(test *testing.T) {
	test.Parallel()
	source := schemaSerializationReadOf("    const parsed = Json.decode(text);\n" +
		"    if(parsed.outcome === 'Invalid') {\n        return [ 'failed',\n            .message ];\n    }\n" +
		"    const order = OrderSchema.decode(parsed.value);\n" +
		"    return order.outcome === 'Failure' ? ['failed', order.message] : order.value;\n")
	rule_testing.ExpectClean(test, rule_testing.RunTypedFiles(test, CorrectnessRequireSchemaSerialization,
		schemaSerializationFiles(source, nil), schemaSerializationSubject))
}

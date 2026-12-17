package nexus

import (
	"crypto/sha256"
	"slices"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// schemaNameSubject is the file each case judges, a module of the product.
const schemaNameSubject = "source/accounts/Accounts.ts"

// Where the fixture's `paths` map nexus's schema modules.
const (
	schemaNameInterfaceFile = "libraries/nexus/source/schema/SchemaInterface.ts"
	schemaNameObjectFile    = "libraries/nexus/source/schema/ObjectSchema.ts"
	schemaNameEntityFile    = "libraries/nexus/source/schema/EntitySchema.ts"
	schemaNameStatusFile    = "libraries/nexus/source/schema/StatusEntitySchema.ts"
	schemaNameFactoryFile   = "libraries/nexus/source/schema/Schema.ts"
)

// schemaNameTsconfig is a project that reaches nexus by its alias, as every Structure project does.
const schemaNameTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"moduleDetection": "force",
		"types": [],
		"paths": { "@nexus/*": ["./libraries/nexus/*"] }
	},
	"include": ["**/*.ts"]
}`

// schemaNameInterface stands in for nexus's SchemaInterface module: what a holder of a schema reads of it, and the
// type a schema produces.
const schemaNameInterface = `
export interface SchemaInterface<Output> {
    readonly typeName: string;
    readonly decode: (value: unknown) => Output;
    readonly optional: () => SchemaInterface<Output | undefined>;
}
export type SchemaOutputType<Schema> = Schema extends SchemaInterface<infer Output> ? Output : never;
`

// schemaNameObject stands in for nexus's object schema, the base class a schema of its own decoding extends, and the
// builders of a string and an object.
const schemaNameObject = `
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export abstract class BaseSchema<Output> implements SchemaInterface<Output> {
    abstract readonly typeName: string;
    abstract readonly decode: (value: unknown) => Output;
    readonly optional = (): SchemaInterface<Output | undefined> => this;
}
export type ObjectShapeType = Record<string, SchemaInterface<unknown>>;
export type ObjectOutputType<Shape extends ObjectShapeType> = {
    [Key in keyof Shape]: Shape[Key] extends SchemaInterface<infer Output> ? Output : never;
};
export class StringSchema implements SchemaInterface<string> {
    readonly typeName = 'string';
    readonly decode = (value: unknown): string => String(value);
    readonly optional = (): SchemaInterface<string | undefined> => this;
}
export class ObjectSchema<Shape extends ObjectShapeType> implements SchemaInterface<ObjectOutputType<Shape>> {
    readonly typeName = 'object';
    readonly shape: Shape;
    constructor(shape: Shape) {
        this.shape = shape;
    }
    readonly decode = (value: unknown): ObjectOutputType<Shape> => value as ObjectOutputType<Shape>;
    readonly optional = (): SchemaInterface<ObjectOutputType<Shape> | undefined> => this;
}
export function stringSchema(): StringSchema {
    return new StringSchema();
}
export function objectSchema<Shape extends ObjectShapeType>(shape: Shape): ObjectSchema<Shape> {
    return new ObjectSchema(shape);
}
`

// schemaNameEntity stands in for nexus's entity schema: the interface every entity declares, the one a store keeps it
// through, which extends it, an object schema with a name and a primary key that implements that, and the builder
// Schema.entity() calls.
const schemaNameEntity = `
import { ObjectSchema, type ObjectOutputType, type ObjectShapeType } from '@nexus/source/schema/ObjectSchema';
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export interface EntitySchemaInterface {
    readonly name: string;
    readonly shape: ObjectShapeType;
    readonly primaryKey: readonly string[];
}
export interface StoredEntitySchemaInterface<Shape extends ObjectShapeType, Value>
    extends EntitySchemaInterface, SchemaInterface<Value> {
    readonly shape: Shape;
    readonly primaryKey: readonly (keyof Shape & string)[];
}
export class EntitySchema<Shape extends ObjectShapeType>
    extends ObjectSchema<Shape>
    implements StoredEntitySchemaInterface<Shape, ObjectOutputType<Shape>> {
    readonly name: string;
    readonly primaryKey: readonly (keyof Shape & string)[];
    constructor(name: string, shape: Shape, primaryKey: readonly (keyof Shape & string)[]) {
        super(shape);
        this.name = name;
        this.primaryKey = primaryKey;
    }
}
export function entitySchema<Shape extends ObjectShapeType>(
    name: string,
    shape: Shape,
    primaryKey: readonly (keyof Shape & string)[],
): EntitySchema<Shape> {
    return new EntitySchema(name, shape, primaryKey);
}
`

// schemaNameStatus stands in for nexus's status entity, an entity whose fields depend on its status: a schema of its
// own decoding that extends no entity class and implements the interface a store keeps an entity through.
const schemaNameStatus = `
import { BaseSchema, type ObjectOutputType, type ObjectShapeType } from '@nexus/source/schema/ObjectSchema';
import type { StoredEntitySchemaInterface } from '@nexus/source/schema/EntitySchema';
export type StatusShapesType = Record<string, ObjectShapeType>;
export type StatusValueType<Shared extends ObjectShapeType, ByStatus extends StatusShapesType> = {
    [Status in keyof ByStatus]: ObjectOutputType<Shared> & ObjectOutputType<ByStatus[Status]> & { status: Status };
}[keyof ByStatus];
export class StatusEntitySchema<Shared extends ObjectShapeType, ByStatus extends StatusShapesType>
    extends BaseSchema<StatusValueType<Shared, ByStatus>>
    implements StoredEntitySchemaInterface<Shared, StatusValueType<Shared, ByStatus>> {
    readonly typeName = 'object';
    readonly name: string;
    readonly shape: Shared;
    readonly primaryKey: readonly (keyof Shared & string)[];
    readonly byStatus: ByStatus;
    constructor(name: string, shape: Shared, primaryKey: readonly (keyof Shared & string)[], byStatus: ByStatus) {
        super();
        this.name = name;
        this.shape = shape;
        this.primaryKey = primaryKey;
        this.byStatus = byStatus;
    }
    readonly decode = (value: unknown): StatusValueType<Shared, ByStatus> => value as StatusValueType<Shared, ByStatus>;
}
`

// schemaNameFactory stands in for nexus's Schema module, whose builders every declaration calls through a namespace
// import: Schema.entity() makes an entity, or a status entity given the fields each status holds.
const schemaNameFactory = `
import { entitySchema } from '@nexus/source/schema/EntitySchema';
import type { ObjectShapeType } from '@nexus/source/schema/ObjectSchema';
import type { StatusEntitySchema, StatusShapesType } from '@nexus/source/schema/StatusEntitySchema';
export { objectSchema as object, stringSchema as string } from '@nexus/source/schema/ObjectSchema';
export declare function entity<Shape extends ObjectShapeType>(
    name: string,
    shape: Shape,
    primaryKey: readonly (keyof Shape & string)[],
): ReturnType<typeof entitySchema<Shape>>;
export declare function entity<Shared extends ObjectShapeType, ByStatus extends StatusShapesType>(
    name: string,
    shared: Shared,
    primaryKey: readonly (keyof Shared & string)[],
    options: { readonly byStatus: ByStatus },
): StatusEntitySchema<Shared, ByStatus>;
`

// schemaNameHelpers is a module of the product's own: helpers whose bodies alone say what they return, a schema, an
// entity schema, and a record that is no schema, so a const holding a result is judged by the result's type.
const schemaNameHelpers = `
import * as Schema from '@nexus/source/schema/Schema';
export function makeAccount() {
    return Schema.object({ email: Schema.string() });
}
export function makeAccountEntity() {
    return Schema.entity('Account', { id: Schema.string() }, ['id']);
}
export function makeRow() {
    return { id: 'string' };
}
`

// schemaNameImports brings in every name the cases use.
const schemaNameImports = "import * as Schema from '@nexus/source/schema/Schema';\n" +
	"import type { SchemaInterface, SchemaOutputType } from '@nexus/source/schema/SchemaInterface';\n" +
	"import { EntitySchema, type entitySchema } from '@nexus/source/schema/EntitySchema';\n" +
	"import type { ObjectSchema, StringSchema } from '@nexus/source/schema/ObjectSchema';\n" +
	"import { makeAccount, makeAccountEntity, makeRow } from '../helpers/Helpers';\n\n"

// schemaNameUses keeps every import used, so the fixture's program reads as a project's would.
const schemaNameUses = "\nexport type UsedType = [SchemaInterface<string>, ObjectSchema<{}>, StringSchema, " +
	"typeof entitySchema, typeof EntitySchema, typeof makeAccount, typeof makeAccountEntity, typeof makeRow, " +
	"SchemaOutputType<StringSchema>];\n" +
	"export const usedSchema = Schema.string();\n"

// schemaNameAccount declares the schema the type alias cases read the value type of.
const schemaNameAccount = "export const AccountEmailSchema = Schema.object({ email: Schema.string() });\n"

// schemaNameLookAlikeOutput is a type alias named as nexus's SchemaOutputType, declared outside nexus.
const schemaNameLookAlikeOutput = "export type SchemaOutputType<Of> = Of;\n"

// schemaNameLookAlikeEntity is an interface named as nexus's EntitySchemaInterface, declared outside nexus, and a
// schema that implements it.
const schemaNameLookAlikeEntity = `
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export interface EntitySchemaInterface {
    readonly name: string;
    readonly primaryKey: readonly string[];
}
export class LedgerRecordSchema implements EntitySchemaInterface, SchemaInterface<string> {
    readonly typeName = 'string';
    readonly name = 'Ledger';
    readonly primaryKey = ['id'];
    readonly decode = (value: unknown): string => String(value);
    readonly optional = (): SchemaInterface<string | undefined> => this;
}
`

// schemaNameProbeJob is a status entity's builder call, the fields each status holds after the shared ones.
const schemaNameProbeJob = "Schema.entity('ProbeJob', { id: Schema.string() }, ['id'], " +
	"{ byStatus: { Pending: {}, Done: { result: Schema.string() } } });\n"

// schemaNameShapedEntity is a class of the subject's own with every member nexus's EntitySchemaInterface reads and
// a schema's, which declares only SchemaInterface.
const schemaNameShapedEntity = "class KeptRecord implements SchemaInterface<string> {\n" +
	"    readonly typeName = 'string';\n    readonly name = 'Kept';\n    readonly shape = {};\n" +
	"    readonly primaryKey = ['id'];\n    readonly decode = (value: unknown): string => String(value);\n" +
	"    readonly optional = (): SchemaInterface<string | undefined> => this;\n}\n"

// schemaNameFactsEntity is a class of the subject's own that extends nexus's base schema and implements
// EntitySchemaInterface alone.
const schemaNameFactsEntity = "import { BaseSchema } from '@nexus/source/schema/ObjectSchema';\n" +
	"import type { EntitySchemaInterface } from '@nexus/source/schema/EntitySchema';\n" +
	"class ArchiveRecord extends BaseSchema<string> implements EntitySchemaInterface {\n" +
	"    readonly typeName = 'string';\n    readonly name = 'Archive';\n    readonly shape = {};\n" +
	"    readonly primaryKey = ['id'];\n    readonly decode = (value: unknown): string => String(value);\n}\n"

// schemaNameFiles is the fixture's program with source, below the imports and above the uses, as the subject.
func schemaNameFiles(source string) map[string]string {
	return map[string]string{
		"tsconfig.json":             schemaNameTsconfig,
		schemaNameInterfaceFile:     schemaNameInterface,
		schemaNameObjectFile:        schemaNameObject,
		schemaNameEntityFile:        schemaNameEntity,
		schemaNameStatusFile:        schemaNameStatus,
		schemaNameFactoryFile:       schemaNameFactory,
		"source/helpers/Helpers.ts": schemaNameHelpers,
		"source/helpers/Output.ts":  schemaNameLookAlikeOutput,
		"source/helpers/Ledger.ts":  schemaNameLookAlikeEntity,
		schemaNameSubject:           schemaNameImports + source + schemaNameUses,
	}
}

// expectSchemaNameProgramTypeChecks fails a case whose program has a type error, since a declaration the checker
// can't type reads as `any`, which the rule leaves alone, so a quiet case would pass for the wrong reason.
func expectSchemaNameProgramTypeChecks(test *testing.T, files map[string]string) {
	test.Helper()
	expectFixedProgramTypeChecks(test, files, schemaNameSubject, files[schemaNameSubject])
}

// schemaNameCase is one declaration, with the name and the message it is reported under, both empty where it is
// quiet.
type schemaNameCase struct {
	name     string
	source   string
	reported string
	id       string
}

// schemaNameFiringCases are each part of the rule, misnamed, read off a type each way it can be written.
func schemaNameFiringCases() []schemaNameCase {
	return []schemaNameCase{
		{"an exported schema named without Schema",
			"export const AccountEmail = Schema.object({ email: Schema.string() });\n",
			"AccountEmail", schemaNameSchemaId},
		{"a file's own schema named without Schema",
			"const accountEmail = Schema.string();\nexport const usedEmailSchema = accountEmail;\n",
			"accountEmail", schemaNameSchemaId},
		{"a schema a helper returns, named without Schema",
			"export const Account = makeAccount();\n", "Account", schemaNameSchemaId},
		{"a schema typed through an alias, named without Schema",
			"type AccountSchemaType = ObjectSchema<{ email: StringSchema }>;\n" +
				"export const Account: AccountSchemaType = Schema.object({ email: Schema.string() });\n",
			"Account", schemaNameSchemaId},
		{"a value typed as SchemaInterface, named without Schema",
			"export const Email: SchemaInterface<string> = Schema.string();\n", "Email", schemaNameSchemaId},
		{"a schema of the product's own shape, named without Schema",
			"export const Flag: SchemaInterface<boolean> = {\n    typeName: 'boolean',\n" +
				"    decode: (value: unknown): boolean => Boolean(value),\n" +
				"    optional: (): SchemaInterface<boolean | undefined> => Flag,\n};\n",
			"Flag", schemaNameSchemaId},
		{"an object named Schema", "export const RowSchema = { id: 'string' };\n",
			"RowSchema", schemaNameNotSchemaId},
		{"a record of schemas named Schema",
			"export const AccountSchema = { email: Schema.string() };\n", "AccountSchema", schemaNameNotSchemaId},
		{"what a helper returns that is no schema, named Schema",
			"export const RowSchema = makeRow();\n", "RowSchema", schemaNameNotSchemaId},
		{"a function that answers no schema, named Schema",
			"export const rowSchema = () => makeRow();\n", "rowSchema", schemaNameNotSchemaId},
		{"a function that answers a schema or a record, named Schema",
			"export const eitherSchema = (flag: boolean) => (flag ? makeAccount() : makeRow());\n",
			"eitherSchema", schemaNameNotSchemaId},
		{"a function whose first overload answers a schema and a later one doesn't, named Schema",
			"export declare const pickSchema: { (): StringSchema; (flag: boolean): ReturnType<typeof makeRow> };\n",
			"pickSchema", schemaNameNotSchemaId},
		{"a maybe schema named Schema",
			"export const AccountSchema: SchemaInterface<string> | undefined = undefined;\n",
			"AccountSchema", schemaNameNotSchemaId},
		{"a schema that isn't an entity, named EntitySchema",
			"export const AccountEntitySchema = makeAccount();\n", "AccountEntitySchema", schemaNameNotEntityId},
		{"an object schema named EntitySchema",
			"export const AccountEntitySchema = Schema.object({ id: Schema.string() });\n",
			"AccountEntitySchema", schemaNameNotEntityId},
		{"a schema shaped as an entity that declares none, named EntitySchema",
			schemaNameShapedEntity + "export const KeptEntitySchema = new KeptRecord();\n",
			"KeptEntitySchema", schemaNameNotEntityId},
		{"a schema implementing another module's EntitySchemaInterface, named EntitySchema",
			"import { LedgerRecordSchema } from '../helpers/Ledger';\n" +
				"export const LedgerEntitySchema = new LedgerRecordSchema();\n",
			"LedgerEntitySchema", schemaNameNotEntityId},
		{"a status entity named only Schema", "export const ProbeJobSchema = " + schemaNameProbeJob,
			"ProbeJobSchema", schemaNameEntityId},
		{"a status entity named without Schema", "export const ProbeJob = " + schemaNameProbeJob,
			"ProbeJob", schemaNameEntityId},
		{"an entity typed as EntitySchemaInterface, named without Schema",
			"import type { EntitySchemaInterface } from '@nexus/source/schema/EntitySchema';\n" +
				"export const Ledger: EntitySchemaInterface = Schema.entity('Ledger', { id: Schema.string() }, ['id']);\n",
			"Ledger", schemaNameEntityId},
		{"a schema implementing EntitySchemaInterface alone, named only Schema",
			schemaNameFactsEntity + "export const ArchiveSchema = new ArchiveRecord();\n",
			"ArchiveSchema", schemaNameEntityId},
		{"an entity named only Schema",
			"export const AccountEmailSchema = Schema.entity('AccountEmail', { id: Schema.string() }, ['id']);\n",
			"AccountEmailSchema", schemaNameEntityId},
		{"an entity named without Schema",
			"export const AccountEmail = Schema.entity('AccountEmail', { id: Schema.string() }, ['id']);\n",
			"AccountEmail", schemaNameEntityId},
		{"an entity a helper returns, named only Schema",
			"export const AccountSchema = makeAccountEntity();\n", "AccountSchema", schemaNameEntityId},
		{"an entity of a class extending EntitySchema, named only Schema",
			"class AuditedEntitySchema<Shape extends { id: StringSchema }> extends EntitySchema<Shape> {}\n" +
				"export const AuditSchema = new AuditedEntitySchema('Audit', { id: Schema.string() }, ['id']);\n",
			"AuditSchema", schemaNameEntityId},
		{"an output type named without Type",
			schemaNameAccount + "export type AccountEmail = SchemaOutputType<typeof AccountEmailSchema>;\n",
			"AccountEmail", schemaNameOutputTypeId},
		{"an output type named with another type suffix",
			schemaNameAccount + "export type AccountEmailProperties = SchemaOutputType<typeof AccountEmailSchema>;\n",
			"AccountEmailProperties", schemaNameOutputTypeId},
		{"an output type in parentheses",
			schemaNameAccount + "export type AccountEmail = (SchemaOutputType<typeof AccountEmailSchema>);\n",
			"AccountEmail", schemaNameOutputTypeId},
		{"an output type through an import alias",
			"import type { SchemaOutputType as Output } from '@nexus/source/schema/SchemaInterface';\n" +
				schemaNameAccount + "export type AccountEmail = Output<typeof AccountEmailSchema>;\n",
			"AccountEmail", schemaNameOutputTypeId},
		{"an output type through a namespace import",
			"import type * as Schemas from '@nexus/source/schema/SchemaInterface';\n" +
				schemaNameAccount + "export type AccountEmail = Schemas.SchemaOutputType<typeof AccountEmailSchema>;\n",
			"AccountEmail", schemaNameOutputTypeId},
		{"a generic output type named without Type",
			"export type OutputOf<Of> = SchemaOutputType<Of>;\n", "OutputOf", schemaNameOutputTypeId},
	}
}

// TestConsistencyRequireSchemaNameReportsAMisnamedSchema is the positive baseline: each misnamed declaration is
// reported once, on its name, under the message for what its type says it is.
func TestConsistencyRequireSchemaNameReportsAMisnamedSchema(test *testing.T) {
	test.Parallel()
	for _, firingCase := range schemaNameFiringCases() {
		test.Run(firingCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaNameFiles(firingCase.source)
			expectSchemaNameProgramTypeChecks(test, files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, files, schemaNameSubject)
			rule_testing.ExpectFindings(test, result, firingCase.id)
			diagnostic := result.Diagnostics[0]
			reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
			if strings.TrimSpace(reported) != firingCase.reported {
				test.Fatalf("the finding covers %q, want %q", reported, firingCase.reported)
			}
			if !strings.Contains(diagnostic.Message.Description, "`"+firingCase.reported+"`") {
				test.Fatalf("the message %q doesn't name %s", diagnostic.Message.Description, firingCase.reported)
			}
		})
	}
}

// schemaNameQuietCases are each part named as the rule wants, the pair of the firing cases, and each declaration the
// rule never judges, misnamed, so only its reading of what it judges keeps it quiet.
func schemaNameQuietCases() []schemaNameCase {
	return []schemaNameCase{
		{name: "an exported schema named Schema",
			source: "export const AccountEmailSchema = Schema.object({ email: Schema.string() });\n"},
		{name: "a file's own schema named Schema",
			source: "const accountEmailSchema = Schema.string();\n" +
				"export const usedEmailSchema = accountEmailSchema;\n"},
		{name: "a schema a helper returns, named Schema", source: "export const AccountSchema = makeAccount();\n"},
		{name: "a schema typed through an alias, named Schema",
			source: "type AccountSchemaType = ObjectSchema<{ email: StringSchema }>;\n" +
				"export const AccountSchema: AccountSchemaType = Schema.object({ email: Schema.string() });\n"},
		{name: "a value typed as SchemaInterface, named Schema",
			source: "export const EmailSchema: SchemaInterface<string> = Schema.string();\n"},
		{name: "a value that is no schema, named for what it is",
			source: "export const Row = makeRow();\nexport const AccountSchemas = { email: Schema.string() };\n"},
		{name: "an entity named EntitySchema",
			source: "export const AccountEmailEntitySchema = Schema.entity('AccountEmail', { id: Schema.string() }, " +
				"['id']);\n"},
		{name: "an entity a helper returns, named EntitySchema",
			source: "export const AccountEntitySchema = makeAccountEntity();\n"},
		{name: "an entity of a class extending EntitySchema, named EntitySchema",
			source: "class AuditedEntitySchema<Shape extends { id: StringSchema }> extends EntitySchema<Shape> {}\n" +
				"export const AuditEntitySchema = new AuditedEntitySchema('Audit', { id: Schema.string() }, " +
				"['id']);\n"},
		{name: "a status entity named EntitySchema",
			source: "export const ProbeJobEntitySchema = " + schemaNameProbeJob},
		{name: "a schema implementing EntitySchemaInterface alone, named EntitySchema",
			source: schemaNameFactsEntity + "export const ArchiveEntitySchema = new ArchiveRecord();\n"},
		{name: "a schema shaped as an entity that declares none, named Schema",
			source: schemaNameShapedEntity + "export const KeptSchema = new KeptRecord();\n"},
		{name: "a schema implementing another module's EntitySchemaInterface, named Schema",
			source: "import { LedgerRecordSchema } from '../helpers/Ledger';\n" +
				"export const LedgerSchema = new LedgerRecordSchema();\n"},
		{name: "an output type named Type",
			source: schemaNameAccount +
				"export type AccountEmailType = SchemaOutputType<typeof AccountEmailSchema>;\n"},
		{name: "an output type through an import alias, named Type",
			source: "import type { SchemaOutputType as Output } from '@nexus/source/schema/SchemaInterface';\n" +
				schemaNameAccount + "export type AccountEmailType = Output<typeof AccountEmailSchema>;\n"},
		{name: "a type alias wrapping an output type",
			source: schemaNameAccount +
				"export type AccountEmailReadonly = Readonly<SchemaOutputType<typeof AccountEmailSchema>>;\n"},
		{name: "a type alias of a SchemaOutputType declared outside nexus",
			source: "import type { SchemaOutputType as LocalOutput } from '../helpers/Output';\n" +
				"export type AccountEmail = LocalOutput<string>;\n"},
		{name: "a schema local to a function",
			source: "export function decodeEmail(value: unknown): string {\n" +
				"    const email = Schema.string();\n    const rowSchema = makeRow();\n" +
				"    return email.decode(value) + rowSchema.id;\n}\n"},
		{name: "a let", source: "export let accountEmail = Schema.string();\nexport let rowSchema = makeRow();\n"},
		{name: "a destructured binding",
			source: "export const { shape: accountShape } = Schema.object({ email: Schema.string() });\n" +
				"export const [firstSchema] = [makeRow()];\n"},
		{name: "a function that answers a schema, named either way",
			source: "export const accountSchema = () => makeAccount();\n" +
				"export const createAccountSchema = function() {\n    return makeAccount();\n};\n" +
				"export const account = () => makeAccount();\n"},
		{name: "a function that answers a schema or nothing, named Schema",
			source: "export const maybeSchema = (flag: boolean) => (flag ? makeAccount() : null);\n"},
		{name: "a function whose every overload answers a schema, named Schema",
			source: "export declare const pickSchema: { (): StringSchema; (flag: boolean): StringSchema };\n"},
		{name: "a function that may not be there, named Schema",
			source: "export const loadSchema: (() => StringSchema) | undefined = undefined;\n"},
		{name: "a function declaration", source: "export function accountSchema() {\n    return makeRow();\n}\n" +
			"export function account() {\n    return makeAccount();\n}\n"},
		{name: "a class property",
			source: "export class Holder {\n    readonly email = Schema.string();\n" +
				"    readonly rowSchema = makeRow();\n}\n"},
		{name: "a const the checker types as any, named either way",
			source: "declare const loose: any;\nexport const looseValue = loose;\nexport const looseSchema = loose;\n"},
		{name: "a const the checker types as unknown, named Schema",
			source: "declare const opaque: unknown;\nexport const opaqueSchema = opaque;\n"},
	}
}

// TestConsistencyRequireSchemaNameStaysQuiet: each well-named declaration passes, and each declaration the rule never
// judges is left alone.
func TestConsistencyRequireSchemaNameStaysQuiet(test *testing.T) {
	test.Parallel()
	for _, quietCase := range schemaNameQuietCases() {
		test.Run(quietCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaNameFiles(quietCase.source)
			expectSchemaNameProgramTypeChecks(test, files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, files, schemaNameSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// TestConsistencyRequireSchemaNameJudgesEachDeclarationOfAStatement: a statement declaring a well-named schema, a
// misnamed one and a misnamed entity reports the two misnamed, in order.
func TestConsistencyRequireSchemaNameJudgesEachDeclarationOfAStatement(test *testing.T) {
	test.Parallel()
	source := "export const EmailSchema = Schema.string(), Email = Schema.string(), " +
		"Account = makeAccountEntity();\n"
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, schemaNameFiles(source),
		schemaNameSubject)
	rule_testing.ExpectFindings(test, result, schemaNameSchemaId, schemaNameEntityId)
}

// TestConsistencyRequireSchemaNameReadsTheSuffixAfterAName: a name that is the suffix alone, as nexus's `Schema`
// namespace written as an object would be, ends in nothing, so it is no schema's name: a value that is no schema
// passes under it, and a schema doesn't.
func TestConsistencyRequireSchemaNameReadsTheSuffixAfterAName(test *testing.T) {
	test.Parallel()
	imports := "import { objectSchema, stringSchema } from '@nexus/source/schema/ObjectSchema';\n"
	cases := []struct {
		name   string
		source string
		want   []string
	}{
		{"a value that is no schema",
			imports + "export const Schema = { object: objectSchema, string: stringSchema };\n", nil},
		{"a schema", imports + "export const Schema = stringSchema();\n", []string{schemaNameSchemaId}},
	}
	for _, suffixCase := range cases {
		test.Run(suffixCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaNameFiles("")
			files[schemaNameSubject] = suffixCase.source
			expectSchemaNameProgramTypeChecks(test, files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, files, schemaNameSubject)
			// Asserted by hand rather than recorded, since a name that is the suffix alone is no example of the
			// rule for its documentation to show.
			if got := result.MessageIds(); !slices.Equal(got, suffixCase.want) {
				test.Fatalf("got findings %v, want %v", got, suffixCase.want)
			}
		})
	}
}

// schemaNameGateCase is a program whose nexus may lack one of the rule's types, written as edits to the fixture's
// files: each file's own replacements, keyed by its name, then every file's, keyed by "*", then moves of a file to
// another name. want is what is reported of the declarations of every part, misnamed: only the parts whose own type
// the program's nexus exports.
type schemaNameGateCase struct {
	name  string
	edits map[string][]string
	moves map[string]string
	want  []string
	// unresolved is a program whose imports of nexus resolve to nothing, so it doesn't type-check.
	unresolved bool
}

// schemaNameGateSource declares every part, misnamed: a schema, a value named Schema, an entity named only Schema,
// a well-named schema, and its value type named without Type.
const schemaNameGateSource = "export const Email = Schema.string();\nexport const RowSchema = makeRow();\n" +
	"export const AccountSchema = makeAccountEntity();\n" + schemaNameAccount +
	"export type AccountEmail = SchemaOutputType<typeof AccountEmailSchema>;\n"

// files is the gate case's program.
func (gateCase schemaNameGateCase) files() map[string]string {
	return gateCase.filesOf(schemaNameGateSource)
}

// filesOf is the gate case's program with source as the subject.
func (gateCase schemaNameGateCase) filesOf(source string) map[string]string {
	files := schemaNameFiles(source)
	for name, contents := range files {
		contents = strings.NewReplacer(gateCase.edits[name]...).Replace(contents)
		files[name] = strings.NewReplacer(gateCase.edits["*"]...).Replace(contents)
	}
	for from, to := range gateCase.moves {
		files[to] = files[from]
		delete(files, from)
	}
	return files
}

// schemaNameGateCases are each way a program's nexus can lack one of the types, and the program that has them all.
func schemaNameGateCases() []schemaNameGateCase {
	return []schemaNameGateCase{
		{name: "every type exported",
			want: []string{schemaNameSchemaId, schemaNameNotSchemaId, schemaNameEntityId, schemaNameOutputTypeId}},
		{name: "no nexus mapped", unresolved: true,
			edits: map[string][]string{"tsconfig.json": {
				",\n\t\t\"paths\": { \"@nexus/*\": [\"./libraries/nexus/*\"] }", "",
			}}},
		{name: "no SchemaInterface module",
			edits: map[string][]string{"*": {
				"@nexus/source/schema/SchemaInterface", "@nexus/source/schema/SchemaContract",
			}},
			moves: map[string]string{schemaNameInterfaceFile: "libraries/nexus/source/schema/SchemaContract.ts"},
			want:  []string{schemaNameEntityId}},
		{name: "SchemaInterface exported under another name",
			edits: map[string][]string{
				schemaNameInterfaceFile: {"SchemaInterface", "SchemaContractInterface"},
				"*": {
					"import type { SchemaInterface", "import type { SchemaContractInterface as SchemaInterface",
				},
			},
			want: []string{schemaNameEntityId, schemaNameOutputTypeId}},
		{name: "a SchemaInterface that is a type alias",
			edits: map[string][]string{schemaNameInterfaceFile: {
				"export interface SchemaInterface<Output> {",
				"export type SchemaInterface<Output> = SchemaShapeInterface<Output>;\n" +
					"interface SchemaShapeInterface<Output> {",
			}},
			want: []string{schemaNameEntityId, schemaNameOutputTypeId}},
		{name: "SchemaOutputType exported under another name",
			edits: map[string][]string{
				schemaNameInterfaceFile: {
					"export type SchemaOutputType<Schema>",
					"export type { SchemaOutputType as SchemaValueType };\ntype SchemaOutputType<Schema>",
				},
				schemaNameSubject: {
					"SchemaInterface, SchemaOutputType }", "SchemaInterface, SchemaValueType as SchemaOutputType }",
				},
			},
			want: []string{schemaNameSchemaId, schemaNameNotSchemaId, schemaNameEntityId}},
		{name: "a SchemaOutputType that is an interface",
			edits: map[string][]string{schemaNameInterfaceFile: {
				"export type SchemaOutputType<Schema> = Schema extends SchemaInterface<infer Output> ? Output : never;",
				"export interface SchemaOutputType<Schema> {\n    readonly of?: Schema;\n}",
			}},
			want: []string{schemaNameSchemaId, schemaNameNotSchemaId, schemaNameEntityId}},
		{name: "EntitySchema and EntitySchemaInterface exported under other names",
			edits: map[string][]string{
				schemaNameEntityFile: {"EntitySchema", "KeptEntity"},
				schemaNameStatusFile: {
					"{ StoredEntitySchemaInterface }", "{ StoredKeptEntityInterface as StoredEntitySchemaInterface }",
				},
				schemaNameSubject: {
					"import { EntitySchema,", "import { KeptEntity as EntitySchema,",
				},
			},
			want: []string{schemaNameSchemaId, schemaNameNotSchemaId, schemaNameOutputTypeId}},
		{name: "EntitySchema exported under another name, and EntitySchemaInterface exported",
			edits: map[string][]string{
				schemaNameEntityFile: {
					"class EntitySchema<", "class KeptEntity<",
					"): EntitySchema<Shape>", "): KeptEntity<Shape>",
					"new EntitySchema(", "new KeptEntity(",
				},
				schemaNameSubject: {
					"import { EntitySchema,", "import { KeptEntity as EntitySchema,",
				},
			},
			want: []string{schemaNameSchemaId, schemaNameNotSchemaId, schemaNameEntityId, schemaNameOutputTypeId}},
		{name: "EntitySchemaInterface exported under another name, and EntitySchema exported",
			edits: map[string][]string{schemaNameEntityFile: {
				"interface EntitySchemaInterface {", "interface EntityFactsInterface {",
				"extends EntitySchemaInterface,", "extends EntityFactsInterface,",
			}},
			want: []string{schemaNameSchemaId, schemaNameNotSchemaId, schemaNameEntityId, schemaNameOutputTypeId}},
		{name: "no EntitySchema module",
			edits: map[string][]string{"*": {
				"@nexus/source/schema/EntitySchema", "@nexus/source/schema/KeptEntity",
			}},
			moves: map[string]string{schemaNameEntityFile: "libraries/nexus/source/schema/KeptEntity.ts"},
			want:  []string{schemaNameSchemaId, schemaNameNotSchemaId, schemaNameOutputTypeId}},
	}
}

// TestConsistencyRequireSchemaNameJudgesEachPartOnlyWhereNexusExportsItsType: a part is judged only in a program
// whose nexus exports its own type, by its name and its kind, and the others go on being judged.
func TestConsistencyRequireSchemaNameJudgesEachPartOnlyWhereNexusExportsItsType(test *testing.T) {
	test.Parallel()
	for _, gateCase := range schemaNameGateCases() {
		test.Run(gateCase.name, func(test *testing.T) {
			test.Parallel()
			files := gateCase.files()
			if !gateCase.unresolved {
				expectSchemaNameProgramTypeChecks(test, files)
			}
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, files, schemaNameSubject)
			if len(gateCase.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, gateCase.want...)
		})
	}
}

// schemaNameComponentSchema is an email's properties, declared as a schema, as api's email components declare them.
const schemaNameComponentSchema = "export const AccountDeletedEmailPropertiesSchema = " +
	"Schema.object({ email: Schema.string() });\n"

// TestConsistencyRequireSchemaNameJudgesAComponentsPropertiesType: an output type ends in `Type` wherever it is, and
// a component taking it as its properties changes nothing, since the name is this rule's and
// structure/react-component-require-properties-type-suffix leaves it alone (#yqz2era). So one named `...Properties`
// is reported in a component's own file as anywhere else, and one named `...Type` passes there.
func TestConsistencyRequireSchemaNameJudgesAComponentsPropertiesType(test *testing.T) {
	test.Parallel()
	alias := "export type AccountDeletedEmailProperties = " +
		"SchemaOutputType<typeof AccountDeletedEmailPropertiesSchema>;\n"
	component := "export function AccountDeletedEmail(properties: AccountDeletedEmailProperties) {\n" +
		"    return properties.email;\n}\n"
	renamed := func(name string) *strings.Replacer {
		return strings.NewReplacer(
			"type AccountDeletedEmailProperties ", "type AccountDeletedEmail"+name+" ",
			"properties: AccountDeletedEmailProperties", "properties: AccountDeletedEmail"+name,
		)
	}
	cases := []struct {
		name    string
		subject string
		source  string
		want    []string
	}{
		{"a component's properties type named Properties", "source/emails/AccountDeletedEmail.tsx",
			schemaNameComponentSchema + alias + component, []string{schemaNameOutputTypeId}},
		{"a component's properties type declared as a const component, named Properties",
			"source/emails/AccountDeletedEmail.tsx", schemaNameComponentSchema + alias +
				"export const AccountDeletedEmail = function(properties: AccountDeletedEmailProperties) {\n" +
				"    return properties.email;\n};\n", []string{schemaNameOutputTypeId}},
		{"a component's properties type named otherwise", "source/emails/AccountDeletedEmail.tsx",
			schemaNameComponentSchema + renamed("Shape").Replace(alias+component), []string{schemaNameOutputTypeId}},
		{"a component's properties type named Type", "source/emails/AccountDeletedEmail.tsx",
			schemaNameComponentSchema + renamed("Type").Replace(alias+component), nil},
		{"the alias with no component taking it", "source/emails/AccountDeletedEmail.tsx",
			schemaNameComponentSchema + alias, []string{schemaNameOutputTypeId}},
		{"the alias and its component in a file that can't hold one", "source/emails/AccountDeletedEmail.ts",
			schemaNameComponentSchema + alias + component, []string{schemaNameOutputTypeId}},
	}
	for _, componentCase := range cases {
		test.Run(componentCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaNameFiles("")
			files["tsconfig.json"] = strings.Replace(schemaNameTsconfig, `"include": ["**/*.ts"]`,
				`"include": ["**/*.ts", "**/*.tsx"]`, 1)
			files[componentCase.subject] = schemaNameImports + componentCase.source + schemaNameUses
			expectFixedProgramTypeChecks(test, files, componentCase.subject, files[componentCase.subject])
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, files, componentCase.subject)
			if len(componentCase.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, componentCase.want...)
		})
	}
}

// TestConsistencyRequireSchemaNameTellsANonEntityOnlyWhereNexusHasEntities: a schema named `...EntitySchema` that
// is no entity is reported where the program's nexus exports EntitySchema, and passes, by its `Schema` suffix, in
// one whose nexus has no entity to tell it from.
func TestConsistencyRequireSchemaNameTellsANonEntityOnlyWhereNexusHasEntities(test *testing.T) {
	test.Parallel()
	source := "export const AccountEntitySchema = makeAccount();\n"
	withoutEntities := schemaNameGateCase{
		edits: map[string][]string{"*": {
			"@nexus/source/schema/EntitySchema", "@nexus/source/schema/KeptEntity",
		}},
		moves: map[string]string{schemaNameEntityFile: "libraries/nexus/source/schema/KeptEntity.ts"},
	}
	for name, programCase := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"nexus exports EntitySchema": {schemaNameFiles(source), []string{schemaNameNotEntityId}},
		"no EntitySchema module":     {withoutEntities.filesOf(source), nil},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectSchemaNameProgramTypeChecks(test, programCase.files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, programCase.files,
				schemaNameSubject)
			if len(programCase.want) == 0 {
				rule_testing.ExpectClean(test, result)
				return
			}
			rule_testing.ExpectFindings(test, result, programCase.want...)
		})
	}
}

// TestConsistencyRequireSchemaNameReadsAStatusEntityThroughNexusInterface: a status entity, whose class extends no
// entity class, is an entity where the program's nexus exports EntitySchemaInterface, which its class reaches through
// what it implements. Where nexus exports only the class, an entity is what extends it, so the status entity is a
// schema and no entity, and an entity of the class is still told.
func TestConsistencyRequireSchemaNameReadsAStatusEntityThroughNexusInterface(test *testing.T) {
	test.Parallel()
	source := "export const ProbeJobEntitySchema = " + schemaNameProbeJob +
		"export const AccountSchema = makeAccountEntity();\n"
	withoutInterface := schemaNameGateCase{
		edits: map[string][]string{schemaNameEntityFile: {
			"interface EntitySchemaInterface {", "interface EntityFactsInterface {",
			"extends EntitySchemaInterface,", "extends EntityFactsInterface,",
		}},
	}
	for name, programCase := range map[string]struct {
		files map[string]string
		want  []string
	}{
		"nexus exports EntitySchemaInterface": {schemaNameFiles(source), []string{schemaNameEntityId}},
		"nexus exports only EntitySchema": {withoutInterface.filesOf(source),
			[]string{schemaNameNotEntityId, schemaNameEntityId}},
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			expectSchemaNameProgramTypeChecks(test, programCase.files)
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaName, programCase.files,
				schemaNameSubject)
			rule_testing.ExpectFindings(test, result, programCase.want...)
		})
	}
}

// TestConsistencyRequireSchemaNameNeedsTheChecker: with no checker the rule registers nothing, rather than reading a
// nil one.
func TestConsistencyRequireSchemaNameNeedsTheChecker(test *testing.T) {
	test.Parallel()
	if !ConsistencyRequireSchemaName.NeedsTypeChecker {
		test.Fatal("the rule reads the checker and must declare it")
	}
	result := rule_testing.Run(test, ConsistencyRequireSchemaName, schemaNameSubject,
		"export const RowSchema = { id: 'string' };\n")
	// Asserted by hand rather than recorded, since a value the rule refuses under the checker is no clean example
	// for its documentation to show.
	if len(result.Diagnostics) != 0 {
		test.Fatalf("with no checker the rule reported %v", result.MessageIds())
	}
}

// schemaNameFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the rule's
// own ProgramFingerprint with the view the walk hands it.
func schemaNameFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ConsistencyRequireSchemaName
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ConsistencyRequireSchemaName.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, schemaNameSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// A change to what nexus's schema modules export turns a file the rule passed into one it reports, with the file's own
// bytes unchanged, so the modules' files are the cache's input: the fingerprint moves with either, and holds across
// an edit that can't change what the rule reads of the program.
func TestConsistencyRequireSchemaNameFingerprintsTheModulesItReads(test *testing.T) {
	test.Parallel()
	source := "export const Email = Schema.string();\n"
	plain := schemaNameFingerprintOf(test, schemaNameFiles(source))
	edited := func(name string, contents string) map[string]string {
		files := schemaNameFiles(source)
		files[name] = contents
		return files
	}
	for name, files := range map[string]map[string]string{
		"the SchemaInterface module": edited(schemaNameInterfaceFile, schemaNameInterface+"\nexport const kept = 1;\n"),
		"the EntitySchema module":    edited(schemaNameEntityFile, schemaNameEntity+"\nexport const kept = 1;\n"),
	} {
		if schemaNameFingerprintOf(test, files) == plain {
			test.Errorf("an edit to %s left the fingerprint unchanged, so a file's verdict would replay", name)
		}
	}
	for name, files := range map[string]map[string]string{
		"an edit to the subject":        edited(schemaNameSubject, schemaNameImports+source+"\n"),
		"a module the rule never reads": edited("source/world/World.ts", "export const world = 1;\n"),
		"nexus's object schema module":  edited(schemaNameObjectFile, schemaNameObject+"\n"),
	} {
		if schemaNameFingerprintOf(test, files) != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}

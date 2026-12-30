package nexus

import (
	"crypto/sha256"
	"strings"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// schemaFieldSubject is the file each case judges, a module of the product that writes JSX.
const schemaFieldSubject = "source/posts/PostApi.tsx"

// Where the fixture's `paths` map Nexus's schema modules and Structure's form modules.
const (
	schemaFieldInterfaceFile = "libraries/nexus/source/schema/SchemaInterface.ts"
	schemaFieldClassesFile   = "libraries/nexus/source/schema/ObjectSchema.ts"
	schemaFieldBuildersFile  = "libraries/nexus/source/schema/Schema.ts"
	schemaFieldUseFormFile   = "libraries/structure/source/components/forms/hooks/useForm.ts"
	schemaFieldProviderFile  = "libraries/structure/source/components/forms/providers/FormSchemaProvider.tsx"
	schemaFieldFormFile      = "libraries/structure/source/components/forms/Form.tsx"
	// schemaFieldMutationFormFile is where Structure declares the form it generates from a GraphQL mutation, and
	// schemaFieldFunctionFormFile the one from an API function's input.
	schemaFieldMutationFormFile = "libraries/structure/source/api/graphql/forms/GraphQlMutationForm.tsx"
	schemaFieldFunctionFormFile = "libraries/structure/source/api/functions/forms/ApiFunctionForm.tsx"
)

// schemaFieldTsconfig is a project that reaches Nexus and Structure by their aliases, as every Structure project does.
const schemaFieldTsconfig = `{
	"compilerOptions": {
		"strict": true,
		"target": "ES2022",
		"lib": ["ES2022"],
		"module": "ESNext",
		"moduleResolution": "bundler",
		"moduleDetection": "force",
		"jsx": "preserve",
		"types": [],
		"paths": {
			"@nexus/*": ["./libraries/nexus/*"],
			"@structure/*": ["./libraries/structure/*"]
		}
	},
	"include": ["**/*.ts", "**/*.tsx"]
}`

// schemaFieldJsx declares the JSX the form provider's cases write.
const schemaFieldJsx = `
declare namespace JSX {
    interface Element {
        readonly element: true;
    }
    interface IntrinsicElements {
        readonly div: { readonly title?: string };
    }
}
`

// schemaFieldInterface stands in for Nexus's SchemaInterface module: what every schema satisfies.
const schemaFieldInterface = `
export interface SchemaInterface<Output> {
    readonly typeName: string;
    decode(value: unknown): Output;
}
`

// schemaFieldClasses stands in for Nexus's schema classes: refinements that answer the schema they're called on, an
// object with its fields and a merge, an input that merges into an input, and an output that inherits the object's
// merge.
const schemaFieldClasses = `
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export abstract class BaseSchema<Output> implements SchemaInterface<Output> {
    abstract readonly typeName: string;
    decode(value: unknown): Output {
        return value as Output;
    }
    optional(): this {
        return this;
    }
    nullable(): this {
        return this;
    }
    description(text: string): this {
        return text === '' ? this : this;
    }
    lengthBetween(minimum: number, maximum: number): this {
        return minimum > maximum ? this : this;
    }
}
export class StringSchema extends BaseSchema<string> {
    readonly typeName = 'string';
}
export class NumberSchema extends BaseSchema<number> {
    readonly typeName = 'number';
}
export class LiteralSchema<Value extends string> extends BaseSchema<Value> {
    readonly typeName = 'literal';
    constructor(readonly values: readonly Value[]) {
        super();
    }
}
export class ArraySchema<Item> extends BaseSchema<Item[]> {
    readonly typeName = 'array';
    constructor(readonly item: SchemaInterface<Item>) {
        super();
    }
}
export class RecordSchema<Value> extends BaseSchema<Record<string, Value>> {
    readonly typeName = 'record';
    constructor(readonly value: SchemaInterface<Value>) {
        super();
    }
}
export class JsonTextSchema<Value> extends BaseSchema<Value> {
    readonly typeName = 'jsonText';
    constructor(readonly value: SchemaInterface<Value>) {
        super();
    }
}
export type ObjectFieldsType = Record<string, SchemaInterface<unknown>>;
export type ObjectOutputType<Fields extends ObjectFieldsType> = {
    [Key in keyof Fields]: Fields[Key] extends SchemaInterface<infer Output> ? Output : never;
};
export class ObjectSchema<Fields extends ObjectFieldsType> extends BaseSchema<ObjectOutputType<Fields>> {
    readonly typeName = 'object';
    constructor(readonly fields: Fields) {
        super();
    }
    merge<More extends ObjectFieldsType>(more: More): ObjectSchema<Fields & More> {
        return new ObjectSchema({ ...this.fields, ...more });
    }
}
export class InputSchema<Fields extends ObjectFieldsType> extends ObjectSchema<Fields> {
    override merge<More extends ObjectFieldsType>(more: More): InputSchema<Fields & More> {
        return new InputSchema({ ...this.fields, ...more });
    }
}
export class OutputSchema<Fields extends ObjectFieldsType> extends ObjectSchema<Fields> {}
`

// schemaFieldBuilders stands in for Nexus's Schema module, whose builders every schema is made with.
const schemaFieldBuilders = `
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
import {
    ArraySchema,
    InputSchema,
    JsonTextSchema,
    LiteralSchema,
    NumberSchema,
    ObjectSchema,
    OutputSchema,
    RecordSchema,
    StringSchema,
    type ObjectFieldsType,
} from '@nexus/source/schema/ObjectSchema';
export function string(): StringSchema {
    return new StringSchema();
}
export function number(): NumberSchema {
    return new NumberSchema();
}
export function literal<const Value extends string>(values: readonly Value[]): LiteralSchema<Value>;
export function literal<const Value extends string>(...values: Value[]): LiteralSchema<Value>;
export function literal(...values: readonly (string | readonly string[])[]): LiteralSchema<string> {
    return new LiteralSchema(values.flat());
}
export function oneOf<const Value extends string>(kind: Readonly<Record<string, Value>>): LiteralSchema<Value> {
    return new LiteralSchema(Object.values(kind));
}
export function array<Item>(item: SchemaInterface<Item>): ArraySchema<Item> {
    return new ArraySchema(item);
}
export function record<Value>(value: SchemaInterface<Value>): RecordSchema<Value> {
    return new RecordSchema(value);
}
export function jsonText<Value>(value: SchemaInterface<Value>): JsonTextSchema<Value> {
    return new JsonTextSchema(value);
}
export function object<Fields extends ObjectFieldsType>(fields: Fields): ObjectSchema<Fields> {
    return new ObjectSchema(fields);
}
export function input<Fields extends ObjectFieldsType>(fields: Fields): InputSchema<Fields> {
    return new InputSchema(fields);
}
export function output<Fields extends ObjectFieldsType>(fields: Fields): OutputSchema<Fields> {
    return new OutputSchema(fields);
}
`

// schemaFieldUseForm stands in for Structure's useForm, whose options take the form's schema.
const schemaFieldUseForm = `
import type { ObjectFieldsType, ObjectSchema } from '@nexus/source/schema/ObjectSchema';
export interface UseFormOptionsInterface<Fields extends ObjectFieldsType> {
    schema: ObjectSchema<Fields>;
    onSubmit?: () => void;
}
export function useForm<Fields extends ObjectFieldsType>(options: UseFormOptionsInterface<Fields>): Fields {
    return options.schema.fields;
}
`

// schemaFieldProvider stands in for Structure's FormSchemaProvider, a component that hands a form's fields on to what
// it holds, so its `schema` is only what has fields.
const schemaFieldProvider = `
import type { ObjectFieldsType } from '@nexus/source/schema/ObjectSchema';
export interface FormFieldSchemasInterface {
    readonly fields: ObjectFieldsType;
}
export function FormSchemaProvider(properties: { schema?: FormFieldSchemasInterface }): JSX.Element | null {
    return properties.schema === undefined ? null : null;
}
`

// schemaFieldForm stands in for Structure's Form, a component that takes no schema of its own.
const schemaFieldForm = `
export function Form(properties: { readonly title?: string }): JSX.Element | null {
    return properties.title === undefined ? null : null;
}
`

// schemaFieldMutationForm stands in for Structure's GraphQlMutationForm, a generic component that lays the schema it is
// handed over the form it generates from a mutation.
const schemaFieldMutationForm = `
import type { ObjectFieldsType, ObjectSchema } from '@nexus/source/schema/ObjectSchema';
export function GraphQlMutationForm<Document extends string>(properties: {
    readonly document: Document;
    readonly schema?: ObjectSchema<ObjectFieldsType>;
}): JSX.Element | null {
    return properties.document === '' ? null : null;
}
`

// schemaFieldFunctionForm stands in for Structure's ApiFunctionForm, a generic component that holds the fields of the
// schema it is handed in place of its function's input fields.
const schemaFieldFunctionForm = `
import type { ObjectFieldsType, ObjectSchema } from '@nexus/source/schema/ObjectSchema';
export function ApiFunctionForm<Declaration extends string, FormFields extends ObjectFieldsType>(properties: {
    readonly apiFunction: Declaration;
    readonly schema?: ObjectSchema<FormFields>;
}): JSX.Element | null {
    return properties.apiFunction === '' ? null : null;
}
`

// schemaFieldTakers is a module of the product whose functions each take a `schema`. The forms ask for Nexus's
// ObjectSchema: optional in options that are optional too, through a type parameter that extends it, as a const holding
// a component, and as a function that may be missing. The others take something else: any schema, any schema through a
// type parameter, and a value of any type. describePost is both, a form in one of its overloads.
const schemaFieldTakers = `
import type { ObjectFieldsType, ObjectSchema } from '@nexus/source/schema/ObjectSchema';
import type { SchemaInterface } from '@nexus/source/schema/SchemaInterface';
export function usePostDraft(options?: { schema?: ObjectSchema<ObjectFieldsType> | null }): void {
    void options;
}
export function usePostSteps<Taken extends ObjectSchema<ObjectFieldsType>>(options: { schema?: Taken }): void {
    void options;
}
export const PostPanel: (properties: { schema: ObjectSchema<ObjectFieldsType> }) => JSX.Element | null = () => null;
export const openPostForm = usePostDraft as typeof usePostDraft | undefined;
export function readPost(options: { schema: SchemaInterface<unknown> }): void {
    void options;
}
export function readPostAs<Taken extends SchemaInterface<unknown>>(options: { schema: Taken }): void {
    void options;
}
export function storePost(options: { schema: unknown }): void {
    void options;
}
export function PostReader(properties: { schema: SchemaInterface<unknown> }): JSX.Element | null {
    return properties.schema.typeName === '' ? null : null;
}
export function describePost(options: { kind: 'Any'; schema: SchemaInterface<unknown> }): void;
export function describePost(options: { kind: 'Form'; schema: ObjectSchema<ObjectFieldsType> }): void;
export function describePost(options: { kind: string; schema: SchemaInterface<unknown> }): void {
    void options;
}
`

// schemaFieldHomes is a module of the product where fields are born: a named home, an entity holding its fields, an
// output, an input, a Kind, a helper that builds a field, a helper that builds an object's fields, and a form's schema
// another file takes.
const schemaFieldHomes = `
import * as Schema from '@nexus/source/schema/Schema';
export const PostFields = {
    title: Schema.string(),
    body: Schema.string(),
    views: Schema.number(),
};
export const PostEntitySchema = Schema.object(PostFields);
export const PostOutputSchema = Schema.output({ title: PostFields.title });
export const PostInputSchema = Schema.input({ title: PostFields.title });
export const PostStatusKind = { Draft: 'Draft', Live: 'Live' } as const;
export function filledText(maximum: number) {
    return Schema.string().lengthBetween(1, maximum);
}
export function noteFields() {
    return { note: Schema.string() };
}
export const sharedFormSchema = Schema.object({ title: Schema.string() });
`

// schemaFieldLookAlikes is a module of the product declaring a function named as Nexus's input builder, which it isn't.
const schemaFieldLookAlikes = `
import type { ObjectFieldsType } from '@nexus/source/schema/ObjectSchema';
export function input<Fields extends ObjectFieldsType>(fields: Fields): Fields {
    return fields;
}
`

// schemaFieldImports brings in every name the cases use.
const schemaFieldImports = "import * as Schema from '@nexus/source/schema/Schema';\n" +
	"import { useForm } from '@structure/source/components/forms/hooks/useForm';\n" +
	"import { FormSchemaProvider } from '@structure/source/components/forms/providers/FormSchemaProvider';\n" +
	"import { Form } from '@structure/source/components/forms/Form';\n" +
	"import { ApiFunctionForm } from '@structure/source/api/functions/forms/ApiFunctionForm';\n" +
	"import { GraphQlMutationForm } from '@structure/source/api/graphql/forms/GraphQlMutationForm';\n" +
	"import { PostEntitySchema, PostFields, PostInputSchema, PostOutputSchema, PostStatusKind, filledText, " +
	"noteFields, sharedFormSchema } from './PostHomes';\n\n"

// schemaFieldFiles is the fixture's program with source, below the imports, at the subject.
func schemaFieldFiles(subject string, source string) map[string]string {
	return map[string]string{
		"tsconfig.json":                  schemaFieldTsconfig,
		"jsx.d.ts":                       schemaFieldJsx,
		schemaFieldInterfaceFile:         schemaFieldInterface,
		schemaFieldClassesFile:           schemaFieldClasses,
		schemaFieldBuildersFile:          schemaFieldBuilders,
		schemaFieldUseFormFile:           schemaFieldUseForm,
		schemaFieldProviderFile:          schemaFieldProvider,
		schemaFieldFormFile:              schemaFieldForm,
		schemaFieldMutationFormFile:      schemaFieldMutationForm,
		schemaFieldFunctionFormFile:      schemaFieldFunctionForm,
		"source/posts/PostTakers.tsx":    schemaFieldTakers,
		"source/posts/PostHomes.ts":      schemaFieldHomes,
		"source/posts/PostLookAlikes.ts": schemaFieldLookAlikes,
		subject:                          schemaFieldImports + source,
	}
}

// schemaFieldCase is one source, with the text each finding covers and its message, both empty where it is quiet.
type schemaFieldCase struct {
	name     string
	source   string
	reported []string
	ids      []string
}

// schemaFieldFiringCases are each refused shape, through an input, an output, a merge of each, and a form.
func schemaFieldFiringCases() []schemaFieldCase {
	return []schemaFieldCase{
		{name: "a field an input builds with a Schema builder",
			source:   "export const PostCreateInputSchema = Schema.input({ title: Schema.string() });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a field an output builds and refines",
			source: "export const PostSummaryOutputSchema = Schema.output({\n" +
				"    title: Schema.string().lengthBetween(3, 32).optional().description('The title'),\n});\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a field a helper builds",
			source:   "export const PostCreateInputSchema = Schema.input({ title: filledText(256) });\n",
			reported: []string{"filledText(256)"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a field a helper builds, refined",
			source:   "export const PostCreateInputSchema = Schema.input({ title: filledText(256).optional() });\n",
			reported: []string{"filledText(256)"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a list of a field built in place",
			source:   "export const PostTagsOutputSchema = Schema.output({ tags: Schema.array(Schema.string()) });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a map of a JSON text of a field built in place",
			source: "export const PostCountsOutputSchema = Schema.output({\n" +
				"    counts: Schema.record(Schema.jsonText(Schema.number())).nullable(),\n});\n",
			reported: []string{"Schema.number()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a nested object's field built in place",
			source: "export const PostPairOutputSchema = Schema.output({\n" +
				"    pair: Schema.object({ title: PostFields.title, score: Schema.number() }),\n});\n",
			reported: []string{"Schema.number()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a nested object handed fields a helper builds",
			source:   "export const PostNoteOutputSchema = Schema.output({ note: Schema.object(noteFields()) });\n",
			reported: []string{"noteFields()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a list of a nested object's field built in place",
			source: "export const PostListOutputSchema = Schema.output({\n" +
				"    items: Schema.array(Schema.object({ title: PostFields.title, rank: Schema.number() })),\n});\n",
			reported: []string{"Schema.number()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a literal of several values",
			source: "export const PostStateOutputSchema = Schema.output({ state: Schema.literal('Held', " +
				"'None') });\n",
			reported: []string{"Schema.literal('Held', 'None')"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a literal of spread values",
			source: "const states = ['Held', 'None'] as const;\n" +
				"export const PostStateOutputSchema = Schema.output({ state: Schema.literal(...states) });\n",
			reported: []string{"Schema.literal(...states)"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a literal of several values in an array",
			source: "export const PostStateOutputSchema = Schema.output({ state: Schema.literal(['Held', " +
				"'None']) });\n",
			reported: []string{"Schema.literal(['Held', 'None'])"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a literal of an array a const holds",
			source: "const states = ['Held', 'None'] as const;\n" +
				"export const PostStateOutputSchema = Schema.output({ state: Schema.literal(states) });\n",
			reported: []string{"Schema.literal(states)"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a literal of an array a call returns",
			source: "declare function statesOf(kind: object): ('Held' | 'None')[];\n" +
				"export const PostStateOutputSchema = Schema.output({\n" +
				"    state: Schema.literal(statesOf(PostStatusKind)).nullable(),\n});\n",
			reported: []string{"Schema.literal(statesOf(PostStatusKind))"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a literal of an array written as a constant",
			source: "export const PostStateOutputSchema = Schema.output({ state: Schema.literal(['Held', " +
				"'None'] as const) });\n",
			reported: []string{"Schema.literal(['Held', 'None'] as const)"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a literal of an array of spread values",
			source: "const states = ['Held', 'None'] as const;\n" +
				"export const PostStateOutputSchema = Schema.output({ state: Schema.literal([...states]) });\n",
			reported: []string{"Schema.literal([...states])"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a field built from a Kind",
			source:   "export const PostStatusOutputSchema = Schema.output({ status: Schema.oneOf(PostStatusKind) });\n",
			reported: []string{"Schema.oneOf(PostStatusKind)"}, ids: []string{schemaFieldOneOfId}},
		{name: "a field built from a Kind, refined",
			source: "export const PostStatusInputSchema = Schema.input({\n" +
				"    status: Schema.oneOf(PostStatusKind).nullable(),\n});\n",
			reported: []string{"Schema.oneOf(PostStatusKind)"}, ids: []string{schemaFieldOneOfId}},
		{name: "a field an input's merge builds",
			source:   "export const PostEditInputSchema = PostInputSchema.merge({ body: Schema.string() });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a field an output's inherited merge builds",
			source:   "export const PostFullOutputSchema = PostOutputSchema.merge({ views: Schema.number() });\n",
			reported: []string{"Schema.number()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a field an input builds, through a named import",
			source: "import { input as inputOf } from '@nexus/source/schema/Schema';\n" +
				"export const PostCreateInputSchema = inputOf({ title: Schema.string() });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a field built as a conditional",
			source: "declare const isLong: boolean;\n" +
				"export const PostCreateInputSchema = Schema.input({\n" +
				"    title: isLong ? PostFields.body : PostFields.title,\n});\n",
			reported: []string{"isLong ? PostFields.body : PostFields.title"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where useForm takes it",
			source: "export function usePostForm() {\n" +
				"    return useForm({ schema: Schema.object({ title: Schema.string() }) });\n}\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built in a const useForm takes",
			source: "const postFormSchema = Schema.object({ title: PostFields.title, note: Schema.string() });\n" +
				"export function usePostForm() {\n    return useForm({ schema: postFormSchema });\n}\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built in a const useForm takes by shorthand",
			source: "export function usePostForm() {\n" +
				"    const schema = Schema.object({ note: Schema.string() });\n" +
				"    return useForm({ schema });\n}\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built in a const two forms take, reported once",
			source: "const postFormSchema = Schema.object({ note: Schema.string() });\n" +
				"export function usePostForms() {\n" +
				"    return [useForm({ schema: postFormSchema }), useForm({ schema: postFormSchema })];\n}\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where useForm takes it, through a namespace import",
			source: "import * as Forms from '@structure/source/components/forms/hooks/useForm';\n" +
				"export function usePostForm() {\n" +
				"    return Forms.useForm({ schema: Schema.object({ title: Schema.string() }) });\n}\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where ApiFunctionForm takes it",
			source: "export const edit = <ApiFunctionForm apiFunction=\"PostEdit\"\n" +
				"    schema={Schema.object({ title: PostFields.title, slug: Schema.string() })} />;\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where the project's own function takes it, each part of it optional",
			source: "import { usePostDraft } from './PostTakers';\n" +
				"export function useDraft() {\n" +
				"    usePostDraft({ schema: Schema.object({ note: Schema.string() }) });\n}\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where a type parameter that extends ObjectSchema takes it",
			source: "import { usePostSteps } from './PostTakers';\n" +
				"export function useSteps() {\n" +
				"    usePostSteps({ schema: Schema.object({ note: Schema.string() }) });\n}\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where a component a const holds takes it",
			source: "import { PostPanel } from './PostTakers';\n" +
				"export const panel = <PostPanel schema={Schema.object({ note: Schema.number() })} />;\n",
			reported: []string{"Schema.number()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where a function that may be missing takes it",
			source: "import { openPostForm } from './PostTakers';\n" +
				"openPostForm?.({ schema: Schema.object({ note: Schema.string() }) });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where the overload that asks for ObjectSchema takes it",
			source: "import { describePost } from './PostTakers';\n" +
				"describePost({ kind: 'Form', schema: Schema.object({ note: Schema.string() }) });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a form's field built where GraphQlMutationForm takes it, under a quoted key",
			source: "export const mutation = <GraphQlMutationForm document=\"PostCreate\"\n" +
				"    schema={Schema.object({ 'input.title': PostFields.title, 'input.slug': Schema.string() })} />;\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "the External input's field, in our own input",
			source:   "export const ShopifyOrderInputSchema = Schema.input({ order_id: Schema.string() });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a name holding ExternalSchema in its middle, which the External helper refuses",
			source: "export const ShopifyExternalSchemaOrderInputSchema = Schema.input({\n" +
				"    order: Schema.object({ order_id: Schema.string() }),\n});\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "a let named as an External schema, which the External helper refuses",
			source:   "export let ShopifyOrderInputExternalSchema = Schema.input({ order_id: Schema.string() });\n",
			reported: []string{"Schema.string()"}, ids: []string{schemaFieldInPlaceId}},
		{name: "each field built in place, in order",
			source: "export const PostCreateInputSchema = Schema.input({\n" +
				"    title: PostFields.title,\n    body: Schema.string(),\n" +
				"    status: Schema.oneOf(PostStatusKind),\n});\n",
			reported: []string{"Schema.string()", "Schema.oneOf(PostStatusKind)"},
			ids:      []string{schemaFieldInPlaceId, schemaFieldOneOfId}},
	}
}

// TestConsistencyRequireSchemaFieldByReferenceReportsAFieldBuiltInPlace is the positive baseline: each field built in
// place is reported at its root, under its message, naming the field.
func TestConsistencyRequireSchemaFieldByReferenceReportsAFieldBuiltInPlace(test *testing.T) {
	test.Parallel()
	for _, firingCase := range schemaFieldFiringCases() {
		test.Run(firingCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaFieldFiles(schemaFieldSubject, firingCase.source)
			expectFixedProgramTypeChecks(test, files, schemaFieldSubject, files[schemaFieldSubject])
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaFieldByReference, files,
				schemaFieldSubject)
			rule_testing.ExpectFindings(test, result, firingCase.ids...)
			for index, diagnostic := range result.Diagnostics {
				reported := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				if strings.TrimSpace(reported) != firingCase.reported[index] {
					test.Fatalf("finding %d covers %q, want %q", index, reported, firingCase.reported[index])
				}
				if !strings.Contains(diagnostic.Message.Description, "Field `") {
					test.Fatalf("the message %q doesn't name the field", diagnostic.Message.Description)
				}
			}
		})
	}
}

// schemaFieldQuietCases are each passing shape, the pair of the firing cases, and each place the rule never looks.
func schemaFieldQuietCases() []schemaFieldCase {
	return []schemaFieldCase{
		{name: "fields taken from a home, an entity and a named schema",
			source: "export const PostCreateInputSchema = Schema.input({\n" +
				"    title: PostFields.title,\n    body: PostEntitySchema.fields.body,\n" +
				"    post: PostOutputSchema,\n    views: PostFields['views'],\n});\n"},
		{name: "a field taken by reference and refined",
			source: "export const PostSummaryOutputSchema = Schema.output({\n" +
				"    title: PostFields.title.lengthBetween(3, 32).optional().description('The title'),\n" +
				"    body: (PostFields.body as typeof PostFields.body).nullable(),\n});\n"},
		{name: "lists and maps of a reference",
			source: "export const PostListOutputSchema = Schema.output({\n" +
				"    items: Schema.array(PostOutputSchema).optional(),\n" +
				"    byIdentifier: Schema.record(PostFields.title),\n" +
				"    snapshot: Schema.jsonText(Schema.array(PostOutputSchema)),\n});\n"},
		{name: "a union's tag of one value",
			source: "export const PostTaggedOutputSchema = Schema.output({\n" +
				"    kind: Schema.literal('Post'),\n    status: Schema.literal(PostStatusKind.Draft),\n" +
				"    title: PostFields.title,\n});\n"},
		{name: "a union's tag of one value in an array",
			source: "export const PostTaggedOutputSchema = Schema.output({\n" +
				"    kind: Schema.literal(['Post']),\n    form: Schema.literal(['Long'] as const),\n});\n"},
		{name: "a union's tag of a value nothing says is several",
			source: "declare const tag: any;\n" +
				"export const PostTaggedOutputSchema = Schema.output({ kind: Schema.literal(tag) });\n"},
		{name: "a nested object of references",
			source: "export const PostPairOutputSchema = Schema.output({\n" +
				"    pair: Schema.object({ title: PostFields.title, views: PostFields.views }).nullable(),\n" +
				"    fields: Schema.object(PostFields),\n});\n"},
		{name: "spread and shorthand fields",
			source: "const title = PostFields.title;\n" +
				"export const PostCreateInputSchema = Schema.input({ ...PostFields, title });\n"},
		{name: "an input handed its fields by reference",
			source: "export const PostCreateInputSchema = Schema.input(PostFields);\n"},
		{name: "an entity's and a home's fields built where they're born",
			source: "export const CommentFields = { body: Schema.string() };\n" +
				"export const CommentEntitySchema = Schema.object({ body: Schema.string(), views: Schema.number() });\n"},
		{name: "a plain object's merge",
			source: "export const PostWithNoteSchema = PostEntitySchema.merge({ note: Schema.string() });\n"},
		{name: "a function named as Nexus's input, declared elsewhere",
			source: "import { input as lookAlikeInput } from './PostLookAlikes';\n" +
				"export const fields = lookAlikeInput({ title: Schema.string() });\n"},
		{name: "a schema handed to a function that takes any schema",
			source: "import { readPost } from './PostTakers';\n" +
				"readPost({ schema: Schema.object({ note: Schema.string() }) });\n"},
		{name: "a schema handed to a function that takes any schema through a type parameter",
			source: "import { readPostAs } from './PostTakers';\n" +
				"readPostAs({ schema: Schema.object({ note: Schema.string() }) });\n"},
		{name: "a schema handed to a component that takes any schema",
			source: "import { PostReader } from './PostTakers';\n" +
				"export const reader = <PostReader schema={Schema.object({ note: Schema.string() })} />;\n"},
		{name: "a schema handed to a component that hands a form's fields on",
			source: "export const provider = <FormSchemaProvider schema={Schema.object({ note: Schema.number() })} " +
				"/>;\n"},
		{name: "a schema handed to a function whose schema is something other than a schema",
			source: "import { storePost } from './PostTakers';\n" +
				"storePost({ schema: 'public' });\n" +
				"storePost({ schema: Schema.object({ note: Schema.string() }) });\n"},
		{name: "a schema handed to the overload that takes any schema",
			source: "import { describePost } from './PostTakers';\n" +
				"describePost({ kind: 'Any', schema: Schema.object({ note: Schema.string() }) });\n"},
		{name: "a component that passes the schema it was handed to a form",
			source: "import type { ObjectFieldsType, ObjectSchema } from '@nexus/source/schema/ObjectSchema';\n" +
				"export function PostPanel(properties: { schema: ObjectSchema<ObjectFieldsType> }) {\n" +
				"    return <ApiFunctionForm apiFunction=\"PostEdit\" schema={properties.schema} />;\n}\n"},
		{name: "a form whose schema is an input, taken by reference",
			source: "export function usePostForm() {\n    return useForm({ schema: PostInputSchema });\n}\n"},
		{name: "a form whose schema another file builds",
			source: "export function usePostForm() {\n    return useForm({ schema: sharedFormSchema });\n}\n"},
		{name: "a form's fields taken by reference",
			source: "export function usePostForm() {\n" +
				"    return useForm({ schema: Schema.object({ title: PostFields.title.optional() }) });\n}\n" +
				"export const edit = <ApiFunctionForm apiFunction=\"PostEdit\"\n" +
				"    schema={Schema.object(PostFields)} />;\n" +
				"export const mutation = <GraphQlMutationForm document=\"PostCreate\"\n" +
				"    schema={Schema.object({ 'input.title': PostFields.title })} />;\n"},
		{name: "an object handed to Structure's Form, which takes no schema",
			source: "export const form = <Form title=\"Post\" />;\n" +
				"export const options = { schema: Schema.object({ note: Schema.string() }) };\n"},
		{name: "fields an External input builds, at its top level",
			source: "export const ShopifyOrderInputExternalSchema = Schema.input({\n" +
				"    order_id: Schema.string(),\n    status: Schema.oneOf(PostStatusKind),\n" +
				"    tags: Schema.array(Schema.string()).optional(),\n});\n"},
		{name: "fields an External output builds, nested",
			source: "const deploymentRecordExternalSchema = Schema.output({\n" +
				"    versions: Schema.array(Schema.object({ version_id: Schema.string() })).optional(),\n" +
				"    origin: Schema.object({ city: Schema.string() }).nullable(),\n});\n" +
				"export const deployments = [deploymentRecordExternalSchema];\n"},
	}
}

// TestConsistencyRequireSchemaFieldByReferenceStaysQuiet: a field taken by reference, each passing shape, and every
// schema the rule never reads.
func TestConsistencyRequireSchemaFieldByReferenceStaysQuiet(test *testing.T) {
	test.Parallel()
	for _, quietCase := range schemaFieldQuietCases() {
		test.Run(quietCase.name, func(test *testing.T) {
			test.Parallel()
			files := schemaFieldFiles(schemaFieldSubject, quietCase.source)
			expectFixedProgramTypeChecks(test, files, schemaFieldSubject, files[schemaFieldSubject])
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaFieldByReference, files,
				schemaFieldSubject)
			rule_testing.ExpectClean(test, result)
		})
	}
}

// schemaFieldInPlaceSource builds a field in place in an input and a form, which every test-material file is quiet on.
const schemaFieldInPlaceSource = "export const PostCreateInputSchema = Schema.input({ title: Schema.string() });\n" +
	"export function usePostForm() {\n" +
	"    return useForm({ schema: Schema.object({ title: Schema.string() }) });\n}\n"

// TestConsistencyRequireSchemaFieldByReferenceLeavesTestMaterial: a test, a scenes file and a file in a `tests` folder
// build schemas on purpose, and the same source in a module of the product is reported, so only the file's place
// keeps each quiet.
func TestConsistencyRequireSchemaFieldByReferenceLeavesTestMaterial(test *testing.T) {
	test.Parallel()
	for name, subject := range map[string]string{
		"a test":                   "source/posts/PostApi.Test.tsx",
		"a scenes file":            "source/posts/PostApi.WebBrowser.Scenes.tsx",
		"a file in a tests folder": "source/posts/tests/PostApiFixtures.tsx",
	} {
		test.Run(name, func(test *testing.T) {
			test.Parallel()
			files := schemaFieldFiles(subject, schemaFieldInPlaceSource)
			files[subject] = strings.ReplaceAll(files[subject], "from './PostHomes'", "from '"+
				schemaFieldHomesSpecifier(subject)+"'")
			expectFixedProgramTypeChecks(test, files, subject, files[subject])
			result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaFieldByReference, files, subject)
			rule_testing.ExpectClean(test, result)
		})
	}
	files := schemaFieldFiles(schemaFieldSubject, schemaFieldInPlaceSource)
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaFieldByReference, files, schemaFieldSubject)
	rule_testing.ExpectFindings(test, result, schemaFieldInPlaceId, schemaFieldInPlaceId)
}

// schemaFieldHomesSpecifier is how a subject imports the homes module, from its own folder.
func schemaFieldHomesSpecifier(subject string) string {
	if strings.Contains(subject, "/tests/") {
		return "../PostHomes"
	}
	return "./PostHomes"
}

// TestConsistencyRequireSchemaFieldByReferenceJudgesOnlyWhereNexusIsMapped: a program whose `paths` map no Nexus has
// no builder to tell, so the same source is quiet there.
func TestConsistencyRequireSchemaFieldByReferenceJudgesOnlyWhereNexusIsMapped(test *testing.T) {
	test.Parallel()
	files := schemaFieldFiles(schemaFieldSubject, schemaFieldInPlaceSource)
	files["tsconfig.json"] = strings.Replace(schemaFieldTsconfig, `"@nexus/*": ["./libraries/nexus/*"],`,
		`"@nexus/*": ["./libraries/elsewhere/*"], "@nexus-copy/*": ["./libraries/nexus/*"],`, 1)
	for name, contents := range files {
		files[name] = strings.ReplaceAll(contents, "'@nexus/source/", "'@nexus-copy/source/")
	}
	result := rule_testing.RunTypedFiles(test, ConsistencyRequireSchemaFieldByReference, files, schemaFieldSubject)
	if len(result.Diagnostics) != 0 {
		test.Fatalf("with no Nexus mapped at its alias the rule reported %v", result.MessageIds())
	}
}

// TestConsistencyRequireSchemaFieldByReferenceNeedsTheChecker: with no checker the rule registers nothing, rather
// than reading a nil one.
func TestConsistencyRequireSchemaFieldByReferenceNeedsTheChecker(test *testing.T) {
	test.Parallel()
	if !ConsistencyRequireSchemaFieldByReference.NeedsTypeChecker {
		test.Fatal("the rule reads the checker and must declare it")
	}
	result := rule_testing.Run(test, ConsistencyRequireSchemaFieldByReference, schemaFieldSubject,
		schemaFieldImports+schemaFieldInPlaceSource)
	// Asserted by hand rather than recorded, since a source the rule refuses under the checker is no clean example
	// for its documentation to show.
	if len(result.Diagnostics) != 0 {
		test.Fatalf("with no checker the rule reported %v", result.MessageIds())
	}
}

// schemaFieldFingerprintOf is the rule's program fingerprint over a fixture, read through a probe that runs the
// rule's own ProgramFingerprint with the view the walk hands it.
func schemaFieldFingerprintOf(test *testing.T, files map[string]string) [sha256.Size]byte {
	test.Helper()
	var fingerprint [sha256.Size]byte
	probe := ConsistencyRequireSchemaFieldByReference
	probe.Run = func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		fingerprint = ConsistencyRequireSchemaFieldByReference.ProgramFingerprint(ruleContext.Program, options)
		return nil
	}
	rule_testing.RunTypedFiles(test, probe, files, schemaFieldSubject)
	if fingerprint == ([sha256.Size]byte{}) {
		test.Fatal("the probe never ran, so no fingerprint was read")
	}
	return fingerprint
}

// A change to what Nexus's Schema or SchemaInterface module exports turns a file the rule passed into one it reports,
// with the file's own bytes unchanged, so the modules' files are the cache's input. A form's module is no part of it:
// the judged file imports the form, so its own type fingerprint holds what the form takes.
func TestConsistencyRequireSchemaFieldByReferenceFingerprintsTheModulesItReads(test *testing.T) {
	test.Parallel()
	plain := schemaFieldFingerprintOf(test, schemaFieldFiles(schemaFieldSubject, schemaFieldInPlaceSource))
	edited := func(name string, contents string) map[string]string {
		files := schemaFieldFiles(schemaFieldSubject, schemaFieldInPlaceSource)
		files[name] = contents
		return files
	}
	kept := "\nexport const kept = 1;\n"
	for name, files := range map[string]map[string]string{
		"the Schema module":          edited(schemaFieldBuildersFile, schemaFieldBuilders+kept),
		"the SchemaInterface module": edited(schemaFieldInterfaceFile, schemaFieldInterface+kept),
	} {
		if schemaFieldFingerprintOf(test, files) == plain {
			test.Errorf("an edit to %s left the fingerprint unchanged, so a file's verdict would replay", name)
		}
	}
	for name, files := range map[string]map[string]string{
		"a module the rule never reads": edited("source/world/World.ts", "export const world = 1;\n"),
		"a form's module":               edited(schemaFieldUseFormFile, schemaFieldUseForm+kept),
	} {
		if schemaFieldFingerprintOf(test, files) != plain {
			test.Errorf("%s moved the fingerprint, so the findings cache walks files whose verdict can't change", name)
		}
	}
}

package nexus

import (
	"fmt"
	"strings"
	"testing"

	"github.com/microsoft/TypeScript/tsc/shim/scanner"
	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// abbreviatedGuardValidation stands in for nexus's Schema and Guard, with ObjectSchemaOutputType's own shape: a key
// whose schema admits undefined is optional, each half a mapped type filtered by `as`, and the two flattened into one.
const abbreviatedGuardValidation = `export type GuardType<ValueType> = (value: unknown) => value is ValueType;
export interface SchemaInterface<Output> {
    readonly check: GuardType<Output>;
    optional(): SchemaInterface<Output | undefined>;
}
type OutputOfType<Built> = Built extends SchemaInterface<infer Output> ? Output : never;
type ShapeType = Record<string, SchemaInterface<unknown>>;
type FlattenedObjectType<ObjectType> = { [Key in keyof ObjectType]: ObjectType[Key] };
type ObjectOutputType<Shape extends ShapeType> = FlattenedObjectType<
    { [Key in keyof Shape as undefined extends OutputOfType<Shape[Key]> ? never : Key]: OutputOfType<Shape[Key]> } &
    { [Key in keyof Shape as undefined extends OutputOfType<Shape[Key]> ? Key : never]?: OutputOfType<Shape[Key]> }
>;
export declare function atIndex<Output>(guard: GuardType<Output>): (index: number, value: unknown) => value is Output;
export declare const Schema: {
    object<Shape extends ShapeType>(shape: Shape): SchemaInterface<ObjectOutputType<Shape>>;
    array<Output>(item: SchemaInterface<Output>): SchemaInterface<Output[]>;
    number(): SchemaInterface<number>;
    string(): SchemaInterface<string>;
};
`

// abbreviatedGuardJournal is drizzle-kit's journal as Base declares it, each entry's key spelled as drizzle-kit
// writes it, and a sibling interface that leaves the key out.
const abbreviatedGuardJournal = `export interface JournalEntryInterface {
    idx: number;
    tag: string;
}
export interface JournalInterface {
    entries?: JournalEntryInterface[];
}
export interface TaggedEntryInterface {
    tag: string;
}
export interface TaggedJournalInterface {
    entries?: TaggedEntryInterface[];
}
`

// abbreviatedGuardImports opens each subject: the stand-in validation module and the journal's interfaces.
const abbreviatedGuardImports = "import { atIndex, Schema, type GuardType } from './validation';\n" +
	"import type { JournalEntryInterface, JournalInterface, TaggedEntryInterface, TaggedJournalInterface } " +
	"from './journal';\n"

// abbreviatedGuardFiles is a typed program around one subject, beside the validation module and the journal.
func abbreviatedGuardFiles(source string) map[string]string {
	return map[string]string{
		"subject.ts":    abbreviatedGuardImports + source,
		"validation.ts": abbreviatedGuardValidation,
		"journal.ts":    abbreviatedGuardJournal,
		"tsconfig.json": `{ "compilerOptions": { "strict": true, "target": "ES2022", "lib": ["ES2022"], ` +
			`"types": [] }, "include": ["**/*.ts"] }`,
	}
}

// A key of a schema's object literal takes a record as its contextual type, so no declaration reaches it. When the
// schema's check is annotated to an interface, `GuardType<JournalEntryInterface>`, and the interface declares the
// key, the name was chosen at that declaration and is judged there, so the schema's copy is silent (#502an5t): at
// the top of the shape, inside an array's elements under `.optional()`, and with the interface in the same file,
// where only its own member reports. Each silent row follows a reporting twin: the schema with no annotated guard,
// annotated to an interface that leaves the key out, annotated to the schema's own output, a literal beside the
// schema, a second schema the guard doesn't cover, and a function whose predicate names its second parameter,
// `(index: number, value: unknown) => value is I`, which is no guard of the kind a check is. Each row names the
// text and the zero-based line of every finding, in order.
func TestConsistencyNoAbbreviatedIdentifierLeavesAKeyTheGuardedInterfaceDeclares(test *testing.T) {
	test.Parallel()
	entrySchema := "const entrySchema = Schema.object({\n    idx: Schema.number(),\n    tag: Schema.string(),\n});\n"
	journalSchema := "const journalSchema = Schema.object({\n" +
		"    entries: Schema.array(Schema.object({ idx: Schema.number(), tag: Schema.string() })).optional(),\n" +
		"});\n"
	// The subject's first line is the third, after the two imports.
	const first = 2
	cases := []struct {
		name, source string
		want         []string
	}{
		{"control, a schema with no annotated guard", entrySchema, []string{fmt.Sprintf("idx@%d", first+1)}},
		{
			"a schema whose check is annotated to the interface",
			entrySchema + "export const isJournalEntry: GuardType<JournalEntryInterface> = entrySchema.check;\n",
			nil,
		},
		{
			"control, annotated to an interface that leaves the key out",
			entrySchema + "export const isTaggedEntry: GuardType<TaggedEntryInterface> = entrySchema.check;\n",
			[]string{fmt.Sprintf("idx@%d", first+1)},
		},
		{
			"control, annotated to the schema's own output",
			entrySchema + "export const isEntry: typeof entrySchema.check = entrySchema.check;\n",
			[]string{fmt.Sprintf("idx@%d", first+1)},
		},
		{
			"control, a guard whose predicate names a later parameter",
			entrySchema + "export const isJournalEntryAt: (index: number, value: unknown) => " +
				"value is JournalEntryInterface = atIndex(entrySchema.check);\n",
			[]string{fmt.Sprintf("idx@%d", first+1)},
		},
		{
			"control, a nested key with no annotated guard",
			journalSchema,
			[]string{fmt.Sprintf("idx@%d", first+1)},
		},
		{
			"a nested key in an optional array's elements",
			journalSchema + "const journalGuard: GuardType<JournalInterface> = journalSchema.check;\n" +
				"export const isJournal = journalGuard;\n",
			nil,
		},
		{
			"control, a nested key the interface's elements leave out",
			journalSchema + "export const isTaggedJournal: GuardType<TaggedJournalInterface> = journalSchema.check;\n",
			[]string{fmt.Sprintf("idx@%d", first+1)},
		},
		{
			"control, a literal beside the guarded schema",
			entrySchema + "export const isJournalEntry: GuardType<JournalEntryInterface> = entrySchema.check;\n" +
				"export const options = { idx: 1 };\n",
			[]string{fmt.Sprintf("idx@%d", first+5)},
		},
		{
			"control, a second schema the guard doesn't cover",
			entrySchema + "export const isJournalEntry: GuardType<JournalEntryInterface> = entrySchema.check;\n" +
				"export const otherSchema = Schema.object({ idx: Schema.number() });\n",
			[]string{fmt.Sprintf("idx@%d", first+5)},
		},
		{
			"the interface in the same file reports at its own member",
			"interface LocalEntryInterface {\n    idx: number;\n}\n" + entrySchema +
				"export const isLocalEntry: GuardType<LocalEntryInterface> = entrySchema.check;\n",
			[]string{fmt.Sprintf("idx@%d", first+1)},
		},
	}
	for _, testCase := range cases {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := rule_testing.RunTypedFiles(
				test,
				ConsistencyNoAbbreviatedIdentifier,
				abbreviatedGuardFiles(testCase.source),
				"subject.ts",
			)
			covered := []string{}
			for _, diagnostic := range result.Diagnostics {
				line, _ := scanner.GetECMALineAndByteOffsetOfPosition(result.SourceFile, diagnostic.Range.Pos())
				text := result.SourceFile.Text()[diagnostic.Range.Pos():diagnostic.Range.End()]
				covered = append(covered, fmt.Sprintf("%s@%d", text, line))
			}
			if strings.Join(covered, ",") != strings.Join(testCase.want, ",") {
				test.Fatalf("expected findings at %v, got %v", testCase.want, covered)
			}
		})
	}
}

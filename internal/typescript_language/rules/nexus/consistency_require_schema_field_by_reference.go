package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/test_material"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// schemaFieldModule is the module Nexus declares its schema builders in, `Schema.input(...)` and its kin, as every
// file imports it.
const schemaFieldModule = "@nexus/source/schema/Schema"

// The names schemaFieldModule exports the builders the rule reads under: the two whose fields it judges, the three
// that hold a list of what they're handed, the object it reads through, and the two literal builders.
const (
	schemaFieldInputName    = "input"
	schemaFieldOutputName   = "output"
	schemaFieldArrayName    = "array"
	schemaFieldRecordName   = "record"
	schemaFieldJsonTextName = "jsonText"
	schemaFieldObjectName   = "object"
	schemaFieldLiteralName  = "literal"
	schemaFieldOneOfName    = "oneOf"
)

// schemaFieldMergeName is the member of an input's and an output's class that lays more fields over its own.
const schemaFieldMergeName = "merge"

// schemaFieldFormFunction is one of Structure's form entry points, by the module that declares it and its name there.
type schemaFieldFormFunction struct {
	module string
	name   string
}

// schemaFieldFormFunctions are Structure's form entry points: a form's schema is the value handed to the `schema`
// property of one's first argument, an object literal or a JSX element's attributes. Today's Structure gives useForm,
// FormSchemaProvider and GraphQlMutationForm, which lays its `schema` over the form it generates, a `schema`; Form and
// Survey are read the same way should either take one.
var schemaFieldFormFunctions = []schemaFieldFormFunction{
	{module: "@structure/source/components/forms/hooks/useForm", name: "useForm"},
	{module: "@structure/source/components/forms/providers/FormSchemaProvider", name: "FormSchemaProvider"},
	{module: "@structure/source/components/forms/Form", name: "Form"},
	{module: "@structure/source/components/forms/Survey", name: "Survey"},
	{module: "@structure/source/api/graphql/forms/GraphQlMutationForm", name: "GraphQlMutationForm"},
}

// schemaFieldFormProperty is the property of a form entry point's first argument that hands it the form's schema.
const schemaFieldFormProperty = "schema"

// The rule's message ids.
const (
	schemaFieldInPlaceId = "fieldBuiltInPlace"
	schemaFieldOneOfId   = "fieldOneOfInPlace"
)

// schemaFieldTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/consistency-require-schema-field-by-reference.json`.
var schemaFieldTexts = map[string]policy.MessageHandle{
	schemaFieldInPlaceId: policy.MessageOf("nexus/consistency-require-schema-field-by-reference", schemaFieldInPlaceId),
	schemaFieldOneOfId:   policy.MessageOf("nexus/consistency-require-schema-field-by-reference", schemaFieldOneOfId),
}

// ConsistencyRequireSchemaFieldByReference reports a field an input, an output or a form builds in place rather than
// takes by reference from where it is born (#cyzk0c9, Kirk's design through #m38k0rn). A field is born once, in its
// entity or a named home beside its module, and every schema that carries it names it there, narrowing it where it
// means to, so a field's type, its limits and its description are said once and can't drift between the inputs,
// outputs and forms that take it.
//
//	invalid: Schema.input({ title: Schema.string().lengthBetween(3, 32) })
//	invalid: Schema.output({ total: filledNumber() })             (a helper builds it in place one step removed)
//	invalid: Schema.output({ status: Schema.oneOf(OrderStatusKind) })
//	valid:   Schema.input({ title: PostEntitySchema.fields.title.lengthBetween(3, 32) })
//	valid:   Schema.output({ items: Schema.array(PostOutputSchema), kind: Schema.literal('Post') })
//
// # Where it looks
//
// The fields of the object literal handed to Nexus's `Schema.input(...)` or `Schema.output(...)`, to `.merge({...})`
// on an input or an output, and to a form's `Schema.object({...})`. Each builder is told by its symbol, the function
// `@nexus/source/schema/Schema` exports under that name, through any import alias or namespace import. A merge is
// the `merge` member of the classes `input` and `output` return, read off their signatures, called on an instance of
// either. A form's schema is the value handed to the `schema` property of the first argument of Structure's
// `useForm`, `FormSchemaProvider`, `Form`, `Survey` or `GraphQlMutationForm`, each told by its symbol in the module
// that declares it, by a call or a JSX element: the `Schema.object({...})` there, or the one a const of the same file
// holds when the value names it. A form schema a const of another file holds, or one a function or a hook such as
// `React.useMemo` builds, is not followed, since the rule reports where fields are written and reads one file. Entities
// and `...Fields` homes are where fields are born, so the rule never looks there.
//
// # A field's root
//
// A field is read from the start of its method chain. A call on a schema that answers a schema, `.optional()`,
// `.nullable()`, `.lengthBetween(3, 32)`, `.description(...)` and any other, is told by the checker's types and
// stripped, so a schema that narrows a field it took still starts from where it took it. Parentheses, `as`,
// `satisfies` and `!` are stripped too.
//
//   - A root that is a name or a property, `PostEntitySchema.fields.title`, `SignInFields.password`,
//     `PostOutputSchema`, takes the field by reference and passes, as a spread and a shorthand property do.
//   - `Schema.array`, `Schema.record` and `Schema.jsonText` hold a list or a map of what they are handed, so each
//     argument is read as a field of its own: `Schema.array(PostOutputSchema)` passes, and
//     `Schema.array(Schema.string())` is reported at its `Schema.string()`.
//   - `Schema.object({...})` at a root is read through: each of its fields is judged the same way, where it sits.
//   - `Schema.literal(...)` with one value, not spread, is a union's tag, `kind: Schema.literal('Post')`, and passes:
//     a single value has no domain to be born anywhere, and it names the member it sits in. One with several
//     values, or a spread, says a kind's values in place and is reported.
//   - `Schema.oneOf(SomeKind)` is reported under a message of its own: the Kind says the values once, but the field,
//     its nullability and its description, is said again here, and belongs in a named home.
//   - Any other call at the root, Nexus's or a helper's, `Schema.string()` or `filledText(256)`, builds the field in
//     place and is reported, as is any other root.
//
// # External schemas
//
// A schema a const names `...ExternalSchema` writes down another system's fields, a partner's request or a provider's
// response, so it is those fields' home, and every field inside it is left alone, a nested object's among them
// (#m38k0rn). It is told the way every rule about names tells it, by rule.IsExternalContractMember: the climb from a
// field through the expressions a schema is built from to a const whose name ends in `ExternalSchema`. A `let`, a
// name with the word in its middle, and a schema a function builds are the project's own and judged.
//
// # Test material
//
// A test, a scenes file and any file in a `tests` folder (test_material.IsTestMaterial) build schemas on purpose and
// are never judged.
//
// # Which programs
//
// Only one whose `paths` map `@nexus/source/schema/Schema` to a file exporting the builders, and
// `@nexus/source/schema/SchemaInterface` to one exporting the interface `SchemaInterface`, by which a chain is read.
// Each part is judged only where its builder is exported, and forms only where Structure's modules are mapped. Those
// files, and everything they import, are the rule's program fingerprint.
//
// # No fix
//
// Where a field is born, its entity or which named home, is the author's call, so the message says where fields are
// born and leaves the move to them.
var ConsistencyRequireSchemaFieldByReference = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-schema-field-by-reference",

	// Each builder, merge and form entry point is told by its symbol, and a chain's links by their types.
	NeedsTypeChecker: true,

	// The modules' files are where the program's `paths` map their names, a compiler option, and what they export is a
	// read of those other files, so their import closure is the program fingerprint. Whether the file is test material
	// reads its path from the project root and the `tests` folders Next serves as routes, both compiler options.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: schemaFieldFingerprint,
	TypeReach:          rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		if test_material.IsTestMaterial(
			ruleContext.SourceFile.FileName().AsString(),
			ruleContext.FilePathFromRoot(),
			ruleContext.TestsRoutes(),
		) {
			// A test builds schemas on purpose, to exercise what it tests.
			return nil
		}
		judgment := &schemaFieldJudgment{ruleContext: ruleContext, program: ruleContext.Program}
		return rule.Listeners{
			ast.KindCallExpression:        judgment.checkCall,
			ast.KindJsxOpeningElement:     judgment.checkJsxElement,
			ast.KindJsxSelfClosingElement: judgment.checkJsxElement,
		}
	},
}

// schemaFieldFingerprint is the rule's program fingerprint: each file the modules' names map to, and everything those
// files import.
func schemaFieldFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	moduleNames := []string{schemaFieldModule, schemaInterfaceModule}
	for _, formFunction := range schemaFieldFormFunctions {
		moduleNames = append(moduleNames, formFunction.module)
	}
	return mapped_module.FilesContentFingerprint(program, moduleNames)
}

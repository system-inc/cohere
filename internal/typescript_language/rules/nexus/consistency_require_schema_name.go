package nexus

import (
	"crypto/sha256"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/type_checking/mapped_module"
	"github.com/system-inc/cohere/policy"
)

// schemaInterfaceModule is the module nexus declares what every schema satisfies in, and the type a schema produces,
// as every file imports it.
const schemaInterfaceModule = "@nexus/source/schema/SchemaInterface"

// schemaEntityModule is the module nexus declares its entity schema in, the class Schema.entity() makes, and the
// interface every entity declares, whatever its class.
const schemaEntityModule = "@nexus/source/schema/EntitySchema"

// The names the modules export the rule's types under: what a schema satisfies, the type a schema produces, the
// class an entity schema is, and the interface every entity's class declares, which a status entity's
// StatusEntitySchema implements through StoredEntitySchemaInterface without extending EntitySchema.
const (
	schemaInterfaceName       = "SchemaInterface"
	schemaOutputTypeName      = "SchemaOutputType"
	schemaEntityName          = "EntitySchema"
	schemaEntityInterfaceName = "EntitySchemaInterface"
)

// The suffixes the rule requires: a schema's, an entity schema's, and its value type's.
const (
	schemaNameSuffix       = "Schema"
	schemaEntityNameSuffix = "EntitySchema"
	schemaOutputNameSuffix = "Type"
)

// The rule's message ids.
const (
	schemaNameSchemaId     = "schemaNotNamedSchema"
	schemaNameEntityId     = "entityNotNamedEntitySchema"
	schemaNameNotSchemaId  = "notSchemaNamedSchema"
	schemaNameOutputTypeId = "outputTypeNotNamedType"
	schemaNameNotEntityId  = "notEntityNamedEntitySchema"
)

// schemaNameTexts are the rule's messages by id, whose wording lives in
// `policy/messages/typescript/consistency-require-schema-name.json`.
var schemaNameTexts = map[string]policy.MessageHandle{
	schemaNameSchemaId:     policy.MessageOf("nexus/consistency-require-schema-name", schemaNameSchemaId),
	schemaNameEntityId:     policy.MessageOf("nexus/consistency-require-schema-name", schemaNameEntityId),
	schemaNameNotSchemaId:  policy.MessageOf("nexus/consistency-require-schema-name", schemaNameNotSchemaId),
	schemaNameOutputTypeId: policy.MessageOf("nexus/consistency-require-schema-name", schemaNameOutputTypeId),
	schemaNameNotEntityId:  policy.MessageOf("nexus/consistency-require-schema-name", schemaNameNotEntityId),
}

// ConsistencyRequireSchemaName reports a schema value whose name doesn't say what it is (#ygjjtsd). nexus declares a
// shape once, as a schema, and reads its type off it: `AccountEmailSchema` is what a value is checked against, and
// `AccountEmailType = SchemaOutputType<typeof AccountEmailSchema>` is the value. A name that ends in its role tells
// whoever meets it anywhere which of the two it holds, and whether it is an entity, a noun the program keeps.
//
//	invalid: export const AccountEmail = Schema.object({ ... });             (a schema, named without Schema)
//	invalid: export const AccountEmailSchema = Schema.entity('AccountEmail', { ... }, { ... });
//	invalid: export const RowSchema = { id: 'string' };                       (named Schema, and no schema)
//	invalid: export type AccountEmail = SchemaOutputType<typeof AccountEmailSchema>;
//	valid:   export const AccountEmailSchema = Schema.object({ ... });
//	valid:   export const AccountEmailEntitySchema = Schema.entity('AccountEmail', { ... }, { ... });
//	valid:   export type AccountEmailType = SchemaOutputType<typeof AccountEmailSchema>;
//
// # What it judges
//
// A `const` at a module's top level declared by a plain name, exported or the file's own, and a type alias anywhere.
// A local inside a function, a parameter, a property, a destructured binding, a `let`, and a function declaration
// hold or make a schema for the code around them, so none is judged.
//
// Every verdict is read off a type through the checker, never off how the initializer is spelled:
//
//   - A const whose type is assignable to nexus's `SchemaInterface<unknown>`, which every schema of any output is,
//     ends in `Schema`. So a schema annotated with an alias of its class, one a helper returns, one read off another
//     module, and one typed as `SchemaInterface<string>` are judged alike.
//   - A const whose type is an entity ends in `EntitySchema`: an instance of nexus's `EntitySchema`, what
//     Schema.entity() makes, or of a class whose declared heritage, its `extends` and `implements` clauses and each
//     interface's own `extends`, reaches `EntitySchema` or nexus's `EntitySchemaInterface`, or a value typed as that
//     interface itself. So a status entity, Schema.entity() given `byStatus`, whose StatusEntitySchema extends no
//     entity class and implements StoredEntitySchemaInterface, is an entity too. It is judged by what a class
//     declares, never by its members, so a class shaped as an entity that declares none, or one implementing an
//     interface of that name another module declares, is no entity. An entity is an object schema with the facts a
//     store keeps it by, so the name says both. A schema named `...EntitySchema` that is no entity is reported too,
//     so that suffix can be trusted as well, where the program's nexus exports `EntitySchema` or
//     `EntitySchemaInterface`; without either, no schema can be told for an entity, and with only the class, an
//     entity is what extends it.
//   - A const whose name ends in `Schema` and whose type is no schema is reported too, so the suffix can be trusted: a
//     record of schemas, a module's record of its entities and inputs, a GraphQL schema, or a JSON Schema document
//     written as an object. A const holding a function is judged by what it answers, as a function declaration is
//     named for what it makes: one whose every call answers a schema, or nothing, may end in `Schema`,
//     `createSurveyValidationSchema`, and one that answers anything else may not. A function is never required to
//     end in `Schema`, since it is no schema. A type the checker can't name, `any`, `unknown`, `never` or one it
//     failed to resolve, says nothing either way, so such a const is left alone.
//   - A type alias whose target is a reference to nexus's `SchemaOutputType`, through any import alias or namespace,
//     ends in `Type`: it names a schema's value, which our type suffix rule allows four endings for, and this
//     one is the value's. Its argument is not read, so `SchemaOutputType<typeof AccountEmailSchema>` and a generic
//     helper's `SchemaOutputType<Schema>` are judged alike. An alias that wraps the reference, `Readonly<...>` or an
//     intersection with it, names a type of its own, and is not judged. One a component takes as its properties
//     ends in `Type` too, in its own file or any other, and structure/react-component-require-properties-type-suffix
//     leaves it alone, since each naming shape has one rule that owns it (#4b337jk) and this one is this rule's
//     (#yqz2era).
//
// A name is the suffix after at least one character, so nexus's own `Schema` namespace, which ends in nothing, is no
// schema's name, and a schema named `Schema` alone is reported.
//
// # Inputs
//
// An input, a schema a route decodes from outside the program, will end in `InputSchema` once nexus declares that role
// as a type of its own, `Schema.input(...)` beside Schema.entity() (#ap1fq6m). nexus has no such type yet, and telling
// an input from the routes that take it, or from its name, would judge by use or by the very name the rule checks.
// Until nexus declares it, an input is judged as every other schema is, by its `Schema` suffix.
//
// # Which programs
//
// Only one whose nexus has the types: its `paths` map `@nexus/source/schema/SchemaInterface` to a file that exports the
// interface `SchemaInterface` and the type alias `SchemaOutputType`, and `@nexus/source/schema/EntitySchema` to one
// that exports the class `EntitySchema` and the interface `EntitySchemaInterface`, each read through the checker by
// name and kind. Each part is judged only where its own type is exported: a const by `SchemaInterface`, an entity by
// `EntitySchema` or `EntitySchemaInterface`, a type alias by `SchemaOutputType`, so a project on a nexus without one of
// them is never told to name for it. Those files, and everything they import, are the rule's program fingerprint.
//
// # No fix
//
// A rename reaches every file that imports the name, and the plain name is often taken by the value type already, so
// the new name is a person's call. The message names the suffix.
var ConsistencyRequireSchemaName = rule.Rule[rule.NoOptions]{
	Name: "nexus/consistency-require-schema-name",

	// A const is judged by its type, and a type alias by the declaration its target resolves to.
	NeedsTypeChecker: true,

	// The modules' files are where the program's `paths` map their names, a compiler option, and what they export is a
	// read of those other files, so their import closure is the program fingerprint. A const's type can come from a
	// helper's body in a file it imports, which that file's shape holds.
	ProgramReads:       rule.ReadsCompilerOptions | rule.ReadsModuleResolution | rule.ReadsOtherFiles,
	ProgramFingerprint: schemaNameFingerprint,
	TypeReach:          rule.TypeReachShapes,

	Run: func(ruleContext rule.Context, options rule.Given[rule.NoOptions]) rule.Listeners {
		if ruleContext.TypeChecker == nil || ruleContext.Program == nil || ruleContext.SourceFile == nil {
			return nil
		}
		judgment := &schemaNameJudgment{ruleContext: ruleContext, program: ruleContext.Program}
		return rule.Listeners{
			ast.KindVariableStatement:    judgment.checkVariables,
			ast.KindTypeAliasDeclaration: judgment.checkTypeAlias,
		}
	},
}

// schemaNameFingerprint is the rule's program fingerprint: each file the modules' names map to, and everything those
// files import.
func schemaNameFingerprint(program rule.Program, _ rule.Given[rule.NoOptions]) [sha256.Size]byte {
	return mapped_module.FilesContentFingerprint(program, []string{schemaInterfaceModule, schemaEntityModule})
}

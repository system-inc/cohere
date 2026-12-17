# `nexus/consistency-require-schema-name`

|                        |                                                                                    |
| ---------------------- | ---------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `system-inc/base` and `system-inc/structure` (#ygjjtsd)       |
| Findings               | 504 in api, 303 in www, 49 in ahra on 2026-12-16                                   |
| Plugin                 | cohere-native, `nexus`                                                             |
| Auto-fixable           | no, deliberately (a rename reaches every importer, and the new name is a person's) |
| Needs type information | yes, every verdict is read off a type                                              |
| CPU on ahra            | 394 ms over 6,828 files (`--timing`, 2026-12-16)                                   |

## What it checks

nexus declares a shape once, as a schema, and reads its value type off it. A name that ends in
its role says which of the two a reader is holding:

- A module-level `const` whose type is assignable to nexus's `SchemaInterface<unknown>` ends in
  `Schema`: `AccountEmailSchema`.
- One whose type is an entity ends in `EntitySchema`: `AccountEmailEntitySchema`. An entity is an
  instance of nexus's `EntitySchema`, what `Schema.entity(...)` makes, or of a class whose declared
  heritage, its `extends` and `implements` clauses and each interface's own `extends`, reaches
  `EntitySchema` or nexus's `EntitySchemaInterface`, or a value typed as that interface itself.
  So a status entity, `Schema.entity(...)` given `byStatus`, is one: its `StatusEntitySchema`
  extends `BaseSchema` and implements `StoredEntitySchemaInterface`, which extends
  `EntitySchemaInterface`. A schema that is no entity may not end in `EntitySchema`, where the
  program's nexus exports either, so that suffix can be trusted too.
- One that ends in `Schema` and is no schema is refused, so the suffix can be trusted. A const
  holding a function is judged by what it answers: it may end in `Schema` where every call answers
  a schema or nothing, `createSurveyValidationSchema`, and it is never required to.
- A type alias whose target is nexus's `SchemaOutputType` ends in `Type`: `AccountEmailType`,
  unless a component in its file takes it as its properties, which
  `structure/react-component-require-properties-type-suffix` names `...Properties`.

Never judged: a local, a parameter, a property, a destructured binding, a `let`, a function
declaration, and a const the checker types as `any`, `unknown` or `never`.

## Five decisions the tasks left open

**Every verdict is read off a type.** A schema annotated with an alias of its class, one a helper
returns, and one typed `SchemaInterface<string>` are judged alike, and an entity is told by its
class symbol, walked up what it extends and implements, never by `Schema.entity` being written.
Pinned by the rows `a schema a helper returns, named without Schema`, `a schema typed through an
alias, named without Schema`, `an entity a helper returns, named only Schema` and `an entity of a
class extending EntitySchema, named only Schema`.

**An entity is what its class declares, never its shape.** 0.2.1220 told an entity only by the
`EntitySchema` class, so it refused every status entity named `...EntitySchema`, whose class
implements nexus's entity interface without extending that class. The walk now follows
`implements` and an interface's own `extends` to `EntitySchemaInterface`, by its symbol, so a class
with every member of the interface that declares none, and one implementing an interface of that
name another module declares, are still no entity. Where nexus exports only the class, an entity is
what extends it, as before. Pinned by `a status entity named EntitySchema`, `a status entity named
only Schema`, `a schema shaped as an entity that declares none, named EntitySchema`, `a schema
implementing another module's EntitySchemaInterface, named EntitySchema`, and the gate rows
`EntitySchema exported under another name, and EntitySchemaInterface exported` and
`EntitySchemaInterface exported under another name, and EntitySchema exported`.

**A function is judged by what it answers.** The first census on www refused
`createSurveyValidationSchema` and `getValueSchema`, Structure's builders, written as
`const ... = function(...)`. A function declaration of the same name would not be judged at all, and
the name says truly what it makes, so a function-valued const is held to the suffix only where its
calls answer something other than a schema. `loadServedSchema`, which answers a GraphQL schema, is
still refused. Pinned by `a function that answers a schema, named either way` and `a function that
answers no schema, named Schema`.

**A component's properties type belongs to the React rule.** The first census on api found 44 output
types named `...Properties`, each a React email component's parameter type, which the React rule
requires, so no name passed both rules. Each naming shape has one owning rule (#4b337jk), so part 3
skips an alias a component in its file takes as its properties, read through the react shelf's
`react.ForEachComponentPropertiesType`, the very predicate the React rule collects with, so the two
can't disagree. Pinned by `a component's properties type named Properties` and `the alias with no
component taking it`.

**Inputs wait for nexus.** `Schema.input(...)` doesn't exist yet. Until nexus declares the role, an
input is judged as every schema is, by `Schema`, and the rule's doc says so.

## What it costs

`--timing` bills the rule 394 ms on ahra, most of it the checker inferring the type of each
module-level const for the first time, work the other type-aware rules would do anyway. A CPU
profile of the same run bills the rule's own code 0.11 s. Two filters were measured and dropped:
reading `SchemaInterface`'s members before assignability, and skipping a const written as a
literal or a function, which moved the timing from 394 ms to 365 ms and would have read the
initializer's spelling.

## Which programs

Each part is gated on its own type, read through the checker by name and kind from where the
program's `paths` map `@nexus/source/schema/SchemaInterface` and `@nexus/source/schema/EntitySchema`.
Those files' paths and text are the rule's program fingerprint. Pinned by the gate rows: no nexus
mapped, no SchemaInterface module, SchemaInterface under another name or as a type alias,
SchemaOutputType under another name or as an interface, EntitySchema or EntitySchemaInterface
under another name, both of them under other names, and no EntitySchema module.

## The census, 2026-12-16

Each consumer takes the rule with an override naming #ap1fq6m at install, phi_api's rename wave.
Nexus's own share appears in api and www alike, since both carry it.

api-phi-health, 504: Base 105, Nexus 151, api's own 248. The tree moved while the census ran, with
phi_api's renames under way, so the counts below are the second run's.

- 292 schemas named without `Schema`, nearly all inputs named `...Input`, which the wave makes
  `...InputSchema`.
- 166 entities named `...Entity` or a bare noun, which become `...EntitySchema`.
- 45 values named `Schema` that are no schema: 34 module records (`AccountModuleSchema`, a record of
  a module's entities and inputs), `BaseFoundationSchema`, `BaseModulesSchema`, `VideoSchema` and
  `ApiWorkerSchema` of the same kind, `ApiWorkerServedSchema`, and GraphQL schemas in tests
  (`testSchema`, `noteSchema`).
- 1 output type, `WaitListConfirmationEmailProperties`, which a template's function and a generic
  argument take but no component does. The 43 a component takes now pass.

www-phi-health, 303: Nexus 151, Structure 1 (`loadServedSchema`), www's own 151, nearly all
`...Input` schemas in nexus-project and the same module records.

ahra, 49: nexus 20 (the module records, GraphQL test schemas, two entity fixtures, one test schema),
Structure 1 (`loadServedSchema`), ahra's own 28: `nullableString` and its siblings, schemas a file
shares, and three values named `Schema` that are no schema (a shape's record of fields, a JSON
Schema document for Codex, a version string).

Reading status entities as entities (#17rx46b) moved 10 findings on 2026-12-16, every one now told
as an entity. In api with Base, 8 status entities left `schemaNotNamedSchema` for
`entityNotNamedEntitySchema`, the five the wave renames and three test locals, and one entity
typed as `EntitySchemaInterface` that no part judged before joined its siblings, 508 to 509. In
www, nexus's own status entity test local moved, 303 either way.

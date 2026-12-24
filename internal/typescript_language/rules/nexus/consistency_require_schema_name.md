# `nexus/consistency-require-schema-name`

|                        |                                                                                    |
| ---------------------- | ---------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `system-inc/base` and `system-inc/structure` (#ygjjtsd)       |
| Plugin                 | cohere-native, `nexus`                                                             |
| Auto-fixable           | no, deliberately (a rename reaches every importer, and the new name is a person's) |
| Needs type information | yes, every verdict is read off a type                                              |
| CPU                    | 394 ms on a project of 6,828 files (`--timing`, 2026-12-16)                        |

## What it checks

nexus declares a shape once, as a schema, and reads its value type off it. A name that ends in
its role says which of the two a reader is holding:

- A module-level `const` whose type is assignable to nexus's `SchemaInterface<unknown>` ends in
  `Schema`: `AccountEmailSchema`.
- One whose type is an entity ends in `EntitySchema`: `AccountEmailEntitySchema`. An entity is an
  instance of a class `Schema.entity(...)` returns, `EntitySchema` or, given `byStatus`,
  `StatusEntitySchema`, or of a class whose declared heritage, its `extends` and `implements`
  clauses and each interface's own `extends`, reaches either or nexus's `EntitySchemaInterface`, or
  a value typed as that interface itself. A schema that is no entity may not end in
  `EntitySchema`, where the program's nexus makes entities, so that suffix can be trusted too.
- One that ends in `Schema` and is no schema is refused, so the suffix can be trusted. A const
  holding a function is judged by what it answers: it may end in `Schema` where every call answers
  a schema or nothing, `createOrderSchema`, and it is never required to.
- A type alias whose target is nexus's `SchemaOutputType` ends in `Type`: `AccountEmailType`,
  wherever it is, a component's properties type among them, which
  `structure/react-component-require-properties-type-suffix` leaves to this rule.

Never judged: a local, a parameter, a property, a destructured binding, a `let`, a function
declaration, and a const the checker types as `any`, `unknown` or `never`.

## Six decisions the tasks left open

**Every verdict is read off a type.** A schema annotated with an alias of its class, one a helper
returns, and one typed `SchemaInterface<string>` are judged alike, and an entity is told by what
its class extends and implements, never by `Schema.entity` being written.
Pinned by the rows `a schema a helper returns, named without Schema`, `a schema typed through an
alias, named without Schema`, `an entity a helper returns, named only Schema` and `an entity of a
class extending EntitySchema, named only Schema`.

**An entity is what its class declares, never its shape.** The walk follows `extends`, `implements`
and an interface's own `extends`, by symbol, so a class with every member of nexus's
`EntitySchemaInterface` that declares none, and one implementing an interface of that name another
module declares, are no entity. Pinned by `a status entity named EntitySchema`, `a status entity
named only Schema`, `a schema shaped as an entity that declares none, named EntitySchema`, and `a
schema implementing another module's EntitySchemaInterface, named EntitySchema`.

**The classes and the interface are read off nexus's builders, never found by their files.** Looked
for at one path, they are missed the day nexus moves that file, and the rule says nothing of any
entity (#vw1zc3f). So the classes are what `Schema.entity` returns, across its overloads, and the
interface is read from the target `Schema.belongsTo` takes, `() => EntitySchemaInterface`. Their
names, their files and the facts they hold can all change: one version of nexus keeps an entity's
facts on its `definition` and another on the entity itself. Only `@nexus/source/schema/Schema`,
which every entity is declared through, and the two builders' names are read by name. Pinned by
`TestConsistencyRequireSchemaNameTellsAnEntityWhereverNexusDeclaresIt`.

**A function is judged by what it answers.** A first census refused builders such as
`createOrderSchema`, written as `const ... = function(...)`. A function declaration of the same name
would not be judged at all, and the name says truly what it makes, so a function-valued const is
held to the suffix only where its calls answer something other than a schema of nexus's. One named
`...Schema` that answers a GraphQL schema is still refused. Pinned by
`a function that answers a schema, named either way` and
`a function that answers no schema, named Schema`.

**A schema's value type is this rule's, even as a component's properties.** A first census found
dozens of output types named `...Properties`, each an email component's parameter type, which the
React rule required, so no name passed both rules. Each naming shape has one owning rule (#4b337jk).
Deferring to the React rule in the alias's own file (#ygjjtsd) left an alias that components in
other files take refused by both rules, under either name. So ownership goes the other way
(#yqz2era): an output type ends in `Type` in every file, and the React rule leaves a properties type
alone when it is a type alias whose target is nexus's `SchemaOutputType`, told by symbol against
what the same module exports, as this rule tells it. A writer reads the name off the line, and the
React rule reads only the parameter's declaration, so both stay cached. Pinned here by
`a component's properties type named Properties` and `a component's properties type named Type`, and
in the React rule by `a component in another file taking a schema output named Type` and
`a plain interface named Type`.

**Inputs wait for nexus.** `Schema.input(...)` doesn't exist yet. Until nexus declares the role, an
input is judged as every schema is, by `Schema`, and the rule's doc says so.

## What it costs

`--timing` bills the rule about 0.4 s on a large project, most of it the checker inferring the type
of each module-level const for the first time, work the other type-aware rules would do anyway. A
CPU profile of the same run bills the rule's own code about a quarter of that. Two filters were
measured and dropped: reading `SchemaInterface`'s members before assignability, and skipping a const
written as a literal or a function, which together saved less than a tenth and would have read the
initializer's spelling.

## Which programs

Each part is gated on its own type or builder, read through the checker by name and kind from where
the program's `paths` map `@nexus/source/schema/SchemaInterface` and `@nexus/source/schema/Schema`.
Those files' paths and shapes, and what they import, are the rule's program fingerprint. Pinned by the
gate rows: no nexus mapped, no SchemaInterface module, SchemaInterface under another name or as a
type alias, SchemaOutputType under another name or as an interface, both builders under other names,
and no Schema module.

## What it finds

- Schemas named without `Schema`, over half of the findings on a large project and nearly all of
  them inputs named `...Input`, which become `...InputSchema`.
- Entities named `...Entity` or a bare noun, about three in ten, which become `...EntitySchema`.
- Values named `Schema` that are no schema: a record of a module's entities and inputs, and GraphQL
  schemas in tests.
- Output types named `...Properties`, each an email's properties. Each becomes `...Type`, and its
  components take it under that name, which the React rule leaves alone.

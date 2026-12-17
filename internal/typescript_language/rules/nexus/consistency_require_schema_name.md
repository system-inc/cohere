# `nexus/consistency-require-schema-name`

|                        |                                                                                    |
| ---------------------- | ---------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `system-inc/base` and `system-inc/structure` (#ygjjtsd)       |
| Findings               | 551 in api, 303 in www, 182 in ahra on 2026-12-16                                  |
| Plugin                 | cohere-native, `nexus`                                                             |
| Auto-fixable           | no, deliberately (a rename reaches every importer, and the new name is a person's) |
| Needs type information | yes, every verdict is read off a type                                              |
| CPU on ahra            | 394 ms over 6,828 files (`--timing`, 2026-12-16)                                   |

## What it checks

nexus declares a shape once, as a schema, and reads its value type off it. A name that ends in
its role says which of the two a reader is holding:

- A module-level `const` whose type is assignable to nexus's `SchemaInterface<unknown>` ends in
  `Schema`: `AccountEmailSchema`.
- One whose type is nexus's `EntitySchema`, what `Schema.entity(...)` makes, or a class extending
  it, ends in `EntitySchema`: `AccountEmailEntitySchema`. A schema that is no entity may not, where
  the program's nexus exports `EntitySchema`, so that suffix can be trusted too. api had none on
  2026-12-16, since no const there ends in `EntitySchema` yet.
- One that ends in `Schema` and is no schema is refused, so the suffix can be trusted. A const
  holding a function is judged by what it answers: it may end in `Schema` where every call answers
  a schema or nothing, `createSurveyValidationSchema`, and it is never required to.
- A type alias whose target is nexus's `SchemaOutputType` ends in `Type`: `AccountEmailType`,
  wherever it is, a component's properties type among them, which
  `structure/react-component-require-properties-type-suffix` leaves to this rule.

Never judged: a local, a parameter, a property, a destructured binding, a `let`, a function
declaration, and a const the checker types as `any`, `unknown` or `never`.

## Four decisions the task left open

**Every verdict is read off a type.** A schema annotated with an alias of its class, one a helper
returns, and one typed `SchemaInterface<string>` are judged alike, and an entity is told by its
class symbol, walked up its `extends` chain, never by `Schema.entity` being written. Pinned by the
rows `a schema a helper returns, named without Schema`, `a schema typed through an alias, named
without Schema`, `an entity a helper returns, named only Schema` and `an entity of a class
extending EntitySchema, named only Schema`.

**A function is judged by what it answers.** The first census on www refused
`createSurveyValidationSchema` and `getValueSchema`, Structure's builders, written as
`const ... = function(...)`. A function declaration of the same name would not be judged at all, and
the name says truly what it makes, so a function-valued const is held to the suffix only where its
calls answer something other than a schema. `loadServedSchema`, which answers a GraphQL schema, is
still refused. Pinned by `a function that answers a schema, named either way` and `a function that
answers no schema, named Schema`.

**A schema's value type is this rule's, even as a component's properties.** The first census on api
found 44 output types named `...Properties`, each a React email component's parameter type, which
the React rule required, so no name passed both rules. Each naming shape has one owning rule
(#4b337jk). Deferring to the React rule in the alias's own file (#ygjjtsd) left an alias in one file
that components in others take, `WaitListConfirmationEmailProperties`, refused by both rules under
either name. So ownership goes the other way (#yqz2era): an output type ends in `Type` in every
file, and the React rule leaves a properties type alone when it is a type alias whose target is
nexus's `SchemaOutputType`, told by symbol against what the same module exports, as this rule tells
it. A writer reads the name off the line, and the React rule reads only the parameter's declaration,
so both stay cached. Pinned here by `a component's properties type named Properties` and `a
component's properties type named Type`, and in the React rule by `a component in another file
taking a schema output named Type` and `a plain interface named Type`.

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
SchemaOutputType under another name or as an interface, EntitySchema under another name, and no
EntitySchema module.

## The census, 2026-12-16

Each consumer takes the rule with an override naming #ap1fq6m at install, phi_api's rename wave.
Nexus's own share appears in api and www alike, since both carry it.

api-phi-health, 551: Base 116, Nexus 151, api's own 284, at api's 8c7b18e3 with phi_api's renames
under way, 43 more than the same tree under #ygjjtsd's deferral.

- 298 schemas named without `Schema`, nearly all inputs named `...Input`, which the wave makes
  `...InputSchema`.
- 164 entities named `...Entity` or a bare noun, which become `...EntitySchema`.
- 45 values named `Schema` that are no schema: 34 module records (`AccountModuleSchema`, a record of
  a module's entities and inputs), `BaseFoundationSchema`, `BaseModulesSchema`, `VideoSchema` and
  `ApiWorkerSchema` of the same kind, `ApiWorkerServedSchema`, and GraphQL schemas in tests
  (`testSchema`, `noteSchema`).
- 44 output types named `...Properties`, each an email's properties: 43 a component in the alias's
  own file takes, and `WaitListConfirmationEmailProperties`, which components in two other files
  take. Each becomes `...Type`, and its components take it under that name, which the React rule
  leaves alone.

www-phi-health, 303: Nexus 151, Structure 1 (`loadServedSchema`), www's own 151, nearly all
`...Input` schemas in nexus-project and the same module records.

ahra, 182, after it took the Structure www carries: that Structure's Nexus 151, ahra's own 31, none
an output type.

www and ahra read the same before and after #yqz2era, and
`structure/react-component-require-properties-type-suffix` has no finding in any of the three either
way, since no output type there is named `...Type` yet.

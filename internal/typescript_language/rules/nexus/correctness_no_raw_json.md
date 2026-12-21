# `nexus/correctness-no-raw-json`

|                        |                        |
| ---------------------- | ---------------------- |
| Plugin                 | cohere-native, `nexus` |
| Auto-fixable           | no                     |
| Needs type information | yes                    |
| Options                | none                   |

## What it checks

A use of `parse` or `stringify` off the global `JSON` outside nexus's JSON module,
`@nexus/source/serialization/Json`, the one place a program's JSON text is written and read, the way Node's file
system and `Buffer` are reached only through their own nexus modules. `JSON.parse` answers `any`, and that `any` flows
unchecked into every read downstream. `Json.deserialize(text, context, Schema)` answers an outcome whose value the
schema has checked, or `unknown` with no schema, and `Json.deserializeOrThrow` throws naming the input, so the text's
shape is checked where it enters. `JSON.stringify` written in one place means how a value becomes JSON text is decided
once, through `Json.serialize`. The doc comment on `CorrectnessNoRawJson` holds every form it reports.

## Which programs

A program is judged when its `paths` map one of nexus's JSON modules to a file in the program, so a project with no
nexus is never told to call what it doesn't have. Where a program has both, the serialization module is the
program's. The message names the calls that module has:

| The program's module has                                           | A parse is sent to                  | A stringify is sent to |
| ------------------------------------------------------------------ | ----------------------------------- | ---------------------- |
| `Json` with `serialize`, `deserialize`, `deserializeOrThrow`       | `deserializeOrThrow`, `deserialize` | `Json.serialize`       |
| `Json` with `encode`, `decode`, `decodeOrThrow` (today's nexus)    | `decodeOrThrow`, `decode`           | `Json.encode`          |
| `parseJson`, `parseJsonOrThrow` (the older structured-text module) | `parseJsonOrThrow`, `parseJson`     | the module             |
| none of these whole                                                | the module                          | the module             |

The older module, `@nexus/source/structured-text/json/Json`, has no plain write, so a stringify there names the module
alone: a raw write is still raw. Where a `Json` has both spellings, the newer is named. What the module has decides
only the message, never whether a file is judged.

## Why there is no fix

`Json.deserialize` doesn't mean the same as `JSON.parse`. It answers `unknown` or a schema's type rather than `any`, so
code that reads the result stops type-checking until it checks the shape. It answers an outcome rather than throwing,
`Json.deserializeOrThrow` throws an `Error` naming the input rather than a `SyntaxError`, and neither takes a reviver.
Which schema fits, and what to call the input, is the caller's judgment. A write moves with an import of `Json` the
file may not have, and whether the value has a schema to encode it first is the caller's judgment too.

## Which files

Every file is judged, tests and nexus's adapters among them, except the file of the program's module, the one place
JSON text is written and read through `JSON`. That file is known by the name the program's `paths` give it, never by
a folder's name, so a project's own `serialization/Json.ts`, or a copy of nexus the `paths` don't map, is judged like
any other. Where a program has both modules, the older module's file is judged too.

## In place of `no-restricted-properties`

`cohere:system-inc/structure` and `cohere:system-inc/base` restrict `JSON.parse` with this rule rather than a
`no-restricted-properties` entry, and turn that rule off. Such an entry compares names, so it reports a local `JSON`
of the program's own, misses `globalThis.JSON.parse`, and can't tell the module's own parse from any other, which
leaves the module needing a disable. This rule reads the symbol and declines the module by its path.

# `nexus/correctness-require-json-decode`

|                        |                        |
| ---------------------- | ---------------------- |
| Plugin                 | cohere-native, `nexus` |
| Auto-fixable           | no                     |
| Needs type information | yes                    |
| Options                | none                   |

## What it checks

A use of `parse` off the global `JSON`, sent to nexus's JSON module. `JSON.parse` answers `any`, and that `any`
flows unchecked into every read downstream. `decodeJson(text, context, isValue)` answers an outcome whose value a
guard has checked, or `unknown` with no guard, and `decodeJsonOrThrow` throws naming the input, so the text's shape is
checked where it enters. The doc comment on `CorrectnessRequireJsonDecode` holds every form it reports.

## Two modules

The rule knows both places nexus has kept its JSON calls, and names the calls of whichever the program has:

| Module                                    | Calls                             |
| ----------------------------------------- | --------------------------------- |
| `@nexus/source/serialization/Json`        | `decodeJson`, `decodeJsonOrThrow` |
| `@nexus/source/structured-text/json/Json` | `parseJson`, `parseJsonOrThrow`   |

A program has a module when its `paths` map the module's name to a file that exports both calls as values. Where a
program has both, the serialization module wins. A program with neither is not judged, so it is never sent to calls
its nexus doesn't have.

## Why there is no fix

Neither call means the same as `JSON.parse`. Each answers `unknown` or a guarded type rather than `any`, so code that
reads the result stops type-checking until it checks the shape. The first answers an outcome rather than throwing,
the second throws an `Error` naming the input rather than a `SyntaxError`, and neither takes a reviver. Which guard
fits, and what to call the input, is the caller's judgment.

## Which files

Every file is judged, tests and nexus's adapters among them, except the file of the module the program has, the one
place its JSON text enters through `JSON.parse` to be checked. Where a program has both modules, the older one's file
is judged like any other.

## In place of `no-restricted-properties`

`cohere:system-inc/structure` and `cohere:system-inc/base` restrict `JSON.parse` with this rule rather than a
`no-restricted-properties` entry, and turn that rule off. Such an entry compares names, so it reports a local `JSON`
of the program's own, misses `globalThis.JSON.parse`, and can't tell the module's own parse from any other, which
leaves the module needing a disable. This rule reads the symbol and declines the module by its path.

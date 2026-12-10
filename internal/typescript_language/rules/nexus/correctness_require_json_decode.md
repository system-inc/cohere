# `nexus/correctness-require-json-decode`

|                        |                        |
| ---------------------- | ---------------------- |
| Plugin                 | cohere-native, `nexus` |
| Auto-fixable           | no                     |
| Needs type information | yes                    |
| Options                | none                   |

## What it checks

A use of `parse` off the global `JSON`, sent to nexus's `@nexus/source/serialization/Json`. `JSON.parse` answers
`any`, and that `any` flows unchecked into every read downstream. `decodeJson(text, context, isValue)` answers an
outcome whose value a guard has checked, or `unknown` with no guard, and `decodeJsonOrThrow` throws naming the input,
so the text's shape is checked where it enters. The doc comment on `CorrectnessRequireJsonDecode` holds every form it
reports.

## Why there is no fix

Neither call means the same as `JSON.parse`. Each answers `unknown` or a guarded type rather than `any`, so code that
reads the result stops type-checking until it checks the shape. `decodeJson` answers an outcome rather than throwing,
`decodeJsonOrThrow` throws an `Error` naming the input rather than a `SyntaxError`, and neither takes a reviver.
Which guard fits, and what to call the input, is the caller's judgment.

## Which programs and files

Only a program whose `paths` map `@nexus/source/serialization/Json` to a file that exports `decodeJson` and
`decodeJsonOrThrow` as values, so a project on a nexus without that module is never sent to it. Every file is
judged, tests and nexus's adapters among them, except the module's own file, the one place all JSON text enters
through `JSON.parse` to be checked.

## In place of `no-restricted-properties`

`cohere:system-inc/structure` restricts `JSON.parse` with this rule rather than a `no-restricted-properties` entry.
That entry compares names, so it reports a local `JSON` of the program's own, misses `globalThis.JSON.parse`, and
can't tell the module's own parse from any other, which leaves the module needing a disable. This rule reads the
symbol and declines the module by its path. `cohere:system-inc/base` turns on both, since a nexus that keeps its JSON
calls elsewhere leaves this rule silent.

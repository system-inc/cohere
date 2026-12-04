# `@typescript-eslint/consistent-indexed-object-style`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Violations in ahra     | **43**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Require or disallow the `Record` type

## Where cohere is deliberately quieter than ESLint

An index-signature interface that merges with a TypeScript library declaration is neither reported
nor repaired. Written at a script's top level or inside `declare global`, this adds an index
signature to lib's own `ImportMeta`:

```ts
interface ImportMeta {
    [key: string]: unknown;
}
```

A type alias cannot share a name with an interface, so ESLint's repair, `type ImportMeta =
Record<string, unknown>;`, turns a program that compiles into TS2300. Lib cannot be rewritten to
match, so the finding could never be fixed honestly, and zero false positives wins over parity with
ESLint here.

Whether an interface merges is the checker's answer, never a list of names: its merged symbol has a
declaration in one of the program's default library files (`rule.MergesWithDefaultLibrary`). A
module's own `interface ImportMeta`, which merges with nothing, and a global interface of a name no
lib declares still report. The rule adds `ReadsCompilerOptions | ReadsDefaultLibrary` for this check.

Fixtures: `TestConsistentIndexedObjectStyleLeavesAnInterfaceMergingWithTheLibraryAlone` in
`consistent_indexed_object_style_test.go`, which type-checks each row's source and the alias it would
take.

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

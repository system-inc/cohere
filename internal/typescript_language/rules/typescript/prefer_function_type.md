# `@typescript-eslint/prefer-function-type`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Violations in ahra     | **3**                |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Enforce using function types instead of interfaces with call signatures

## Where cohere is deliberately quieter than ESLint

An interface that merges with a library's declaration, TypeScript's own or an installed package's, is
neither reported nor repaired. Written at a script's top level or inside `declare global`, this adds a construct signature to lib's
own `MapConstructor`:

```ts
interface MapConstructor {
    new <K, V>(): Map<K, V>;
}
```

A type alias cannot share a name with an interface, so ESLint's repair, `type MapConstructor = new
<K, V>() => Map<K, V>;`, turns a program that compiles into TS2300 against every lib file declaring
the name. Lib cannot be rewritten to match, so the finding could never be fixed honestly, and zero
false positives wins over parity with ESLint here. An installed package's global interface, like one
@types/node declares in its `NodeJS` namespace and a program merges into inside `declare global`, is
no more ours to rewrite, and is left alone the same way.

Whether an interface merges is the checker's answer, never a list of names: its merged symbol has a
declaration in one of the program's default library files, or in a file the compiler found by
searching node_modules (`rule.MergesWithLibrary`). A module's own `interface MapConstructor`, which
merges with nothing, and a global interface of a name no library declares still report. The rule
declares `NeedsTypeChecker` and `ReadsCompilerOptions | ReadsDefaultLibrary | ReadsModuleResolution`
for this check alone.

Fixtures: `TestPreferFunctionTypeLeavesAnInterfaceMergingWithTheLibraryAlone` in
`prefer_function_type_test.go`, which type-checks each row's source and the alias it would take.

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

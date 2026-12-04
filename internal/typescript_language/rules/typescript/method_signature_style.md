# `@typescript-eslint/method-signature-style`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Violations in ahra     | **39**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Enforce using a particular method signature syntax

## Where cohere is deliberately quieter than ESLint

A member of an interface that merges with a TypeScript library declaration is neither reported nor
repaired. Written at a script's top level or inside `declare global`, this adds an overload to lib's
own `ArrayConstructor`:

```ts
interface ArrayConstructor {
    isArray(arg: unknown): arg is readonly unknown[];
}
```

The property spelling cannot sit beside lib's method of the same name, so ESLint's repair turns a
program that compiles into one that does not (TS2717 from stock tsc, TS2300 from cohere's checker,
which merges in the other order). Under `method`, turning lib's function property into a method
beside it is TS2300. Lib cannot be rewritten to match, so the finding could never be fixed honestly,
and zero false positives wins over parity with ESLint here.

Whether an interface merges is the checker's answer, never a list of names: its merged symbol has a
declaration in one of the program's default library files (`rule.MergesWithDefaultLibrary`). A
module's own `interface ArrayConstructor`, which merges with nothing, and a global interface of a name
no lib declares still report. The rule declares `NeedsTypeChecker` and
`ReadsCompilerOptions | ReadsDefaultLibrary` for this check alone.

Fixtures: `TestMethodSignatureStyleLeavesAnInterfaceMergingWithTheLibraryAlone` in
`method_signature_style_test.go`, which type-checks each row's source and the rewrite it would take.

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

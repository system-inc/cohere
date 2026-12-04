# `@typescript-eslint/consistent-type-definitions`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **No**               |
| Violations in ahra     | **872**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Enforce type definitions to consistently use either `interface` or `type`

## Where cohere is deliberately quieter than ESLint

Under `type`, an interface that merges with a library's declaration, TypeScript's own or an installed
package's, is neither reported nor repaired. Written at a script's top level or inside `declare global`, this adds an overload to lib's
own `ArrayConstructor`:

```ts
interface ArrayConstructor {
    isArray(arg: unknown): arg is readonly unknown[];
}
```

A type alias cannot share a name with an interface, so ESLint's repair turns a program that compiles
into TS2300, and inside `declare global`, where ESLint reports without a repair, the alias a reader
would write fails the same way. Lib cannot be rewritten to match, so the finding could never be fixed
honestly, and zero false positives wins over parity with ESLint here. An installed package's global
interface is no more ours to rewrite: `interface Process` inside `declare global { namespace NodeJS {
... } }` merges with @types/node's `NodeJS.Process`, and is left alone the same way.

Whether an interface merges is the checker's answer, never a list of names: its merged symbol has a
declaration in one of the program's default library files, or in a file the compiler found by
searching node_modules (`rule.MergesWithLibrary`). A module's own `interface ArrayConstructor`, which
merges with nothing, and a global interface of a name no library declares still report. The rule
declares `NeedsTypeChecker` and `ReadsCompilerOptions | ReadsDefaultLibrary | ReadsModuleResolution`
for this check alone.

Fixtures: `TestConsistentTypeDefinitionsLeavesAnInterfaceMergingWithTheLibraryAlone` in
`consistent_type_definitions_test.go`, which type-checks each row's source and the alias it would take.

## Why this recommendation

Stylistic with a cleanup cost that is not obviously worth the convention it buys.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

## Status: ported 2026-09-06, registered and NOT enabled

The audit's 872 and the port's 872 agree exactly, across 42 files including three generated ones that
carry 485, 232 and 103 findings apiece. The dense files matter: a count drawn only from sparse files
can agree by accident, and these leave a gap room to show.

Registered so it compiles in and appears in `cohere --rules`; deliberately not enabled, because
enabling it means accepting 872 findings' worth of cleanup, and that is a decision about this
codebase rather than a porting step. The audit's **No** above is a judgment about that cleanup cost
and it is untouched; what has changed is only that the rule now exists to be turned on.

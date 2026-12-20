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

An index-signature interface that merges with a library's declaration, TypeScript's own or an
installed package's, is neither reported nor repaired. Written at a script's top level or inside `declare global`, this adds an index
signature to lib's own `ImportMeta`:

```ts
interface ImportMeta {
    [key: string]: unknown;
}
```

A type alias cannot share a name with an interface, so ESLint's repair, `type ImportMeta =
Record<string, unknown>;`, turns a program that compiles into TS2300. Lib cannot be rewritten to
match, so the finding could never be fixed honestly, and zero false positives wins over parity with
ESLint here. An installed package's global interface, like one @types/node declares in its `NodeJS`
namespace and a program merges into inside `declare global`, is no more ours to rewrite, and is left
alone the same way.

Whether an interface merges is the checker's answer, never a list of names: its merged symbol has a
declaration in one of the program's default library files, or in a file the compiler found by
searching node_modules (`rule.MergesWithLibrary`). A module's own `interface ImportMeta`, which merges
with nothing, and a global interface of a name no library declares still report. The rule adds
`ReadsCompilerOptions | ReadsDefaultLibrary | ReadsModuleResolution` for this check.

Fixtures: `TestConsistentIndexedObjectStyleLeavesAnInterfaceMergingWithTheLibraryAlone` in
`consistent_indexed_object_style_test.go`, which type-checks each row's source and the alias it would
take.

An Adamic phantom brand's mapped type is neither reported nor repaired. Nexus marks a checked value
with one written for a whole union of keys:

```ts
export type ValidatedType<Base, Validation extends SchemaValidationIdentifierType> = Base & {
    readonly [Key in Validation]: undefined;
};
```

`adamic/no-unchecked-cast` admits a cast minting that brand only when its members were made by the
alias's own mapped type, and lib's `Record` makes its own, so ESLint's repair,
`Readonly<Record<Validation, undefined>>`, is no brand and refuses every mint. The two rules would
undo each other. The mapped type left alone is exactly the one the brand rule reads as a brand, asked
of the same shared predicate (`phantom_brand.MappedAlias`) so the two can't drift: held by a type
alias, alone or through `&` and parentheses, every value written `undefined`, written `readonly`, not
optional, no `as` clause. One with a `?`, another value, no `readonly`, or no alias holding it is no
brand, and still reports and repairs as ESLint's does.

Fixtures: `TestConsistentIndexedObjectStyleLeavesAPhantomBrandAlone` in the same test file.

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

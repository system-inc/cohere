# `@typescript-eslint/array-type`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Require consistently using either `T[]` or `Array<T>` for arrays

## Why this recommendation

Not a conflict with our style: our code writes `readonly T[]` far more often than `ReadonlyArray<>`, so the rule's default matches existing practice and is fully autofixable.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **No** to **Maybe**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

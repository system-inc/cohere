# `@typescript-eslint/no-invalid-void-type`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **No**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | no                   |

## What it checks

Disallow `void` type outside of generic or return types

## Why this recommendation

Every sampled site is a hook called as `useWrite<void, {...}>`, matching the hook's own declared signature `useWrite<TData, TVariables = void>`, so the rule fights a library's intended API shape.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Strong Yes** to **No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

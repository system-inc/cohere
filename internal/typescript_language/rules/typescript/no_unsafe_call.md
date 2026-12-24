# `@typescript-eslint/no-unsafe-call`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow calling a value with type `any`

## Why this recommendation

Every sampled site is Buffer.from(...) poisoned by @cloudflare/workers-types declaring `Buffer: any` (index.d.ts:348) alongside @types/node in tsconfig `types`, so this is one type-resolution config fix rather than hundreds of real defects.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Yes** to **Maybe**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

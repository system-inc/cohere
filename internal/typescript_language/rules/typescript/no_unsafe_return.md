# `@typescript-eslint/no-unsafe-return`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow returning a value with type `any` from a function

## Why this recommendation

Most sampled sites are the same @cloudflare/workers-types `Buffer: any` artifact; the genuine signal is the functions that return what JSON.parse answered, a smaller real cleanup than the count suggests.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Strong Yes** to **Yes**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

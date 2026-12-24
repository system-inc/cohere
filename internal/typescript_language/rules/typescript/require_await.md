# `@typescript-eslint/require-await`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **No**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow async functions which do not return promises and have no `await` expression

## Why this recommendation

Every sample is `export async function generateMetadata(): Promise<Metadata>`, a Next.js framework signature that route files write whether or not they await.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Yes** to **No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

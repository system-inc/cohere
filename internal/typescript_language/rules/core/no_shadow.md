# `no-shadow`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **No**        |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Disallow variable declarations from shadowing variables declared in the outer scope

## Why this recommendation

@typescript-eslint/no-shadow is already recommended and reports the same sites, and the base rule mis-handles TypeScript type and enum declaration merging, so enabling both double-reports every site.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Yes** to **No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

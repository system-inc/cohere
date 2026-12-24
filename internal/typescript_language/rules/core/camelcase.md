# `camelcase`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Strong No** |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Enforce camelcase naming convention

## Why this recommendation

Beyond overlapping our own naming rules, the violations are snake_case GraphQL and REST wire keys such as `created_at`, which must match the upstream API spelling per the Module-Scope Constants convention on values that cross a boundary.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **No** to **Strong No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

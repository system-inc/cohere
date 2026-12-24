# `@typescript-eslint/no-unsafe-enum-comparison`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Strong No**        |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow comparing an enum value with a non-enum value

## Why this recommendation

Our code declares no `enum`, and every sampled violation compares TSESTree AST_NODE_TYPES string unions in a lint rule, so its hundreds of hits on a large project are false positives.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Maybe** to **Strong No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

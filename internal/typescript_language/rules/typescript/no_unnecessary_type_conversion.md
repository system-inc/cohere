# `@typescript-eslint/no-unnecessary-type-conversion`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **No**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow conversion idioms when they do not change the type or value of the expression

## Why this recommendation

Stylistic with a cleanup cost that is not obviously worth the convention it buys.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

# `no-console`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Strong No** |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Disallow the use of `console`

## Why this recommendation

Formatting, which Prettier already decides. Turning it on creates a second authority that can disagree.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

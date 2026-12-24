# `radix`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Yes**       |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Enforce the use of the radix argument when using `parseInt()`

## Why this recommendation

Catches a defect rather than a preference. The cleanup is real but bounded.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

# `@typescript-eslint/no-unnecessary-condition`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow conditionals where the type is always truthy or always falsy

## Why this recommendation

Catches a defect rather than a preference, but the volume means it needs a plan rather than a switch.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

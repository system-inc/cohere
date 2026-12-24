# `sort-imports`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **No**        |
| Plugin                 | `eslint core` |
| Auto-fixable           | yes           |
| Needs type information | no            |

## What it checks

Enforce sorted `import` declarations within modules

## Why this recommendation

Overlaps a rule of our own, so it would report the same defect under a second name.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

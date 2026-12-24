# `react/jsx-no-literals`

|                        |                       |
| ---------------------- | --------------------- |
| **Recommendation**     | **No**                |
| Plugin                 | `eslint-plugin-react` |
| Auto-fixable           | no                    |
| Needs type information | no                    |

## What it checks

Disallow usage of string literals in JSX

## Why this recommendation

Overlaps a rule of our own, so it would report the same defect under a second name.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

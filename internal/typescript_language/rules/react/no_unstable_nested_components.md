# `react/no-unstable-nested-components`

|                        |                       |
| ---------------------- | --------------------- |
| **Recommendation**     | **Yes**               |
| Plugin                 | `eslint-plugin-react` |
| Auto-fixable           | no                    |
| Needs type information | no                    |

## What it checks

Disallow creating unstable components inside components

## Why this recommendation

Components defined during render remount their whole subtree and lose state every render, which is a real bug, and its findings include concrete cases of it.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Maybe** to **Yes**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

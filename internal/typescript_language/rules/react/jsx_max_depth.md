# `react/jsx-max-depth`

|                        |                       |
| ---------------------- | --------------------- |
| **Recommendation**     | **No**                |
| Plugin                 | `eslint-plugin-react` |
| Auto-fixable           | no                    |
| Needs type information | no                    |

## What it checks

Enforce JSX maximum depth

## Why this recommendation

It is an arbitrary structural-complexity cap, not formatting, so Prettier is not the reason to decline; the real reason is that over a thousand hits mean the code has settled on deeper JSX trees.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Strong No** to **No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

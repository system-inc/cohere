# `@typescript-eslint/no-use-before-define`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **No**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | no                   |

## What it checks

Disallow the use of variables before they are defined

## Why this recommendation

The sampled sites are helper components defined below the primary component, which was the layout our own rules prescribed when this was audited, and function/component declarations are hoisted. Since 2026-10-01 `react/no-multi-comp` is strict and those helpers move to files of their own.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Maybe** to **No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

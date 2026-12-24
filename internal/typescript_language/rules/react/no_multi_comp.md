# `react/no-multi-comp`

|                        |                       |
| ---------------------- | --------------------- |
| **Recommendation**     | **Maybe**             |
| Plugin                 | `eslint-plugin-react` |
| Auto-fixable           | no                    |
| Needs type information | no                    |

## What it checks

Disallow multiple component definition per file

A test, a scenes file and any file in a `tests` folder are left alone: a web browser test's scenes file holds one component per scene by design.

## Why this recommendation

The codebase is actively moving toward one component per file per the recent 'each file holds one component' commits.

This rule is strict and stays on: one component per file, whatever the component's size. `structure/consistency-require-matching-file-name` is the other half of the same promise: once a file holds one component, the file is named for it.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **No** to **Maybe**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

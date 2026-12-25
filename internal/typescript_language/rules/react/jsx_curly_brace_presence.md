# `react/jsx-curly-brace-presence`

|                        |                       |
| ---------------------- | --------------------- |
| **Recommendation**     | **Maybe**             |
| Plugin                 | `eslint-plugin-react` |
| Auto-fixable           | yes                   |
| Needs type information | no                    |

## What it checks

Disallow unnecessary JSX expressions when literals alone are sufficient or enforce JSX expressions on literals in JSX children or attributes

## Why this recommendation

Prettier does not add or strip JSX curly braces around string literals, so there is no competing authority, and with few sites, all of them auto-fixable, it is a cheap consistency win.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Strong No** to **Maybe**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

## Where cohere differs from upstream

Braces stay around a string or a template that would read as a comment without them, such as `{'// words'}`. Bare,
those words are what `react/jsx-no-comment-textnodes` reports, and the braces are how
you show them on purpose. The original keeps the braces only around a string that holds `/*`. A web address, such as
`{'https://example.com'}`, doesn't read as a comment, so its braces still go, and so do those of an attribute.

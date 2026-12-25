# `@typescript-eslint/prefer-enum-initializers`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | no                   |

## What it checks

Require each enum member value to be explicitly initialized

## Where cohere differs from upstream

One suggestion gives a member its own name as its value. Upstream puts quotes around any name, so for a quoted one, `enum Size { 'extra-large' }`, it offers `'extra-large' = ''extra-large''`, which doesn't parse. cohere offers `'extra-large' = 'extra-large'`. Which members are reported, and the suggestions for a plain name, are the same.

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

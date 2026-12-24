# `@typescript-eslint/prefer-regexp-exec`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **No**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | yes                  |

## What it checks

Enforce `RegExp#exec` over `String#match` if no global flag is provided

## Why this recommendation

Stylistic with a cleanup cost that is not obviously worth the convention it buys.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

## Status: on in our sets, at `error`

Driving the installed 8.67.0 rule over a large project's files agrees with cohere on every position.

Getting there took a correction worth recording, because the corpus could not see it. A first draft
resolved a bound identifier and then asked "could this construction carry a `g`", which agreed with
all 37 corpus rows and over-reported a handful of real sites, every one
`const r = new RegExp(templateWithSubstitution)`. Upstream instead evaluates the reference and
requires a real value back, so a construction from a runtime pattern is unreportable while the same
construction written inline is reportable. A second correction followed the same way: the fold
requires the binding to be written exactly once, not to be declared `const`.

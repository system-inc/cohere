# `@typescript-eslint/no-inferrable-types`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **No**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Disallow explicit type declarations for variables or parameters initialized to a number, string, or boolean

## Why this recommendation

Stylistic with a cleanup cost that is not obviously worth the convention it buys.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

## Status: on in our sets, at `error`

Driving the installed 8.67.0 rule over a large project's files with `noInlineConfig` agrees with
cohere on every finding, position for position, columns included. A count taken through ESLint with
inline `eslint-disable` comments active comes out lower: cohere applies suppression outside the
rule, so a rule fixture and a rule dry-run both see the pre-suppression verdict.

# `@typescript-eslint/ban-tslint-comment`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | no                   |

## What it checks

Disallow `// tslint:<rule-flag>` comments

## Why this recommendation

Stylistic, but the tree already satisfies it, so enabling costs nothing and prevents drift.

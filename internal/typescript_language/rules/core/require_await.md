# `require-await`

|                        |                                                                 |
| ---------------------- | --------------------------------------------------------------- |
| **Recommendation**     | **Yes, enabled**                                                |
| Plugin                 | `eslint core`                                                   |
| Auto-fixable           | no (a suggestion, never a fix)                                  |
| Needs type information | no upstream; cohere asks the checker for the contract exemption |

## What it checks

Disallow async functions which have no `await` expression

## Why this recommendation

Catches a defect rather than a preference. The classic catch is `items.map(async (item) => transform(item))`,
which hands back an array of promises where values were wanted.

Next.js route files that write `export async function generateMetadata(): Promise<Metadata>` without
awaiting were once most of its findings, hundreds on a large project. A route file may write
`generateMetadata` without `async`, and one that awaits reports nothing here.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

# `no-promise-executor-return`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Yes**       |
| Violations in ahra     | **61**        |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Disallow returning values from Promise executor functions

## Deliberate divergence: a short body that forgets nothing

```ts
new Promise((resolve) => setTimeout(resolve, 1000)); // quiet
new Promise((resolve) => setTimeout(() => resolve, 1000)); // reported: it never finishes
```

ESLint reports both. What the rule is for is a promise that waits forever, since nobody called `resolve`. In the first
line `resolve` is handed to the timer, and the timer's id is of no interest to anyone (#f3b03hs).

A short body is quiet where it calls `resolve`, hands it on as an argument or to a component, or keeps it in a variable,
an object or a list. `resolve.bind(undefined, value)` counts as `resolve`. Naming it isn't enough, as in the second
line. `return resolve(value)` and `return reject(error)` are quiet too, as the early way out of a longer function.

A timeout that only rejects is quiet where the first parameter begins with an underscore, which says it's left out on
purpose: `new Promise((_, reject) => setTimeout(() => { reject(new Error('late')); }, 1000))`.

**What is still reported**

- A body that never hands `resolve` on, `(resolve) => read()`, and one that hands on `reject` alone.
- A promise, `(resolve) => load().then(resolve)`. If `load` fails, this promise never finishes.
- Any other value written out with `return`.

**Known limit.** Where `resolve` is handed on to something that never calls it, nothing is reported.

## Why this recommendation

Catches a defect rather than a preference. The cleanup is real but bounded.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, which is what makes the count in the table above the real cost.

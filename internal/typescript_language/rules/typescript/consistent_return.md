# `@typescript-eslint/consistent-return`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Require `return` statements to either always or never specify values

## Why this recommendation

Catches a defect rather than a preference. The cleanup is real but bounded.

## Status: registered, and off in our sets

Both this rule and the bare `consistent-return` are `off`: `nexus/correctness-no-implicit-return`
catches the function that falls off its end, and `nexus/consistency-require-matching-return-type`
holds each return to its type. The two rules here are not interchangeable. Driving upstream's
extension and upstream's core over the extension's own 30-case corpus on the installed 8.67.0 /
10.8.1 builds:

    total 30   identical 17   divergent 13

Every one of the thirteen is the extension going silent where the core reports, and every one needs
the type checker. Twelve are the `void` / `Promise<void>` suppression and one is a `return` of a
value typed exactly `undefined`.

On a large project the extension suppresses about one in fourteen of the bare rule's findings. It
also reports a few the bare rule does not, and that is correct upstream behaviour rather than a
defect: suppressing a function's first bare return lets a later value-carrying return set the
expectation instead, which moves the finding from the return to the function head. Both verdicts
were confirmed against the installed builds and the shape is pinned by a fixture.

So a project that wants one of them turns on that one alone. With both on, it reports the thirteen
the extension exists to suppress.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

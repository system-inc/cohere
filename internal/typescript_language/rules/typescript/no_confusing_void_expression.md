# `@typescript-eslint/no-confusing-void-expression`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | yes                  |

## What it checks

Require expressions of type void to appear in statement position

## Where cohere is deliberately quieter than ESLint

Upstream asks whether an expression's type has `TypeFlags.VoidLike`, which is void OR undefined, so an
honestly `undefined` value in a non-statement position reports as if it were nothing. cohere asks for
`TypeFlags.Void` alone. `void` says there is no result and nothing should look at it; `undefined` is a
value somebody returned on purpose, and the rule's name and every message are about void. The
fixers' `canFix` guards keep VoidLike, since they are upstream's rewrite-safety test and run only
after a report.

Upstream's corpus writes no undefined-typed expression, so none of its 110 imported cases moves. The
shapes that go silent: the result of a call whose type parameter infers to `never`, so the call
types as `undefined` (`const result = pickRandom([])`), and an `await` of a `Promise<undefined>`. An
`await` of a `Promise<void>` is a real void and still reports.

Fixtures: `TestNoConfusingVoidExpressionJudgesVoidNotUndefined` in
`no_confusing_void_expression_test.go`, six silent rows (both shapes, and an undefined call in
statement, assigned, arrow and return position) and four reporting controls with a real `void`.
Nexus's ESLint plugin wraps this rule to ask the same question, dropping a report whose constrained
type carries no Void flag, so the linters agree (#cn8sthd).

## Why this recommendation

Catches a defect rather than a preference. The cleanup is real but bounded.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

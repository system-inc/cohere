# `@typescript-eslint/no-confusing-void-expression`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Violations in ahra     | **226**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | yes                  |
| Needs type information | yes                  |

## What it checks

Require expressions of type void to appear in statement position

## Deliberate divergence: an arrow whose value nobody reads

```ts
names.forEach((name) => log(name)); // quiet
names.filter((name) => log(name)); // reported: it always gives an empty list
```

Upstream reports both. Where the type says nobody reads what a callback gives back, `() => log(name)` can't mislead
anyone, and braces only make it longer (#f3b03hs). So an arrow is quiet where the place it's written in declares `void`:
a parameter, a property, a variable, a JSX attribute. The browser's `setTimeout` and `setInterval` count too, though
their types only say `Function`. `return resolve(value)`, the early way out of the function a `new Promise` runs, is
quiet as well.

Neither of upstream's options does this. `ignoreArrowShorthand` spares the `filter` above.
`ignoreVoidReturningFunctions` asks what type the checker works out, and for `map` and `.catch` it works out `void` from
the arrow itself.

**What is still reported**

- An arrow whose value is read: `map`, `filter`, `some`, and a `then` or `catch`, which hands it down the chain.
- A place whose type is `any` or `unknown`. That is right for `JSON.parse`'s callback, and says too much of
  `socket.onopen = () => setOpen(true)`.
- An arrow with no type around it, `const toggle = () => setOpen(true)`.
- `window.setTimeout(...)`: only the timers by their bare names are known.

## Where cohere is deliberately quieter than ESLint

Upstream asks whether an expression's type has `TypeFlags.VoidLike`, which is void OR undefined, so an
honestly `undefined` value in a non-statement position reports as if it were nothing. cohere asks for
`TypeFlags.Void` alone. `void` says there is no result and nothing should look at it; `undefined` is a
value somebody returned on purpose, and the rule's name and every message are about void. The
fixers' `canFix` guards keep VoidLike, since they are upstream's rewrite-safety test and run only
after a report.

Upstream's corpus writes no undefined-typed expression, so none of its 110 imported cases moves. The
real sites that went silent: `libraries/structure/libraries/nexus/source/security/random/Random.test.ts:6`
(`const result = arrayGetRandom([])`, `T` infers to `never`, the call types as `undefined`) and
`libraries/structure/libraries/nexus/source/coordination/TrackedPromise.test.ts:132` (`await` of a
`Promise<undefined>`). 21 findings before, 19 after. `RandomSleep.test.ts:250`, an `await` of a
`Promise<void>`, is a real void and still reports.

Fixtures: `TestNoConfusingVoidExpressionJudgesVoidNotUndefined` in
`no_confusing_void_expression_test.go`, six silent rows (both real sites, and an undefined call in
statement, assigned, arrow and return position) and four reporting controls with a real `void`. It
replaced `TestNoConfusingVoidExpressionCoversUndefinedReturns`, which pinned upstream's breadth.
ESLint asks the same question through Nexus's `NexusTypeScriptEsLintPlugin`, whose wrapper drops a
report whose constrained type carries no Void flag (Nexus 4e3395d), so the linters agree on both sites
(#cn8sthd).

## Why this recommendation

Catches a defect rather than a preference. The cleanup is real but bounded.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

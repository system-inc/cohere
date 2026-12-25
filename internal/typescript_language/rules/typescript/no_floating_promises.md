# `@typescript-eslint/no-floating-promises`

|                        |                      |
| ---------------------- | -------------------- |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Require Promise-like statements to be handled appropriately

## Deliberate divergence: a test that Node waits for

```ts
import { describe, it, test } from 'node:test';

test('a price', async () => { ... }); // quiet
describe('a cart', () => {
    it('adds up', async () => { ... }); // quiet
});
```

`test`, `it`, `describe` and `suite` of `node:test` give back a promise, and at the top of a file or in the body of a
`describe` or a `suite` nobody has to wait for it. Node's runner does, and reports a failure. They are known by where
they are imported from, whatever they are called there.

A test inside another test is still reported, `context.test(...)` as well as an imported one: Node 22 and before cancel
it when the test around it ends. So is one in a function that's called from somewhere else (#qfr228d).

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
`describe` or a `suite` nobody has to wait for it. Node's runner does, and reports a failure. So it does for the `skip`,
`only` and `todo` of each. They are known by where they are imported from, whatever they are called there.

The lines below such a test still run before it's done. In `test('reads', ...); database.close();` the database closes
first, and the test fails. Node reports that failure, so somebody hears of it, and the rule is quiet. Close it in
`after(...)`, which waits for the tests.

A test inside another test is still reported, `context.test(...)` as well as an imported one: Node 22 and before cancel
it when the test around it ends. So is one in a function that's called from somewhere else (#qfr228d).

And so is every test of a file that calls Node's own `process.exit()` or `process.abort()` anywhere, hands one to a call,
as `setTimeout(process.exit, 100)` does, or imports it by itself. The process may end with 0 before a test is done, and
nothing says that it never was. `process.exitCode = 1` ends nothing, so it changes nothing here.

Some ways to end the process aren't seen, and the tests of such a file are quiet: a call of `exit` in another file,
`process['exit']()`, `(process.exit)()`, and one kept under a name first, by `const { exit } = process` or
`const leave = process.exit`.

## Deliberate divergence: the words for a call that catches everything itself

```ts
async function pay(): Promise<void> {
    try {
        await send();
    } catch (error) {
        show(error);
    }
}

function closeShop() {
    pay(); // reported
    lock.release();
}
```

Upstream says "Promises must be awaited, end with a call to .catch, end with a call to .then with a rejection handler or
be explicitly marked as ignored with the `void` operator." `pay` hears of every failure itself, so a `.catch` would
hear nothing, and no word of that says what can still go wrong here: `lock.release()` runs before the money is sent. So
the finding asks about that:

> Nothing waits for `pay()`. What if the lines below run first, if it's called again before it's done, or if the page or
> the process is gone by then? If all of that is fine, write `void pay();` to say so. If not, mend that first: a line
> that depends on it belongs in `pay`, after the work.

**Good code is reported here too.** Often nothing below depends on the work, and then the line is fine. The rule can't
tell: a line that needed the work done looks just like one that didn't. One word settles it. `void pay();` says that
somebody thought of it, and no rule of ours reports it.

Six readers were each given the same forty programs, half of them with a real loss. With upstream's words, two of them
called 19 of the 20 good programs a waste of their time. With earlier versions of these words, four called 0, 0, 4 and 0
of them that. All six found every loss, whatever the words, so this shows how the words are taken, and not that people
find more with them.

**When it speaks this way**

- The function called is seen to catch every failure, and has no answer to give. This is judged as
  [`no-misused-promises`](no_misused_promises.md) judges a function that is handed over. One from another file, a prop or
  a method can't be seen, so it gets upstream's words, and so does one whose `.catch` is empty.
- The call is the whole line. `pay().then(show)` and `ready && pay()` get upstream's words.
- `void` is taken for an answer. With `ignoreVoid: false` it isn't, so upstream's words stay.

`await pay();` is offered first where it can be written, in an `async` function and at the top of a module.

# `@typescript-eslint/no-floating-promises`

|                        |                      |
| ---------------------- | -------------------- |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Require Promise-like statements to be handled appropriately

## Deliberate divergence: a call nobody could wait for, that loses nothing

```ts
async function refresh(): Promise<void> {
    try {
        show(await load());
    } catch (error) {
        show(error);
    }
}

useEffect(() => {
    refresh(); // quiet
}, []);
```

Upstream reports `refresh();` and asks for an `await`, a `.catch` or a `void`. An effect can't be `async`, so `await`
can't be written there. `refresh` catches every failure itself, so a `.catch` would hear nothing. What's left is `void`,
which only quiets the rule. So here the line is quiet (#qfr228d), where all three of these are seen:

1. **Nothing gets out of the function called, and it has no answer to give.** This is judged as
   [`no-misused-promises`](no_misused_promises.md) judges a function that is handed over: its work sits in one `try` with
   a `catch`, or ends in a `.catch` that does something. One from another file, a prop or a method can't be seen, so it's
   reported.
2. **`await` can't be written there.** In an `async` function, and at the top of a module, it can.
3. **A library calls the function around the line, and takes nothing back from it:** the setup of an effect, a handler
   on an element, a timer, a listener. It has to be written where it's handed over.

**What is still reported**

- A line in a function with a name, a method, a constructor, or a function handed to one of yours. Your own code calls
  those, and may need the work done before it goes on.
- A line in `new Promise((resolve) => { ... })`, in `forEach`, and in what `some`, `sort` or `map` is given. They run at
  once, and the code after them goes on too early.
- A line where the library takes a promise too, as `() => void | Promise<void>` says. There the function can be `async`
  and the line can be awaited.
- `refresh().then(draw)`, since `draw` may fail, and `ready && refresh()`. Only a call by itself is looked at, so write
  the last as `if (ready) refresh();`, which is quiet.
- `refresh(load())`, where the promise `load` gives isn't seen to be caught.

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
it when the test around it ends. So is one in a function that's called from somewhere else.

**Known limits**

The rule is about a failure or an answer that nobody hears of. Two things can still go wrong on a line it leaves alone,
both because of the order things happen in, and neither `await`, `.catch` nor `void` would mend them:

- **An older answer lands after a newer one.** An effect loads the name for `id`, `id` changes, and the first answer
  arrives last. Keep a flag in the effect that its cleanup sets, and look at it before showing the answer.
- **The cleanup runs before there is anything to clean up.** `stop = watch(...)` runs after an `await`, and the
  component is gone by then, so nothing ever calls `stop`. The same flag helps: look at it after the `await`, and stop
  at once.

Where what is opened is itself a promise that nobody waits for, `opened = open(name)`, the line is still reported.

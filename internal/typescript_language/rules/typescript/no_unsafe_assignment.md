# `@typescript-eslint/no-unsafe-assignment`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Violations in ahra     | **387**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow assigning a value with type `any` to variables and properties

## Deliberate divergence: a type written on the parameter of `.then`

```ts
const data: Person = await reply.json(); // reported, upstream too
reply.json().then((data: Person) => greet(data)); // reported here
```

`reply.json()` is a `Promise<any>`: nobody has checked what comes back. Both lines call it a `Person`, TypeScript
believes both, and the first wrong reply fails somewhere else. Upstream reports only the first (#99wss7f). Here they are
one rule, so turning it off turns both off.

**What to do.** Take the data as `unknown` and check it, with a schema's `parse` or a test of your own:

```ts
reply.json().then((data: unknown) => {
    if (!isPerson(data)) throw new Error('not a person');
    greet(data);
});
```

A list, `Promise<any[]>`, and a tuple, as `Promise.all([first.json(), second.json()])` gives, are reported where the
type written says more than `unknown` of what's in them. Take those as `unknown[]` and `[unknown, unknown]`.

Where the caller chooses the type, as in `get<Body>(path: string): Promise<Body>`, there is nothing here to check
against. Take the check from the caller, `decode: (value: unknown) => Body`, and end with `.then(decode)`. The page of
`@typescript-eslint/no-unsafe-return` shows it whole.

**Where it's quiet**

- The type written is `unknown`.
- It is `any`, which claims nothing. `const data: any = await reply.json()` is reported, as upstream has it, and
  `no-explicit-any` speaks of the `any` in both.
- It is `void` or `undefined`, as in `.then((_done: void) => close())`: nobody can use what they're given. On a `const`
  these are reported, as upstream has it.
- The promise already has a type, as `reply.text()` does.
- What `then` is called on is no `Promise`: a `then` of your own, or a bare `PromiseLike<any>`.
- The error a `catch` or a `then`'s second argument is given, which `use-unknown-in-catch-callback-variable` reads.

**Known limits.** A type written over an `any` is still believed in these places:

- A function given by name: `reply.json().then(show)`, where `show` takes a `Person`.
- A callback of anything but a promise: `rows.map((row: Order) => row.total)` over an `any[]`, a worker's message, a
  stream's chunk.
- An `any` inside a type written out: a `Promise<{ status: number; data: any }>` taken as
  `{ status: number; data: Person }`. Inside a generic it is seen, so an `Answer<any>` taken as an `Answer<Person>` is
  reported. Both are so of a `const` too.

## Why this recommendation

Catches a defect rather than a preference. The cleanup is real but bounded.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, which is what makes the count in the table above the real cost.

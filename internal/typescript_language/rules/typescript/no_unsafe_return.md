# `@typescript-eslint/no-unsafe-return`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow returning a value with type `any` from a function

## Deliberate divergence: a promise of unchecked data, without `async` too

```ts
function load(reply: Response): Promise<Person> {
    return reply.json(); // reported, as it is in an `async` function
}
```

`reply.json()` is a `Promise<any>`: nobody has checked what comes back. Upstream reports this return only in an
`async` function, and otherwise leaves the `any` to whoever awaits it. But they are told they have a `Person`, so no
rule speaks there, and the first wrong reply fails somewhere else. Cohere reports both, with the same words (#yc7pnyb).

**What to do.** Take the data as `unknown`, check it with a schema's `parse` or a test of your own, and return what the
check gives. A check of the `any` itself is reported at each member it reads.

```ts
function load(reply: Response): Promise<Person> {
    return reply.json().then((data: unknown) => parsePerson(data));
}
```

Or promise `unknown`, and let the caller check. Where `any[]` is what's promised, as a library may ask for, return the
checked list as `unknown[]`.

**A handler that loses the type.** The data may be checked, and lost again by a handler that returns `any`:

```ts
return get(url).then(toPeople).catch(this.handleError); // handleError(error: any): Promise<any>
```

The finding then names the handler. Declare what it returns, or `Promise<never>` if it always throws or rejects, and
the promise keeps its type. A handler called inside an arrow, `.catch((error) => this.handleError(error))`, isn't named,
and the same declaration mends it.

**A function that loads whatever type it's asked for,** `get<Body>(path: string): Promise<Body>`, has nothing to check
against, whatever `Body` is by default, and its message says so. Have it take the check:

```ts
function get<Body>(path: string, decode: (value: unknown) => Body): Promise<Body> {
    return fetch(path)
        .then((reply) => reply.json())
        .then(decode);
}
```

Where the type is the class's, the constructor is the place to take it:

```ts
class Resource<Item> {
    private readonly path: string;
    private readonly decode: (value: unknown) => Item;
    constructor(path: string, decode: (value: unknown) => Item) {
        this.path = path;
        this.decode = decode;
    }
    load(): Promise<Item> {
        return fetch(this.path)
            .then((reply) => reply.json())
            .then(this.decode);
    }
}
```

Where `Body` is only part of what's promised, `{ data: Body; next?: string }`, check the rest here and take a `decode`
for `Body` alone:

```ts
function getPage<Body>(path: string, decode: (value: unknown) => Body): Promise<{ data: Body; next?: string }> {
    return fetch(path)
        .then((reply) => reply.json())
        .then((answer: unknown) => {
            if (typeof answer !== 'object' || answer === null || !('data' in answer)) throw new Error('not a page');
            const next = 'next' in answer && typeof answer.next === 'string' ? answer.next : undefined;
            return { data: decode(answer.data), next };
        });
}
```

A shorter version checks `data` and believes the rest, so a `next` that is a number gets through.
`@typescript-eslint/no-unsafe-assignment` reports it at `answer`:

```ts
.then((answer: { data: unknown; next?: string }) => ({ data: decode(answer.data), next: answer.next }))
```

A guard, `(value: unknown) => value is Body`, or a schema with a `parse` is a check too.

**Running requests shared by key,** in one `Map<string, Promise<any>>` for everything: two callers who use one key for
different types get each other's answer. Make a map for each kind of result, where its type is known:

```ts
function onceFor<Result>() {
    const running = new Map<string, Promise<Result>>();
    return function (key: string, load: () => Promise<Result>): Promise<Result> {
        const known = running.get(key);
        if (known) return known;
        const loading = load().finally(() => running.delete(key));
        running.set(key, loading);
        return loading;
    };
}
```

Adding `async` or taking it away changes nothing.

**Where it's quiet**

- Nothing is promised: a function with no return type that is handed nowhere. Its caller gets the `any`, and hears
  about it there.
- `any` or `unknown` is promised.
- Nothing is what's promised, `Promise<void>`, as an event handler or a test often does with a promise it's done with.
  Nobody reads what it resolves to. An `async` function that returns one there is still reported, as upstream has it.
- Nobody reads what a callback gives back, since the type of its place says `() => void`. `(event) => event.data` is
  reported there by `strict-void-return` alone, which says that nobody wants the value, and here where that rule is off,
  only warns, or is told `allowReturnAny`. `(event) => (last = event.data)` is quiet, since the value is kept
  (#gz30c3q). Upstream reports both. A comment that turns `strict-void-return` off for the line leaves the line with no
  finding, since this rule reads the settings and not the comments.
- A callback in the returned chain is already reported for the same data, as `data.person` is in
  `return get(url).then((reply) => reply.json()).then((data) => data.person)`.
- The type is written on that callback's parameter: `return reply.json().then((person: Person) => person)`. Nobody has
  checked that it is one, and `@typescript-eslint/no-unsafe-assignment` reports it there.

## Deliberate divergence: a checked list, wherever `unknown[]` is wanted

```ts
async function load(reply: Response): Promise<unknown[]> {
    const data: unknown = await reply.json();
    if (!Array.isArray(data)) throw new Error('not a list');
    return data; // quiet
}
```

`Array.isArray` makes an `any[]` of an `unknown`. Returned as an `unknown[]` that's safe, since whoever gets the list has
to check what is in it. Upstream has this excuse as well, and only where the function's type says `unknown[]` and
nothing around it. Cohere asks TypeScript what is wanted where the value is returned (#emes4g6), so these are quiet too:

- an `async` function, whose promise resolves to the list, a generator that ends with it, and a getter;
- a list among other types, `unknown[] | null`;
- an arrow that says `: unknown[]` itself, whatever its place would take, as one handed to `then` does. The place gets
  what the arrow says;
- an object's method or property, where the object's type wants the list;
- an `any`, an `any[]` or a `Promise<any>` where the place wants `unknown`, or a promise of it.

Where `string[]` is wanted the same list is reported, since nobody has checked what is in it. So it is where the place
wants `unknown[]` of a function and whoever calls it still gets the `any[]` it returns:

```ts
const loaders = {
    rows: (text: string) => JSON.parse(text) as any[], // reported
} satisfies Record<string, (text: string) => unknown[]>;
loaders.rows(text).map((row: Row) => row.name.trim()); // nothing else speaks here
```

`satisfies` checks the table and leaves its type alone. The same goes for the right side of a `??` or a `||`,
`const load = given ?? (() => rows)`, and for a default in a pattern, `const { load = () => rows } = options`. Write
`: unknown[]` on the function, or the type on the variable, and callers get that.

## Deliberate divergence: a library that writes `any` as what it wants back

```ts
// The router's own declaration: get(path: string, handler: (context: any) => any): void
router.get('/count', (context) => context.count); // quiet
```

Nobody is told of a type here, and whoever writes the handler has no better one to give. Upstream reports it unless the
arrow says `: any`, which is worse code. Cohere is quiet where the declaration file of an installed package, or
TypeScript's own, says that it wants `any` back of the function, or a promise of `any` from an `async` one (#e48t363).
It doesn't matter how the function is handed over: by itself, in an object or a list, in a variable with the library's
type, or given back where that type is promised.

It's still reported where somebody could do better:

- the `any` is worked out from what the function gives, `rows.map((row) => row.name)`, since whoever uses the list gets
  it. So it is with a default, `handler: () => Result` where `Result` is `any` unless told;
- the project's own type wants the `any`. That goes for a `.d.ts` file of the project, and for a package it links into
  `node_modules`. Write the type there;
- the library has another overload that wants a type back. TypeScript passes over that one for a function that gives
  `any`. Write the type on the function, `(context): string => ...`, and it's taken;
- nobody wrote that `any` is wanted, and TypeScript worked it out from a library's function beside yours, as in
  `pick((context: any) => context.count, theirs)` or `const all = [theirs]; all.push(...)`. Write the type,
  `const all: Handler[]`, and it's quiet;
- the library takes any function and gives it back as it came, `memoize<T extends (...given: any[]) => any>(work: T): T`,
  as helpers for mocks and tables do too. Whoever calls it gets the `any` it returns;
- the function stands in a table under `satisfies`, which leaves it its own type. A type written on it reaches whoever
  calls it.

**What this lets go.** A library may want `any` back and hand the result on under a type of its own. Cohere doesn't say
then that the value was never checked:

```ts
// The library's own: interface Transformer { from: (value: any) => any }
// and column<T>(name: string, transformer?: Transformer): Column<T>
const price: Transformer = { from: (value) => value ?? 0 }; // quiet, and the database gives text
const postage = column<number>('postage', price);
```

Everybody who reads `postage` is told that it's a number. A check inside the function helps:

```ts
const price: Transformer = {
    from: (value: unknown) => {
        if (typeof value !== 'string') throw new Error('not a price');
        return Number(value);
    },
};
```

The same goes for a loader, `load: () => Promise<any>`, given an `async` function. Where the library writes
`load: () => Promise<Row>`, an unchecked value is reported.

## Known limits

- An arrow handed to `then` with no type of its own is reported for a checked list,
  `.then((data: unknown) => (Array.isArray(data) ? data : []))`, since `then` takes its type from the arrow and nobody has
  said `unknown`. Write `: unknown[]` on the arrow.
- A table that satisfies one type in a variable of another, `const loaders: Loaders = { ... } satisfies Others`, is
  reported even where `Loaders` says `unknown[]`. With the same type in both places it's quiet.
- An `any[]` returned as an `Iterable<unknown>` or an `object` is reported, as upstream has it.
- An `any` is reported where a library fills in the `any` of a type of its own, `on(handler: Handler<any>)` with
  `type Handler<Result> = () => Result`, though nobody could do better there. So is an `any[]` where it wants `any[]`.
- Where a library's function has overloads, an `any` returned by a function in an object or a list is reported, whatever
  the overloads want of it.

- A generator's `yield` isn't read: `function* read(): Generator<Person> { yield JSON.parse(text); }` passes, though
  `return JSON.parse(text)` in the same function is reported (#c9dp0bk).
- A function given by name isn't read as a function that returns `any`: `{ read: JSON.parse }` passes where `read` is
  to return a `Person`, and `{ read: (text) => JSON.parse(text) }` is reported (#99wss7f).
- Overloads are read together. Where one of them promises `unknown`, an `any` returned for the others passes. Where each
  promises a type, a returned `any` is reported even if the body itself says `unknown`, since callers are told what the
  overloads say.
- A chain kept in a `let` that is written again is not followed back to its callback, so where the callback is reported
  for the data, the return of the variable is reported for it too.

## Why this recommendation

Most sampled sites are the same @cloudflare/workers-types `Buffer: any` artifact; the genuine signal is the functions that return what JSON.parse answered, a smaller real cleanup than the count suggests.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Strong Yes** to **Yes**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

# `@typescript-eslint/strict-void-return`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Yes**              |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow passing a value-returning function in a position accepting a void function

## Deliberate divergence: a value nobody reads

```ts
process.on('exit', () => save()); // quiet, where `save` gives back a number
items.forEach((item) => queue.push(item)); // quiet
items.forEach((item) => item.valid); // reported
```

Upstream reports all three. Where the type says nobody reads what a callback gives back, a short body is a statement in
fewer characters, so cohere judges it as it judges that statement (#f3b03hs). `queue.push(item);` is fine on a line of
its own. `item.valid;` does nothing, and is most likely a `filter` that was written as a `forEach`. A function given by
name, `process.on('exit', save)`, is judged as the call `save()`.

One thing is let through here that isn't on a line of its own. `(event) => event.key === 'Enter' && send()` is the usual
short way to write an `if`, so it's quiet when the part that runs last is, though `no-unused-expressions` reports the
statement. `ready ? start() : stop()` is the same.

**What is still reported**

- A body that does nothing: a property, a comparison, a new object, `name.trim()`.
- A call that gives back a promise, where `no-misused-promises` doesn't report it (below).
- A call that gives back a list of promises, as `names.map(save)` does where `save` is `async`, or what may be a
  promise: `any`, `unknown`, a type parameter. An assignment keeps its value, so `() => (loading = load())` is quiet
  here. `no-misused-promises` still reports it, since nobody waits for what `load` gives back.
- A function nobody calls: `onClick={() => selectPlan(id)}`, where `selectPlan` gives back the handler. A generator
  nobody starts is the same.
- The answer to a question: a boolean from a function of your own, `items.forEach((item) => isLate(item))`, or from a
  library's method that only asks, as `has`, `test`, `includes` and names that begin with `is`, `has` or `can` do.
  `emitter.emit()`, `response.write()` and `seen.delete()` do something and say how it went by the way, so they are
  quiet.
- A value written out with `return`.

**What to do.** Read the value, or use the function that does: `filter` for `forEach`. Where it really isn't wanted, put
the call in braces, `() => { save(); }`. Braces only silence the report: around `seen.has(key)` the answer is as lost as
before.

In the function a `new Promise` runs, `no-promise-executor-return` speaks of a plain value instead, where it's on and as
severe as this rule.

**Known limits**

- `() => save()` is reported where a `save` of your own gives back whether it worked. From outside it looks like
  `isLate()`.
- `items.forEach((item) => find(item))` passes where `find` gives back an object or `undefined`, and so does a `save`
  that gives back `{ error }`.
- A promise inside an object that a call gives back, `{ done: Promise<void> }`, isn't seen, nor is one in a list of
  lists.
- `() => seen.has(name)` is reported, and `Math.max(...)`, `JSON.stringify(...)`, `names.filter(...)` and
  `scores.toSorted(compare)` pass, though they do nothing either.
- The type says nobody reads the value, and a library written in JavaScript may read it all the same. One that stops
  when a callback gives back `false` stops at `(name) => seen.delete(name)`, and nothing reports it.

## Deliberate divergence: a promise has one finding

```ts
later(async () => { await save(); }); // no-misused-promises
later(() => names.map(save)); // this rule: a list of promises
const jobs: (() => void)[] = [async () => { await save(); }]; // this rule: an item of a list
```

Upstream reports the first line by both rules. `no-misused-promises` says what goes wrong there, that nothing waits for
the function when it runs, and what to do about it, so this rule leaves it the place (#f3b03hs).

It leaves only the places that rule judges. That rule is quiet about a function seen to lose nothing, such as a timer's
that catches everything itself, and then this one is too (#gz30c3q). This rule still speaks:

- where `no-misused-promises` is off for the file, or only warns while this rule is an error. A function that loses
  nothing is reported there as any other is, since it's that rule that sees it;
- of a kind of place it is told not to look at. Under `checksVoidReturn: false` that is all of them, and under
  `checksVoidReturn: { arguments: false }` it's the arguments of a call;
- where it never looks: an item of a list, a function that a short arrow function gives back, and a property a class
  gives a type itself;
- of a plain value on a line of its own, in a function that gives back a promise on another.

A comment that turns `no-misused-promises` off for a line leaves the line with no finding, since this rule reads the
settings and not the comments.

## Deliberate divergence: a call that waits, and one that never runs the function

```ts
await load().finally(async () => { await close(); }); // quiet: `finally` waits
button.removeEventListener('click', onClick); // quiet: it never runs `onClick`
```

Upstream reports both, where `onClick` is `async`. No promise is lost there, so this rule is quiet about it, even where
`no-misused-promises` is off (#22f3kh5). That rule's page says which calls these are. A plain value, or a list of
promises, is still reported: `load().finally(() => names.map(save))` waits for none of them.

`load().catch(show).finally(close);` does lose something, since nothing catches a failure of `close`.
`no-misused-promises` reports it, and with that rule off, this one does.

## Why this recommendation

Catches a defect rather than a preference. The cleanup is real but bounded.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

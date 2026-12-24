# `@typescript-eslint/no-misused-promises`

|                        |                      |
| ---------------------- | -------------------- |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow Promises in places not designed to handle them

## Deliberate divergence: the finding says who doesn't wait

```ts
setInterval(async () => { await poll(); }, 1000);
```

Upstream says "Promise returned in function argument where a void return was expected." That is true, and it says
neither what goes wrong nor what to do. People wrap the call to quiet it, and a failure is as lost as before. Here the
finding says who starts the function, that nobody waits for it, and what to do (#f3b03hs). It takes one of three forms:

- **A library calls it.** Its type can't be changed, so the function has to look after itself: catch a failure inside
  it, and put what has to happen afterwards inside it too.
- **Your own code calls it.** Your type says that nothing comes back, as `() => void` does. If the caller should wait,
  let the type give back `Promise<void>` and `await` it there. If not, catch the failure inside the function. The
  finding prints the type, and its name where it has one, and leaves out a long one.
- **`forEach` calls it.** It starts the function for every item and waits for none. Use `for ... of` with `await` to
  take the items one at a time, or `Promise.all` over a `map` to run them together.

Whose type it is goes by where it's declared. One in a declaration file is a library's, and any other is yours.

## Who speaks where

`strict-void-return` also reports a function that gives back a value where none is wanted. Where this rule reports a
promise, that one leaves the place to it, so one place has one finding. It leaves only what this rule really reports:

| The place                                                                | Who reports it       |
| ------------------------------------------------------------------------ | -------------------- |
| An argument, an attribute, a property, a variable, a `return`            | this rule            |
| A method or property whose type comes from what its class extends        | this rule            |
| An item of a list, and what a short arrow function gives back            | `strict-void-return` |
| A kind of place this rule is told not to look at with `checksVoidReturn` | `strict-void-return` |
| Any place in a file where this rule is off, or only warns beside it      | `strict-void-return` |
| A list of promises, `any` or `unknown`                                   | `strict-void-return` |

**Known limits**

- `emitter.on('paid', send)` says that `on` starts the function. It's the emitter that does, later on.
- A function of your own that only keeps what it's given, as `onShutdown(close)` may, is named as the one that starts
  it. Whatever calls it afterwards is where to wait.

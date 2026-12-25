# `@typescript-eslint/no-misused-promises`

|                        |                      |
| ---------------------- | -------------------- |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow Promises in places not designed to handle them

## Deliberate divergence: the finding says that nothing waits

```ts
setInterval(async () => { await poll(); }, 1000);
```

Upstream says "Promise returned in function argument where a void return was expected." That is true, and it says
neither what goes wrong nor what to do. People wrap the call to quiet it, and a failure is as lost as before. Here the
finding says where the function went, that nothing waits for it when it runs, and what to do (#f3b03hs, #1zww2zd). That
is as true of `setInterval`, which starts it, as of `addEventListener`, which keeps it for later. What to do depends on
whose type it is:

- **A library's.** It can't be changed, so the function has to look after itself: catch a failure inside it, and put
  what has to happen afterwards inside it too.
- **Your own.** Your type says that nothing comes back, as `() => void` does. If something should wait, let the type
  give back `Promise<void>` and `await` it where it's called. If not, catch the failure inside the function. The finding
  prints the type, and its name where it has one, and leaves out a long one.
- **`forEach`'s.** It starts the function for every item and waits for none. Use `for ... of` with `await` to
  take the items one at a time, or `Promise.all` over a `map` to run them together.

Whose type it is goes by where it's declared. One in a declaration file is a library's, and any other is yours.

## Deliberate divergence: a function that loses nothing

```ts
setInterval(async () => {
    try {
        await poll();
    } catch (error) {
        show(error);
    }
}, 1000); // quiet
```

Upstream reports this too. Nothing is lost by it, so here it's quiet (#gz30c3q). Three things have to be seen, all of
them in the one file:

1. **Nothing gets out of the function.** Each of its statements looks after itself (#x2ds211): a `try` with a `catch`, a
   `.catch(...)`, a call of a function in the file that catches everything, and plain work around them. They may stand in
   a block, an `if`, a `switch` or a loop, and in a `catch` or a `finally`, so a `try` for each turn of a loop is fine.
   React's `useCallback` is looked through.
2. **It has no answer to give.** One that gives back `Promise<boolean>` is reported, since the answer is what gets lost.
   `return response.end('done')` is no answer. That method hands back the `response` it was called on, and nobody asked
   for it. Where the function's type is written out, `Promise<ServerResponse>`, it is an answer, since somebody asked for
   it, and the function is reported.
3. **A library calls it:** a timer, a server, a listener, a DOM or a React handler. Nobody there could have waited. A
   function or a component of your own could, so those are reported, whoever's type they take, and so is `forEach`,
   where the code after it runs too early. A `ref.current`, a state, a context's `value`, a `Map` and a list only hold
   the function, and it's your code that calls it, so those are reported too.

**What still counts as getting out**

- A `catch`, a `finally` or a `.catch` that throws, or that waits for or gives back a promise nobody catches. A call that
  gives back `never` is taken to throw. Node's own `process.exit()` and `process.abort()` are not, nor either one
  imported from `node:process`, since nothing comes after the program ends.
- A wait, a throw, `JSON.parse` or `new URL` outside every `try`, and a default value that calls something. What stands
  in the head of an `if`, a `switch` or a loop is outside the `try` in its body: `if (await isReady())` may fail, and so
  may `for await (const line of lines)`.
- A function handed on inside, where whoever takes it has no place for its promise, as `items.forEach(send)` and
  `setTimeout(async () => { ... })` take one. No `try` around that hears of a failure, so the function handed on has to
  catch its own. The finding stands there, at `send`, and not at the function around it too, unless something else gets
  out of that one. So a comment that silences the line of `send` answers for both. Where this rule doesn't look at
  `send`, since it's told not to look at arguments or the call takes any `Function`, the function around it is reported.
  A call that never runs what it's handed, as Node's `off` doesn't, lets nothing out.
- A promise made inside that nothing there waits for: `save();`, `void save()`, `return save()`, `jobs.push(save())`. The
  function goes on, and the `catch` never sees it fail. A call that gives `any` is taken for one, since it may be.
- A promise kept in a variable, unless the next `await` after it takes it in. After `const answer = load();` you may show
  that it's loading and then `await answer`. With another `await` or a `return` in between, `answer` can fail with nobody
  there to hear. So of two started together and awaited in turn, the second is lost where the first fails. Await them at
  once, with `await Promise.all([first, second])`.
- `.catch(options.onError)` where `onError` may be left out, or is `any`. `.catch(undefined)` catches nothing. Write
  `.catch((error) => options.onError?.(error))`, or `.catch(options.onError ?? report)` if the failure should be heard
  of either way.
- `.catch(() => {})`, and the same in other words, `.catch(() => undefined)`, unless a comment in it says why. `no-empty`
  says the same of `catch {}`. `.catch(() => null)` counts too where nobody reads the `null`. In
  `const old = await load().catch(() => null)` it tells the code after it that there is no `old`, and that is fine.
  Where the `.catch` is all that's wrong, the finding says so: "Nothing hears of a failure in this function: the
  `.catch` at its end does nothing with it."
- Whatever can't be seen: a function from another file, a parameter, a method, one out of a hook's result.

**What others have to say**

- `no-floating-promises` reports a promise let go in a statement of its own, `save();`, at that line. It says nothing of
  one that is kept, or of `void save()`.
- `catch {}` is quiet here and reported by `no-empty`. Where that is off, a failure can be lost with no word from
  anyone.

**What it lets go**

Only failures that get out are looked for. A function that catches every one of them can still do the wrong thing next,
and this rule says nothing of that:

- **A failure told as a success.** `try { await save(); } catch (error) { log(error); } show('Saved');` says "Saved"
  either way. So does the next step of any function that goes on after an earlier one has failed.
- **A state left wrong.** After `setSaving(true)`, a `return` in the middle skips the line that sets it back, which a
  `finally` wouldn't. And a `.catch` goes on: `await connect().catch(show); setConnected(true);` sets it either way.
- **A `catch` that fails itself,** by reading what isn't there: `show(error.response.data)`, where there was no response.
  Reading a property is plain work here.
- **A connection that isn't given back.** One step takes it, a later one fails, and nothing closes it.

**Known limits**

- Work that catches everything may still be waited for by somebody. A stream's `'data'` listener is followed by `'end'`
  before its work is done, and what `process.on('exit')` starts never finishes. Both are a library's, so both are quiet.
  `beforeunload` on `window` is quiet too, though the page is gone before the work is done.
- A function that throws by another name than `JSON.parse` and `new URL` is taken for an ordinary call.
- `.catch(() => null)` inside other code may drop a failure in silence, since its `null` is taken to be read there:
  `ready && save().catch(() => null);`, and `.catch((error) => report(error).catch(() => null))`.
- Without `strictNullChecks` a type doesn't say that a handler may be left out, so `.catch(options.onError)` is quiet.

## Deliberate divergence: a call that waits, and one that never runs the function

```ts
await load().finally(async () => { await close(); }); // quiet: `finally` waits
button.addEventListener('click', onClick); // reported, where `onClick` is `async`
button.removeEventListener('click', onClick); // quiet: it never runs `onClick`
load().catch(show).finally(close); // reported: nothing catches a failure of `close`
```

The library's type gives nothing back in all four. Upstream knows `finally` and is quiet about every one, the last line
too. It reports `removeEventListener`. Here a call is quiet where nothing is lost by it (#22f3kh5):

- **It never runs the function.** It takes a listener away or looks for one: `removeEventListener`, Node's `off`,
  `removeListener`, `listenerCount`, `unsubscribe` and `unwatchFile`, `has`, `get` and `delete` of a `Set` or a `Map`,
  and `includes`, `indexOf` and `lastIndexOf` of a list.
- **It waits, and somebody hears of a failure.** `finally` waits for what its function gives back, and a failure in it
  fails the promise that `finally` gives. That is fine where the promise is awaited, returned or kept, or has a `.catch`
  after it. A `void` in front says that you mean to let it go. A Node stream's `compose` waits too, and a failure is the
  stream's `'error'`.

**A `finally` nobody hears.** `load().catch(show).finally(close);` is a whole statement, and its `.catch` stands before
the `finally`. When `close` fails, nothing catches it, and in Node the program ends. `no-floating-promises` looks past
the `finally`, finds the `.catch` and says nothing. So this rule reports `close`:

> `finally` waits for this function, and nothing catches a failure that gets out of it. Put a `.catch` after the
> `finally`, or catch it inside the function.

`load().finally(close);` has no `.catch` at all. `no-floating-promises` reports that one, so this rule leaves it, as long
as that rule is on, as severe as this one, and really reports the statement under its own options. A function that
catches everything itself is quiet in both.

One that nobody reports: `button.onclick = () => load().catch(show).finally(close);`. The function gives the promise back
to the browser, which drops it. The DOM's type for `onclick` gives back `any`, so no rule takes it for a place that
wants nothing. `addEventListener` with the same function is reported.

It goes by who declares the method: TypeScript's own library files, or `@types/node`. An `off` or a `finally` of your own
may well start the function, so it's reported as before. So is one of another package, and one of the library's that you
declare another way to call.

## Who speaks where

`strict-void-return` also reports a function that gives back a value where none is wanted. Where this rule finds a
promise, that one leaves the place to it, so one place has one finding at most, as long as this rule is as severe. Set to
`warn` beside an error of `strict-void-return`'s, both speak: otherwise a gate that was red would pass. That rule leaves
only the places this one judges, and it doesn't pick up a promise this one sees lose nothing:

| The place                                                                | Who reports it         |
| ------------------------------------------------------------------------ | ---------------------- |
| An argument, an attribute, a property, a variable, a `return`            | this rule              |
| A method or property whose type comes from what its class extends        | this rule              |
| An item of a list, and what a short arrow function gives back            | `strict-void-return`   |
| A kind of place this rule is told not to look at with `checksVoidReturn` | `strict-void-return`   |
| Any place in a file where this rule is off, or only warns beside it      | `strict-void-return`   |
| A list of promises, `any` or `unknown`                                   | `strict-void-return`   |
| A call that never runs the function, or a `finally` somebody hears       | neither                |
| `load().finally(close);`, with no `.catch`                               | `no-floating-promises` |

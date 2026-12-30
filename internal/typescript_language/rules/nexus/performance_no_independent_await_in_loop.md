# `nexus/performance-no-independent-await-in-loop`

|                        |                                                                            |
| ---------------------- | -------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, in place of `no-await-in-loop`                                    |
| Measured precision     | about 95% true, some of them sequential on purpose and worth a suppression |
| Plugin                 | cohere-native, `nexus`                                                     |
| Auto-fixable           | no                                                                         |
| Needs type information | yes, for binding resolution and the callee scan                            |

## What it checks

A loop over a collection whose iterations wait on each other for no reason the code can show. It
fires only when every condition holds; the rule's doc comment carries the precise version.

1. **The loop walks a collection.** `for...of` (not `for await`), or
   `for (let i = 0; i < xs.length; i++)` stepping by one (`i++`, `++i`, `i += 1`). `while`, `do`,
   `for...in`, `for await` and any other `for` header never fire: those are retry, polling and
   pagination.
2. **The loop itself waits.** An await, an `await using`, or a nested `for await` in the body, not
   in a nested loop's re-entered parts and not in a nested function. An await whose operand is the item
   itself (`await promise` over pre-started promises) does not count, and neither does
   `await Promise.all(batch.map(...))` or `Promise.allSettled` over the item itself mapped: a loop over
   chunks whose items start together is already the bounded pool the finding would ask for. A list
   computed from the item (`item.split(',').map(...)`) is still one wait per item. Nor does the item
   called as a function (`await callback()` over a list of callbacks), which runs code the loop was
   handed and is usually run in turn on purpose. A method called on the item (`await user.save()`)
   still counts. Nor does an await on a call to a method whose declaration, or a method it overrides or
   implements, returns `RunsInOrderType<...>`, resolved through the checker as `MutatedType` is for
   `nexus/correctness-no-caller-data-mutation`, so a hook's ordering is said once where it is declared,
   and a class implementing a marked interface method needn't repeat it:
   `onInitialize(configuration: ConfigurationInterface): RunsInOrderType<Promise<void>>`. The marker is
   an identity alias declared once in Nexus, read from the return type as written and recognized by its
   declaration's name and shape, through any import, re-export, or one non-generic alias. The contract
   was a doc tag first, `@runsInOrder <why>`, which TypeScript can't see. It is read nowhere now
   (#6bjfem3): a doc comment carrying it, on a method or anywhere else in the file, is reported
   (`contractTag`) with a message naming the marker, and it declines nothing, so the loop it once
   declined reports too. Write the marker, and keep the tag's reason as an ordinary comment beside the
   declaration. A mention in backticks or in a string is no tag.
3. **No loop-carried state.** Bindings are resolved through the checker; a binding is outer when no
   declaration of it lies inside the loop. Any write to an outer binding is silence, as is a `var` in
   the body, a write to the indexed form's counter, `+=`/`++` on an outer property, a plain `=` into
   an outer property or element that an await follows in the body, or a consuming call (`pop`,
   `shift`, `splice`, `next`, `read`, `sort`, `reverse`) on an outer receiver. The awaited work can
   read what the `=` set without naming it: `process.argv = [...]` before `await import(file)` runs
   each module under its own argv. Collecting results is allowed: `push`, `unshift`, `set`, `add`,
   `append`, `delete`, any `add*`/`append*`/`insert*` method, `Object.assign(outer, ...)`, and
   `outer[key] = ...` and `outer.member = ...` after the body's last await are sinks, provided the
   body (and the loop's iterable) never reads the filled path back. Paths compare as property
   chains, so `this.cache` and `this.fetch` do not overlap.
4. **No exit on an awaited value.** A `break`, `return`, uncaught `throw` or labeled `continue` out
   of the loop silences the rule when what decides it reads an awaited value: an enclosing `if`,
   `switch`, `case` or inner-loop test; a `catch` whose `try` awaits; a `try` with a `catch` that
   awaits before the exit; an earlier sibling statement that jumps on such a value; or the exit's own
   expression. Taint is a fixpoint over the body's declarations and assignments, and a catch
   parameter is tainted when its `try` awaits. A plain `continue` and a catch that records and moves
   on are fine.
5. **No ordered side effect**, by name, anywhere the iteration runs including callbacks:
   `console.*`, `process.stdout.*`/`process.stderr.*`, `setTimeout`/`setInterval`/`setImmediate`,
   names starting `sleep`, `delay`, `wait`, `pause`, `throttle`, `backoff`, `rateLimit`, `print`;
   names or receivers containing `progress` or `spinner`; `write`, `writeSync`, `appendFile`,
   `appendFileSync`; `log`/`info`/`warn`/`error`/`debug`/`trace` on a receiver containing `log`; a
   bare `log(...)`; a `yield`. Inside a `catch` in the body, and one level into every called
   function (resolved through the checker, imports followed by alias), only progress output and
   explicit pacing count: `console.error`/`warn`, `process.stderr`, `setTimeout` and anything inside
   the callee's own `catch` do not. nexus's bug functions, `rethrowIfBug`, `reportIfBug` and
   `recordIfBug`, never count, known by the declaration they resolve to as
   `nexus/correctness-require-narrow-catch` knows them: each writes only for a bug, so a catch that
   opens with one is judged as the same catch without it, and a function handed to one is not read.

A private name is read as its TypeScript-private twin: `this.#write()` is matched as `write` on the
lists above, and `#next()` or `#addRow()` as a consuming call or a sink, so moving a class's members
to `#` changes no verdict. A property chain keeps the `#`, since `this.#cache` and `this.cache` are
two members.

The finding spans the loop header, so `// cohere-disable-next-line
nexus/performance-no-independent-await-in-loop -- <why it is sequential>` goes above the loop.

## Test files

No loop in test material is judged: a `.Test` name before a script extension, a scenes file, or any file under a
folder named `tests` below the project root. In a test one after another is nearly always meant, for a clock every
round moves, a store every round writes, or a failure that names its round, and the code shows none of it.

## Why this exists

Upstream `no-await-in-loop` reports hundreds of sites on a large project, and roughly three quarters
of them were deliberately sequential, which teaches a reader to suppress it unread. This rule asks
the same question with the program in hand and reports only where the iterations can be shown
independent.

## What measuring it taught

Every finding on a large project was classified by hand, over several passes, and each pass moved a
condition:

- **An await on the item itself is not a wait the loop adds**, and an outer collection is filled
  through more names than `push`, so `add*`, `append*` and `insert*` are sinks too.
- **Counting every ordered call in the functions called loses true findings**, because callees print
  from their `catch` blocks. So one level down only progress output and pacing outside a `catch`
  count.
- **The body's own `catch` is read the same way.** A loop whose `catch` only warns is still
  independent.

## What the findings look like

- **`Promise.all`, or a map over the collection, is correct** for about two thirds: independent
  requests, encrypting or validating each element. A loop whose closure pushes to an outer list
  should return its values instead.
- **Sequential on purpose**, for about a quarter, where a suppression with its reason is the
  expected answer: a service with a rate limit, uploads or downloads sharing one connection, a
  subprocess for each item, one device, work bound by the processor.
- **False**, for about one in twenty, each over state the syntax cannot see. One is a call that
  probes a directory for the next free `<n>.<ext>` and then writes it, so concurrent calls race to
  the same filename: the shared state is the filesystem, two calls down, and no name says so.
  Another is posts created in order, where the order is observable on the server. They are the
  honest floor of this approach.

## What it declines

Loops it declines were drawn at random and read. Nearly all were declines the conditions call for:
output for each item, an accumulator or running maximum, a find-first `break`, one document built
page by page, progress state, promises started before the loop. The accumulator declines are
parallelizable with a restructure; the rule leaves them alone by design.

## Not auto-fixable

The rewrite is `Promise.all`, a bounded pool, or a suppression, and which one depends on the
collection's size and what the far side tolerates.

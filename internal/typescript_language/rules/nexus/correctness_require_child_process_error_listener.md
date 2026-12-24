# `nexus/correctness-require-child-process-error-listener`

|                        |                                                                                                                         |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error`. Each fix is one added listener                                                                     |
| Measured precision     | every finding read was true: the child has no `'error'` listener anywhere in its file and is never handed away          |
| Plugin                 | cohere-native, `nexus`                                                                                                  |
| Auto-fixable           | no                                                                                                                      |
| Needs type information | yes, to resolve `spawn` and `fork` to `node:child_process`'s declarations; without a checker the rule registers nothing |

## What it checks

A ChildProcess returned by `node:child_process`'s `spawn` or `fork` that never gets an `'error'`
listener (`.on`, `.once`, `.addListener`, `.prependListener` or `.prependOnceListener` with `'error'`) and
never escapes: it is not returned, passed to a function (`events.once(child, 'exit')` counts, and it does
reject on `'error'`), stored in an object, array or property, exported, copied, or destructured. The
child is followed through chains of the emitter methods that return it (`.on('close', f).unref()`) and
into a local variable declared from or assigned the call, whose every reference in the file is read. The
doc comment carries the precise version.

Node emits a spawn failure (ENOENT, EACCES, EAGAIN, an aborted `signal`, a failed `kill`) as an `'error'`
event on the next tick, and an EventEmitter with no `'error'` listener throws it as "Unhandled 'error'
event", which kills the process that spawned the child.

## What it declines, and why

- **`exec` and `execFile` are not producers.** node's own `execFile`, which `exec` calls, runs
  `child.addListener('error', errorhandler)` on every child, with or without a callback (read from
  `lib/child_process.js` embedded in node 24.14.1). A missing binary there reaches the callback, or
  nowhere, and never throws. The task's precision line named `exec`; including it would make every
  `exec` without its own listener a false finding.
- **Placement in time is not judged.** A listener attached after an `await`, or on one branch only, is too
  late or partial, and still counts as handling the child. Any `'error'` registration anywhere in the file
  silences the variable. This can only miss a finding, never invent one.
- **Escapes are trusted.** A child returned or handed to a helper may get its listener there (returning
  `{ process: child }` to a caller is one). A receiver that does not attach one is a missed finding.
- **An event argument that is not a string literal type** (`string`, a spread) counts as `'error'`. A
  union of literals that excludes `'error'` does not.
- **`shell: true`.** A child spawned through a shell gets a missing _program_ as exit code 127, not
  an `'error'`. It is still reported: the shell itself can fail to spawn (EAGAIN), `kill` can fail,
  and the child still has no listener.
- **A process-wide `uncaughtException` handler** is not a listener on the child and is not looked for.

## Where it came from

A long-running daemon: one of its event sources spawns a watch command and listens to stdout, stderr
and `'exit'`, never `'error'`. A missing binary or an EAGAIN kills the whole daemon. Found by the
cross-language pass of the new-rules sweep (`#tevhg3f`, after clippy's `zombie_processes`), built as
`#8gcxzsw`.

## Two shapes a search by hand misses

- **Chained and unbound**,
  `NodeChildProcess.spawn('open', [path], { detached: true, stdio: 'ignore' }).unref()`. The child is never
  stored, so nothing can ever attach a listener.
- **`fork`**, as in a launcher that forks a socket server and only `.unref()`s and `.kill()`s it.

## What the findings look like

Every finding was read in context. Each child has no `'error'` listener and no escape in its file.

| Shape                                                                    | Reading                                                                                                                             |
| ------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------- |
| Long-lived daemon child                                                  | **Bug**: the daemon dies with the child                                                                                             |
| Child awaited through a promise that resolves on `'close'`/`'exit'` only | **Bug**: a failed spawn throws instead of settling the promise                                                                      |
| CLI child that only listens for `'close'`                                | **Bug**: crashes with an unhandled event instead of a message                                                                       |
| Detached child, unref'd                                                  | **Bug**, low blast radius: a missing `open` cannot happen on macOS, but EAGAIN can, and it kills the command after its work is done |

**Recall check**: of the `spawn` and `fork` calls it leaves alone, nearly all attach `'error'`
(`.on('error', ...)`, `.once('error', ...)`, or `on('error', reject)`). One handed its child to
`events.once(child, 'exit')`, which rejects on `'error'`, and one returned it to its caller.

## Verification

- Fixtures both ways in the sites' shapes, written fresh as a harbor station: a tide gauge stream, an async
  generator around a watch child, before (one finding on the spawn) and after (`child.on('error', ...)`,
  silent); a tide forecast reader through a `getBuiltinModule` cast, before and after. Shapes for the chained
  `.unref()`, the promise on `'exit'` only, a child listened to and returned (silent) and `fork`. 16 firing
  fixtures in all, 22 silent, plus the no-checker decline.
- Mutation check, each mutant a copy through `go test -overlay -count=1`, each killed: any listener
  counted as `'error'` (the tide gauge and tide forecast fixtures and five more fire nothing); `exec` and
  `execFile` added as producers (the exec/execFile silent fixture fires); references matched by name
  instead of symbol (the same-name variable fixture and five more go silent); escapes read as neither
  (handed to a function, stored, a method handed on, now fire).

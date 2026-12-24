# `nexus/correctness-no-process-exit-after-output`

|                        |                                                                                                                                                                                                                                                                                                                                                                                                                        |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Registered `off`.** Every finding is true about the code, but our programs end through nexus's `Process.end`, which flushes stdout and stderr before it exits, and `nexus/correctness-require-process-end` reports every raw `process.exit` in a program whose nexus has `Process.end`, so an exit after a write is sent to the ending that waits for it. On for a project whose programs end through `process.exit` |
| Measured precision     | every finding read was true. Nearly all are reached having written on every path into the exit; the rest print on the path that exits                                                                                                                                                                                                                                                                                  |
| Plugin                 | cohere-native, `nexus`                                                                                                                                                                                                                                                                                                                                                                                                 |
| Auto-fixable           | no                                                                                                                                                                                                                                                                                                                                                                                                                     |
| Needs type information | yes, to resolve `console`, `process.exit` and `process.stdout` / `stderr` by symbol; without a checker the rule registers nothing                                                                                                                                                                                                                                                                                      |

## What it checks

A call of `exit` on `NodeJS.Process` (as `process.exit`, through `import * as NodeProcess from
'node:process'`, or an imported `exit`) reached, on some path through the enclosing function's control-flow
graph, after a write to stdout or stderr in the same function: `console.log`, `info`, `debug`, `warn`,
`error`, `trace`, `table`, `dir`, `dirxml` on the global console, or `write` on the process's own
`stdout` / `stderr`, or a call of a function whose own body makes one of those writes (one level down,
see below). The fix is `process.exitCode = n` and a `return`, which lets the process end once the
output has drained.

## Why

`process.exit()` ends the process without waiting for writes still in flight, and a write to a pipe
can be one. Measured on macOS with Node 24: `console.log` of 4 MB then `process.exit(0)` delivered
exactly 65,536 bytes through a pipe, exit status 0, no error; to a file it was complete. Node's
documentation for `process.exit` names this exact misuse. A command line is read through pipes
(`tool ... | grep`, an `execSync` capture), so a long report can arrive cut with nothing saying so.

## What it declines, and why each is a missed finding rather than a false one

- **Writes more than one callee down, or in a callback.** Since #4pyyvfs a call counts as a write when
  its callee's own body writes: `showHelp(); process.exit(0);` reports. The callee is read only where it
  can be and only where its body surely runs before the call returns: in this file or in a module (so the
  findings cache, keyed on the import closure, sees its edits; a dynamic `import()` counts), with a body
  (an overload's resolved declaration has none), not a generator, awaited directly when async, and neither
  declared `never` nor exiting itself (then the caller's exit may never run). A helper that prints through
  another helper, and `rows.forEach((row) => console.log(row)); process.exit(0);`, are still not followed.
- **A write inside a `try`, the exit in its `catch`.** The graph runs the end of every `try` block
  into its `catch` (ESLint's shape), so a write there could be "followed" into the catch on a path
  where the write was the last thing that ran, or the thing that threw. A path entering a `catch`
  therefore forgets writes made in that statement's `try` block. A probe counting what this cut
  costs found nothing on a large project.
- **Exits reached through an alias** (`const exit = process.exit`) and **writes through a stored
  logger** (`const log = console.log`) are not resolved.
- **The shape is the condition.** Whether bytes are still buffered at the exit depends on how much was
  written and what ran between (an `await` can let a pipe drain). The source cannot say, so a write then
  an exit on one path is the whole condition, as the task's precision line asks.

## Reading one callee: what it adds (#4pyyvfs)

Reading one callee adds about one finding in a hundred and loses none. Each it added was read in
place and is true by the rule's condition, a helper that writes on a path into the exit: a report
that a binary cannot be found, then `exit(1)`; a help printer, then `exit(0)`; reports reached
through `import()`; an awaited lookup, which prints why it found nothing; a cleanup writing to
stdout in a `SIGINT` handler.

Cost: the scan finds exits first and resolves a call's callee only inside a function that holds one,
since resolving every call in every file nearly doubled the rule's time. As built, the rule is 0.6%
of rule time.

## Why control flow, and why stderr

- **stderr is in.** The dominant shape is `console.error('...'); process.exit(1);`, about nine exits
  in ten. A pipe truncates stderr the same way.
- **Control flow, not text order.** Text order counts writes that precede an exit without reaching
  it: a usage block that prints and `return`s before a later exit, a write in a callback above the
  exit, a write on a branch that has already exited. Over stdout alone it counts more than twice
  what control flow does.
- **The exits it leaves alone** are those in event callbacks with no write of their own
  (`process.on('SIGINT', ...)`, `child.on('close', ...)`), and one after a command runner whose exit
  code is passed to `exit`.

## The findings, read

A throwaway build split every finding by whether **every** path into the exit has written (a must
analysis over the same graph, which no infeasible-path combination can make false, since every real path
is a graph path) or only **some** path has.

- **Every path, for nearly all of them.** True by construction: whatever branch the program took to
  reach the exit, it printed first. The bulk is `console.error(...)` then `process.exit(1)` in
  argument validation, then report blocks ending in `process.exit(0)`.
- **Some path, for about one in a hundred, each read in context**, all true: a report command
  looping over lines, which prints nothing only when there are none;
  `if(output.trim()) console.error(output); process.exit(1);`, which prints an analyzer's whole
  output, the worst case for truncation; a command that prints its table unless `--json`, then exits
  with a failure.

What a fixer must know: an exit that is the last statement needs only `process.exitCode = n`. In a
function that returns a value, a bare `return` will not type-check. In a `never`-typed helper,
callers rely on it not returning. At module top level no `return` is possible. In a callback
(`main().catch(...)`, `.on('close', ...)`), a `return` leaves only the callback.

## Verification

- Fixtures modeled on four of the sites, both ways, written as a library catalog's commands: a report
  printed in a loop, a scan writing a line per shelf to stdout or stderr, an early report and exit before a
  second one, and a terminal check through the `NodeProcess` namespace import. Each fires before its fix
  and is silent with `process.exitCode` set. 17 more firing shapes and 17 silent ones, against a slice of
  `@types/node` 26.2.0 in its real layout (`declare module "node:process" { global { ... } export =
process }`, the `web-globals` console in `declare global`) plus lib.dom's console.
- Mutation check, each mutant a copy through `go test -overlay -count=1`, each killed but one: the
  written-state test at the exit (the exit before any write, and four more); an exit ending its path
  (a write laid out after an earlier exit); the catch cut (a write inside the try, the exit in its
  catch); the global console check (a local console); the `NodeJS.Process` member check for `exit`
  (another object's exit, a local function named exit) and for `stdout` (another stream's stdout);
  the exit-inside-a-write's-arguments check; alias resolution (members imported by name); keeping an
  earlier chain when adding a later one (a write in an earlier try survives the catch of a later
  one); the catch-binding skip (an exit in the catch binding); narrowing the console methods (every
  console method that writes). **Survived**: removing the unrecorded-exit guard. A probe reporting
  whenever it fires counted nothing on a large project, and the only exit it skips (one in a catch
  binding's default) cannot make a later finding false; the doc comment says why it stays.

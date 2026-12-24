# `nexus/concurrency-no-check-then-write`

|                        |                                                                                                 |
| ---------------------- | ----------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error`                                                                             |
| Measured precision     | every finding read was true: a free-name search whose name a later non-exclusive write claims   |
| Plugin                 | cohere-native, `nexus`                                                                          |
| Auto-fixable           | no                                                                                              |
| Needs type information | yes, every callee is resolved through the checker; without a checker the rule registers nothing |

## What it checks

A loop that looks for a free file name by checking whether each candidate exists, then a write after
the loop that creates the chosen name without refusing a file already there. Two writers can both see
the name free, and the second write replaces the first's file. The rule's doc comment carries the
precise version: the two loop shapes that exit exactly on a free name, Node's `fs` resolved through the
checker, the counter, the writes and how their flags are read, the structural path proof, and the
stability check on every variable the path reads.

## Where it came from

A command saved each generated image under the next free name: an `access()` loop chose the next
`<index>.<ext>` and a plain `writeFile` wrote it, so two generations saving at once lost an image. The fix
is `writeFile(..., { flag: 'wx' })` retried on `EEXIST`. Found by the new-rules sweep (`#tevhg3f`), built
as `#2xqtnzj`.

## A path read through a property is declined

By decision, the rule does not fire when the path is read through a property, as in
``NodePath.join(input.outputDirectory, `${fileIndex}.${input.extension}`)``. A property can be changed by
anything else holding `input` during the `await access(...)` between the check and the write, so the two
paths cannot be proven equal. A fixture holds that shape and asserts it is silent; the same function with
the two fields read into locals fires.

## What the findings look like

Cohere reports on the check call.

| What is saved                      | Write                                       | Reading                                                                                                                                    |
| ---------------------------------- | ------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| A video under the next free name   | `writeFile`, after a whole network download | **Bug.** In-process and cross-process race, with the widest window                                                                         |
| Several images from one call       | `writeFile`, inside `urls.map(async ...)`   | **Bug.** Siblings of one call race each other: two downloads can settle on the same index                                                  |
| Decoded or downloaded bytes        | `writeFile`                                 | **Bug.** Same loop, same race                                                                                                              |
| A generator's temporary file       | `copyFile`                                  | **Bug.** Same loop; the copy replaces an existing file                                                                                     |
| A file saved by a synchronous call | `writeFileSync` or `copyFileSync`           | **Bug**, narrower: synchronous, so it races only across two runs of the command                                                            |
| A resized image                    | sharp's `toFile`, through two `const`s      | **Bug**, narrower, as above. The write is matched because `toFile` resolves to the declaration file this file's `sharp` import resolved to |

A loop that checks whether a folder exists, removes it when empty and writes nothing is not this shape.

## Declined, by decision

All in the doc comment, each a missed finding rather than a false one: a check with no loop
(nearly always create-if-missing or a cache file), a write inside
the loop or in a callback, a check that is not the loop's exit, a path read through a property or a
call other than `path.join`, sharp's `toFile` in a file that does not import `sharp`, and `open`, `cp`
and every other third-party writer.

## Verification

- Fixtures both ways: a save with its fields in locals, a downloaded video, a synchronous write, a
  synchronous copy and a `toFile`, each before (one finding on the check, the message naming the write)
  and after (silent); the several-images save and the temporary-file copy before. Nine more firing shapes
  (every loop kind, named imports, `fs.promises`, `rename`, `createWriteStream`, a branch on either side),
  `@types/node` 20's declaration shape, twenty-two silent shapes, the two lookalikes and the save whose
  path is read through a property (silent).
- Mutation check, each mutant through `go test -overlay` and each killed: Node module resolution,
  the counter, the exclusive flag, the path proof, the stability check, the `catch` being only
  `break`, no `finally`, the promise check awaited, one argument to the check, only counters after it,
  stopping at an enclosing loop, no write from a nested function, sharp resolved by the resolver,
  reading through only later or loop-body `const`s, only `path.join` counted pure, the loop-body
  `const` window, no counter writes from a nested function, the condition exiting on a free name, and
  the write running after the loop.

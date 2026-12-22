# `nexus/correctness-require-process-end`

|                        |                                      |
| ---------------------- | ------------------------------------ |
| Plugin                 | cohere-native, `nexus`               |
| Auto-fixable           | no, each exit is a judgment per call |
| Needs type information | yes                                  |
| Options                | none                                 |

## What it checks

A call of `process.exit` on the global `process`, bare or through `globalThis`, sent to nexus's Process from
`@nexus/source/system/Process`: `await Process.end(exitCode)` stops the children the process holds, flushes stdout and
stderr, then exits through the process in effect, and `Process.exitWithError(message)` refuses with a message and ends
the same way. A raw `process.exit` ends the machine's process at once, so output still queued for a pipe is cut off
with exit status 0, the children are left running, and a test that runs the work ends its runner with it.

The rule judges a program only where that module exports `Process`, so a project on an older nexus, whose Process
refuses through a plain function, is told nothing. A `Process` without `end` or `exitWithError` is still judged, and
the finding then names neither. It judges every file, tests among them,
but nexus's adapters (ProcessNativeAdapter holds the one raw exit every ending reaches), its `source/environment`
folder, and Process's own module. The doc comment on `CorrectnessRequireProcessEnd` holds every form it reports and
every one it leaves alone.

## No fix

`Process.end` answers a promise that settles once the process has ended, so moving an exit onto it makes the caller
wait on it, and what the caller does next is decided per call. An exit that must stay raw, a signal handler that ends
at once or a worker ending inside a write's callback, carries a reasoned disable.

## Where it is on

At `error` in `cohere:system-inc/structure`, whose nexus has `Process.end`. Off in `cohere:system-inc/base`, whose
nexus refuses through a plain `exitProcessWithError` and has no `Process.end` yet.

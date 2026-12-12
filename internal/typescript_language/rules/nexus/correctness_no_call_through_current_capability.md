# `nexus/correctness-no-call-through-current-capability`

|                        |                                                                                                               |
| ---------------------- | ------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes, at `error`** in `system-inc/structure` and `system-inc/base`, beside nexus's five capability rules     |
| Plugin                 | cohere-native, `nexus`                                                                                        |
| Auto-fixable           | yes, a call through a function whose capability has the member; the file system's and some others have no fix |
| Needs type information | yes, to resolve the call to nexus's function through any alias and to read the capability's members           |

## What it checks

A call through one of nexus's `current<Capability>()` functions, outside the module that declares it:
`currentClock().schedule(work, 10)`. Each capability, `Clock`, `Random`, `Process` and the rest, asks its
`current<Capability>()` at every call for the adapter the run was handed, so that function is the capability
module's own plumbing. A call through it elsewhere reaches past the capability and skips what the capability
adds, Clock.schedule's `holdsProcess` among them.

The function is the one the checker resolves the call to, through an alias import or a namespace import: named
`current` and a capitalized rest, exported from a file under `libraries/nexus/` that the program's `paths` map
`@nexus/<its path>` to. A function of the program's own with the same name is never reported. The own module is
the file that declares the function, by that resolution, never by a file name. `currentFileSystem()` may be called
through anywhere in nexus's file-system folder and beneath it, where `File`, `Directory` and their siblings each
call through it from a module of their own.

## Never reported

Holding what the function answers: a binding, a default parameter, an argument handed on, a spread into a
stand-in, an identity check, and a member read that no call follows (`const schedule = currentClock().schedule`).
A member reached through an element access (`currentClock()['schedule'](...)`) is not read. A call inside the own
module. A program whose nexus exports no capability object beside the function (an older nexus, whose clock was
plain functions), or no `current<Capability>` function at all.

## The fix

| reported                                                       | fixed to                                            |
| -------------------------------------------------------------- | --------------------------------------------------- |
| `currentClock().schedule(work, 10)`                            | `Clock.schedule(work, 10)`                          |
| `currentRandom().fillBytes(bytes)`                             | `Random.fillBytes(bytes)`                           |
| `currentClockForWait(false).schedule(work, 10)`                | `Clock.schedule(work, 10, { holdsProcess: false })` |
| `currentFileSystem().file.readText(path)`                      | no fix                                              |
| `currentRandom().fillWords(words)`, no such member on `Random` | no fix                                              |

The fix carries the import of the capability from the module that declares the function, through the same
helper the capability rules use. It offers none through more than one member, for `currentClockForWait` but a
schedule given exactly its work and delay, where the capability's name means something else at the call, where a
comment sits inside the callee, in a script, and in a `.cjs` or `.cts` file, CommonJS by its extension, where the
import can't go. The rule's doc comment carries each case.

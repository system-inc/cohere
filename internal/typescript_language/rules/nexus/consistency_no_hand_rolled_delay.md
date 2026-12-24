# `nexus/consistency-no-hand-rolled-delay`

|                        |                                                                                                   |
| ---------------------- | ------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes** (option C of the `no-promise-executor-return` ruling, 2026-10-01: every sleep is `delay`) |
| Measured precision     | every finding read by hand was true                                                               |
| Plugin                 | cohere-native, `nexus`                                                                            |
| Auto-fixable           | no                                                                                                |
| Needs type information | no                                                                                                |

## Name

`consistency-` because the judgment is one spelling for one act, and `no-hand-rolled-delay` because
what is reported is a reimplementation of a named primitive. The review's working name was
`prefer-nexus-delay`; the nexus rules here are named for what they forbid.

## What it checks

`new Promise(executor)` whose executor does nothing but resolve after a timer, in favour of
`await delay(milliseconds)` from `@nexus/source/coordination/Delay`. Every condition must hold, and
each one is a way the promise could be doing something `delay` does not:

1. Callee is the identifier `Promise`, with exactly one argument (type arguments allowed).
2. The executor is an arrow or function expression with one or two plain identifier parameters; a
   second (`reject`) only when the body never mentions it. A rest parameter does not count.
3. The body is only the timer call: an expression body, or a block of one expression statement or
   one `return`.
4. The timer is `setTimeout`, `globalThis.setTimeout` or `window.setTimeout` (no optional chain:
   `window?.setTimeout` never settles where `window` is undefined), with exactly two arguments.
5. The callback is `resolve` itself, or a parameterless function whose whole body is `resolve()`
   with no arguments.

## The definition of `delay` is not a use

`delay` is written in this shape, and it does not report, with no path or name in the rule. A
promise that is the whole body of a function (its single `return`, or an arrow's expression body)
and whose duration is a bare reference to one of that function's own parameters is the definition
of a delay primitive. A fixed duration, a computed duration, a conditional return or any other
statement in the function makes it a use and it reports.

What this leaves unreported is a second definition elsewhere
(`function sleep(ms) { return new Promise(...) }`), a duplicate helper whose callers already read as
a named wait.

## Silent on purpose

- A timer kept for `clearTimeout`, in a wait that resolves early on a reply.
- A timer used as a fallback beside `close()`.
- A timeout that rejects, which is no wait.
- A cancellable wait that stores its timer and `resolve` so `cancel()` can cut it short.
- A test that resolves with a value after a timer.
- The definition of `delay` itself.

Each shape is a must-stay-silent fixture. A promise held in a variable to race it later still
reports, since it is `delay(...)` all the same.

## Divergence from ESLint

None to record in `internal/differential/acknowledged.go`: ESLint has no rule of this name.
`no-promise-executor-return` stays on; it catches a different bug, an executor that returns a value,
and of these shapes it reports only the one with an expression body.

## Not auto-fixable

The rewrite needs an import whose path depends on the file's package (Nexus imports `delay`
relatively), and the replacement resolves `void` where the original may be typed or used as a value.

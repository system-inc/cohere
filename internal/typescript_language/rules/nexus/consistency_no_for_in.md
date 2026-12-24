# `nexus/consistency-no-for-in`

|                        |                                                                  |
| ---------------------- | ---------------------------------------------------------------- |
| **Recommendation**     | **Yes**, in place of `guard-for-in` (one loop shape for objects) |
| Measured precision     | true by definition: every `for...in` is the shape being retired  |
| Plugin                 | cohere-native, `nexus`                                           |
| Auto-fixable           | no                                                               |
| Needs type information | no                                                               |

## What it checks

Every `for...in` statement. Write `for (const [key, value] of Object.entries(object))`, or
`for (const key of Object.keys(object))` when only the key matters. The `in` operator, `for...of`
and `for await...of` are not reported.

## Why it replaces `guard-for-in`

`guard-for-in` asks each `for...in` to open with an `if`, and cannot tell a guard from any other
`if`: a loop that opens with `if (key === 'parent') continue;` passes upstream
and still visits inherited keys. `Object.entries` and `Object.keys` return own enumerable
string keys, which is what a correctly guarded loop computes, so the replacement has the guard built
in, and it removes the `key as keyof typeof object` casts these loops carry to read the value.

## Divergence from ESLint

None to record in `internal/differential/acknowledged.go`: ESLint has no rule of this name, so there
is no shared rule for the two to disagree on. It is stricter than `guard-for-in` by design (it also
reports loops `guard-for-in` accepts as guarded), which the parity doctrine allows, and
`guard-for-in` is off in our sets so one loop is not judged by two rules that ask for different
repairs.

## Reported here and accepted by `guard-for-in`

A loop whose body is a single `if`, such as an `Object.hasOwn` guard, and one opening with a `continue`
that is not a guard. Each is a fixture in `consistency_no_for_in_test.go`, beside the unguarded loops both
rules report.

## Not auto-fixable

Choosing `Object.keys` or `Object.entries`, renaming the value reads in the body, and the rare loop
whose object has an enumerable prototype property (where `Object.keys` visits fewer keys) are the
author's call.

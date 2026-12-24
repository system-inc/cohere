# `nexus/correctness-no-identical-branches`

|                        |                                                                            |
| ---------------------- | -------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error`                                                        |
| Measured precision     | every finding read was true: the condition chooses nothing                 |
| Plugin                 | cohere-native, `nexus`                                                     |
| Auto-fixable           | no                                                                         |
| Needs type information | yes, for the narrowing guard; without a checker the rule registers nothing |

## What it checks

A ternary, or an `if` with an `else`, whose branches are the same code, so the condition is silently
ignored. The rule's doc comment carries the precise version: structural equality with whitespace and
comments ignored, the `else if` chain judged from its last `if`, and the type guard that keeps
`typeof v === 'string' ? format(v) : format(v)` silent when the two calls resolve different overloads.

## Where it came from

`isExpress ? 'air' : 'air'`, a flag that did nothing in either of the request builders it was handed
to (`#d5ryqgk`). Found independently by two research passes of the new-rules sweep (`#tevhg3f`),
built as `#052jffy`.

## What the findings look like

| Shape                                                                                           | Reading                                                                    |
| ----------------------------------------------------------------------------------------------- | -------------------------------------------------------------------------- |
| `isExpress ? 'air' : 'air'`                                                                     | **Bug.** The flag is ignored; the false side was meant to be another value |
| `source === 'archive' ? '/loans' : '/loans'`                                                    | Dead condition, possibly a bug: one side may have been meant to differ     |
| `Number.isInteger(count) ? count.toString() : count.toString()`                                 | Possibly a bug: the false side may have meant a fixed precision            |
| `isOpen ? 'Open' : 'Open'`                                                                      | Dead condition                                                             |
| `isCommon ? '' : ''`                                                                            | A class name that was never written                                        |
| `if(isToday) { ... } else { ... }`, the same lines in each                                      | Dead condition                                                             |
| The last three arms of an `else if` chain set the same index                                    | Two conditions ignored; reported from the first of the three               |
| `typeof loan.dueAt === 'number' ? new Date(...) : new Date(...)`, where the field is a `string` | The first branch is `never`, so the test decides nothing (a fixture)       |
| `node.type === ImportDeclaration ? node.source : node.source`                                   | Dead condition; merging compiles (a fixture)                               |

## Declined, by measurement

**`switch`** is not covered (the doc comment gives the reason). A throwaway probe reporting a `switch`
with a `default` whose every non-empty case is token-identical once a trailing `break` is dropped
fired on a planted case and found none in three projects.

## Verification

- Fixtures both ways: the two request builders before (2 findings) and after (silent), 20
  firing shapes, 19 silent shapes, and the JSX text pair.
- Mutation check, each mutant through `go test -overlay` and each killed: the type guard, the
  between-children token gap, the empty-branch skip, `never` matching anything, the `else if`
  widening, leaves compared as written, the spread-argument type, and the intrinsic-JSX skip.

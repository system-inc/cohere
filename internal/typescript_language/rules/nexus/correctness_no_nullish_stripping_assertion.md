# `nexus/correctness-no-nullish-stripping-assertion`

|                        |                                                                                                                                                                                                                        |
| ---------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error`                                                                                                                                                                                                    |
| Measured precision     | true by construction: in each finding, the checker's type for the asserted expression holds `undefined` or `null` and the asserted type cannot. One in front of a `??` fallback is harmless for the `undefined` itself |
| Plugin                 | cohere-native, `nexus`                                                                                                                                                                                                 |
| Auto-fixable           | no                                                                                                                                                                                                                     |
| Needs type information | yes; without a checker the rule registers nothing                                                                                                                                                                      |

## What it checks

`x as T` (and `<T>x`) where the type of `x` at the assertion, after narrowing, is a union holding
`undefined` or `null` beside at least one other constituent, and `T` has no constituent that could be
nullish. It is the zero-`!` ruling (`@typescript-eslint/no-non-null-assertion`, at error) applied to
the other spelling: `x as T` makes the same unchecked presence claim `x!` does.

## The partition with `@typescript-eslint/non-nullable-type-assertion-style`

That rule owns the **pure removal**: an assertion whose asserted constituents are exactly the original's
non-nullish constituents, by type identity (`maybe as string` over `string | undefined`). This rule
declines exactly that case, using the style rule's own predicate (`isSameTypeWithoutNullish`, copied
because it is unexported), so the two never report the same cast. A test runs both rules on the same
casts and asserts each reports only its own.

The style rule is **off** in our sets. Its message tells the author to write `!`, which
`no-non-null-assertion` bans, so if it is ever turned on its message needs to change.

## Where it came from

The cross-language pass of the new-rules sweep (`#tevhg3f`, after clippy `unwrap_used` and Kotlin `!!`),
built as `#c3afxe9`. The fixtures model three of its sites, before and after, in their own domains:

- A report command's day-count flag read through `parseInt(flag as string, 10)`, a bug: the command's own
  parser stored the space form of the flag as `true`, so `parseInt(true)` was NaN and the default silently
  won. Modeled as a weather report's hour window, fixed with `numberFlag`.
- A `typeof value === 'object'` test followed by `value as Record<string, unknown>`. Since
  `typeof null === 'object'`, a null setting passes as a record. An outer read guarded with truthiness is
  the silent counterpart in the same fixture. Modeled as a library catalog's shelving settings.
- `event.target as HTMLElement` over `EventTarget | null` in a dialog's focus handler. Fixed with
  `instanceof`.

## What it declines

- the pure removal (the style rule's)
- `any` / `unknown` originals, and `any` / `unknown` / `void` targets
- an all-nullish original (`null as ResponseType`, `undefined as 'Ready'`): a placeholder, not a strip
- `as never`: an escape hatch like `as any`; `no-unsafe-type-assertion` owns it
- a generic target whose constraint could be nullish, or that has none (`source.get(key) as ValueType`)
- `void` in the original: a result to ignore, not an absent one
- an assignment target, `(holder.value as string) = 'x'`
- `as const` (no guard needed: the asserted type is the expression's own, so it keeps the nullish)

It **reports** `(x as T) ?? fallback` and `(x as T) || fallback`, though the fallback catches the
`undefined` at runtime. That matches our `!` contract (`x! ?? y` is an error under
`no-non-null-asserted-nullish-coalescing`), and the cast makes the fallback look dead to the
compiler. Declining it would also be exact and would drop about a third of the findings (the
`|| default` flag reads in command lines and components); that is a judgment for the Square.

## A row read from a database

A row typed `Record<string, unknown>` holds `unknown`, which is not this rule's, so a plain
`row.column as number` is silent. `row.column === null ? null : (row.column as number)` reports for
a narrower reason: the test narrows `unknown` to `{} | undefined` on the other branch, and the cast
drops that `undefined`.

## Verification

- 6 modeled-site tests (3 before, 3 after), 12 firing shapes, 23 silent shapes, 7 partition cases run
  against both rules: 51 passing subtests.
- Mutation sweep, each mutant a copy through `go test -overlay`, all 10 killed: pure-removal exclusion
  removed, original-has-nullish removed, all-nullish decline removed, asserted-side test removed,
  `never` decline removed, assignment-target decline removed, instantiable branch removed,
  unconstrained-answers-nullish flipped, `void` target removed, `any`/`unknown` target removed.

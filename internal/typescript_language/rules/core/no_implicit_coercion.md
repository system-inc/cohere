# `no-implicit-coercion`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Maybe**     |
| Plugin                 | `eslint core` |
| Auto-fixable           | yes           |
| Needs type information | no            |

## What it checks

Disallow shorthand type conversions

## Where cohere is deliberately quieter than ESLint

Upstream's `isNumeric` is syntactic (a numeric literal, or a call to `Number`, `parseInt` or
`parseFloat`), so `1 * scale` reports and recommends `Number(scale)` even when `scale` is already a
`number`. Nothing is coerced, and the advice converts nothing. cohere asks the checker
(`noImplicitCoercionIsAlready`) and stays silent on the four number arms (`+x`, `-(-x)`, `1 * x`,
`x - 0`) when every union constituent of the operand's type, read through a type parameter's
constraint, is number-like (an intersection counts when any part is, so branded numbers qualify). On
`-(-x)` a bigint qualifies too, since that is an identity on a bigint; `+x`, `1 * x` and `x - 0` on a
bigint are compile errors and runtime TypeErrors and keep reporting. `any`, `unknown`,
`number | undefined` and strings keep reporting.

The string and boolean arms ask the same question (#vsy2eym). `"" + s`, `s + ""` and `s += ""` are
silent when `s` is already string-like (a template literal type counts), and `!!b` is silent when `b`
is already boolean-like: `String(s)` and `Boolean(b)` convert nothing, so ESLint's advice is wrong
there. Measured on ESLint 10.8.1, which reports all five shapes. `string | undefined`,
`boolean | null`, a number, `any` and `unknown` keep reporting.

On the number arms the shape that goes silent is one times a number assigned to a property, or
one-point-zero times a number in a declaration, the factor typed `number` in each. No case in
ESLint's 141-case corpus moved. On the string and boolean arms it is `!!` on a field a schema types
as boolean.

Fixtures: `TestNoImplicitCoercionIsSilentWhenNothingIsCoerced` in `no_implicit_coercion_test.go`,
twelve silent rows (both shapes of the number arms, each arm on a number, literal unions, a branded
number, a numeric enum, `-(-big)`, a constrained type parameter, a non-null-asserted number) and
twelve reporting controls, then seven string and boolean silent rows and seven reporting controls.
Such a site is best written as the bare factor, which says the same thing and which neither linter
reports (#cn8sthd).

## Why this recommendation

Stylistic. Small enough to adopt if we want the convention, not urgent if we do not.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

cohere's fix differs from ESLint's where ESLint's breaks the build. TypeScript narrows a reference through
`!!x` and through a comparison, aliased into a const or not, and never through a call, so `Boolean(x)` can
turn compiling code into TS18048: `!!label && label.length` and `!!value && /.../.test(value)` are that shape.
So cohere writes `x !== undefined`, `x !== null`, or both when the type is nullish plus values that are never
falsy, keeps `Boolean(x)` where narrowing changes nothing (a call, a `string`, an object), and declines the
fix, reporting with a suggestion, when the type also holds `0`, `''` or `false` and no comparison means `!!x`.
A `label` typed `string | undefined` and a `value` typed `string | null` are both the declined case.

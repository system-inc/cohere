# `no-unused-vars`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **No**        |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Disallow unused variables

## Deliberate divergence: a decorated class or parameter is used

A class declaration or a parameter that carries a decorator is never reported, whatever reads its
name. The decorator runs when the class is defined, with the class (or the parameter's index) as its
argument, so deleting the declaration changes what runs. By @system_cohere's ruling of 2026-10-03
(#ynneze5), from Base's tests, which declare a class only so its decorators register (11 sites) or a
parameter only so a parameter decorator records it (7 sites). typescript-eslint 8.67 has no decorator
handling here and reports both. The exemption is the decorator itself, never a naming convention, so
`argsIgnorePattern` stays unset. A decorator on a member does not make its class used. The fixture is
`TestNoUnusedVarsTreatsADecoratedClassOrParameterAsUsed`.

## Deliberate divergence: a probe under `@ts-expect-error` is used

A variable that a `@ts-expect-error` directive covers is never reported. It is a compile-time probe:
it exists so the compiler reports the error the directive expects, and nothing is meant to read it.

    // @ts-expect-error a read-only view lacks the write surface
    const reverse: FullInterface = readOnly;

Deleting it deletes the assertion, and the directive, with nothing left to expect, then fails the
build. By @system_cohere's ruling on #nr5nnna (G8, #gqndkah), from a test that a read-only view
can't be assigned to a writable one. typescript-eslint 8.74 reports it, measured. The directive
covers the name's line as the compiler reads it, from the line above, past blank lines and `//`
comment lines. A `@ts-ignore`, which asserts nothing, a function or a parameter under the directive,
and a second binding a line further down still report. The fixture is
`TestNoUnusedVariablesLeavesAProbeUnderExpectError`.

## Why this recommendation

It is a correctness rule, but `@typescript-eslint/no-unused-vars` is already on, so this one would report every site twice, and a disable comment for the typed rule would not match it.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Strong No** to **No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

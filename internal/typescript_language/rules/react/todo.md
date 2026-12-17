# `react-hooks/todo`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Strong No** |
| Violations in ahra     | **61**        |
| Plugin                 | `react-hooks` |
| Auto-fixable           | yes           |
| Needs type information | no            |

## What it checks

Unimplemented features

## Why this recommendation

Its own description is 'Unimplemented features': it reports the constructs React Compiler has not implemented yet,
its `Todo` category, and each one is a function the compiler gives up on.

This page used to say those hits carry no action for us. That was this domain's review judgment, and #7c2y6ad
reversed it: a component the compiler skips goes quietly unoptimized, and that is worth seeing. So the bailouts are
now modelled, but not by this rule. The port reads them as part of its compiled-or-bailed verdict
(`FindCompilerBailouts` in `ecmascript/high_level_intermediate_representation/compiler_bailouts.go`, ported from
babel-plugin-react-compiler 1.0.0's own conditions), and `structure/react-component-no-compiler-bailout`, the rule
a later unit of #7c2y6ad adds, reports each one with the compiler's reason (#4b337jk owns that shape). This rule
stays off, so a bailout is one finding, never two.

> Reviewed against real violation sites and the house conventions in `CLAUDE.md`,
> which moved this from **No** to **Strong No**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Auto-fixable. `eslint --fix` rewrites these, so the cleanup is a command plus a review of the diff.

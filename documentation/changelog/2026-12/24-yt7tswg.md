A rule no longer judges by a type TypeScript gave up on (#yt7tswg). The checker stops working a type out when it costs
too much, nests too deep, leads back to itself or makes too large a union or tuple, and answers `any` in its place, or
"no" for two types too costly to compare. A rule heard that as the truth, and one file with such types could leave every
rule after it hearing `any` for types that weren't, on a project with no error, so findings went missing and nothing
said so. Each rule now has the checker's whole allowance at every question. One that still asks too much is stopped on
that file, and the file's other rules run. The run names the rule and the file under `--verbose`, counts them on its
footer, and lists them as `rulesStopped` in `--json`. What to do: give a step of the type a name of its own, most often
in a long chain of calls on a schema, or split a very long function.

A type error that two files share is no longer lost when you fix the first of them (#yt7tswg). TypeScript says that a
type is too deep, or its union too large (TS2589, TS2590, TS2615, TS2799, TS5114, TS5115), once, in the first file that
uses it. Where one checker checked both files, the second was kept as clean, so once the first was fixed alone, `cohere`
passed over an error that `cohere --no-cache` reported. Files that import each other are often on one checker. A run in
which the checker gives up now keeps nothing for the next.

A project that covers such an error with `@ts-expect-error` stays green, since no rule is stopped for an error the
project expects, nor for a type in a file whose type errors it asks not to hear: one that says `@ts-nocheck`, JavaScript
it doesn't have checked, and any file under `noCheck`. Three things change for it (#yt7tswg). It is checked whole every
time a file changes, which `--verbose` says with the file's name, and `--json` as `notKeptReason`. The footer counts the
files whose types ran out, `typesRanOut` in `--json`, since a rule that read one was answered `any` and may have missed
something. And a fix from any rule that asks the type checker, `prefer-const` among them, is held there with the reason
beside its finding, while a fix of syntax alone is still made.

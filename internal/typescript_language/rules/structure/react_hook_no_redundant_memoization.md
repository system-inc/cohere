# `structure/react-hook-no-redundant-memoization`

|                        |                                                                                    |
| ---------------------- | ---------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `react` beside the other `structure/react-*` rules (#7c2y6ad) |
| Findings               | 250 in www, 263 in ahra, 114 in www-connected-app, 0 in api, on 2026-12-19         |
| Plugin                 | cohere-native, `structure`                                                         |
| Auto-fixable           | yes, every finding: a redundant memo with no fix for its shape is a note           |
| Needs type information | yes, the compiler's verdict reads every function through the checker               |

## What it checks

Inside a component or hook React Compiler compiles, a `useMemo` or `useCallback` is often redundant: written without
it, the component compiles to the same code. This rule reports such a memo at its hook and unwraps it:
`useCallback(fn, deps)` becomes `fn`, and `useMemo(() => value, deps)`, or a factory whose body is one
`return value;`, becomes `value`.

It reports only where all three hold:

- `hir.Compilation` reads the function holding the call as Compiled, through the project's own next.config.
- Every default-on validator ran clean on it, which is part of what Compiled means.
- `hir.UnwrapPreservesMemoization` reads Identical: unwrapped, the same scopes check the same dependencies and hold the
  same code.

A memo whose unwrap changes what the compiler memoizes, such as `useMemo(() => Clock.nowAsDate(), [])`, is
load-bearing, and the rule says nothing.

## Decisions

**Never a finding without a fix.** A redundant memo whose shape the fixer doesn't take is a note,
`redundant, with no fix: <why>`, counted per reason. The shapes with no fix in this cut: a factory with any other block
body (hoisting its statements needs a check that their names collide with nothing), type arguments or a factory's
return type where the call doesn't initialize an unannotated `const` the type can move to, a value whose type would
change (`useMemo(() => 'light', [])` is `string`, `'light'` the literal), an object literal landing where TypeScript
checks it for excess properties, a dependency other than a name or a property read, and a comment the unwrap would
drop. Pinned by `a block body`, `a type argument with no unannotated const to move to` and `a value whose type would
narrow`.

**Gaps are named, never reported.** An Undecided compilation, an Undecided unwrap and a SameChecks unwrap are sites the
rule couldn't settle, each named with its reason as a compilation-undecided site, so `--verbose` and `--json` list
them. SameChecks keeps every cache check and changes only code the memo kept alive, but the port can't yet tell it
from Identical reliably. Pinned by `an undecided unwrap`, `an undecided compilation` and `a SameChecks unwrap`.

**One memo per function per pass.** Unwrapping one memo can change what the compiler does with another in the same
function, so each fix retains the whole compiled function, and the fix pass applies one of them. The rule needs the
type checker, so it proposes on a run's first pass only, and the next memo is unwrapped on the next run, judged
against the code that landed. Pinned by `two memos in one component, one per pass` and `two memos read off React in
one component, one per pass`.

**The import goes with the last memo reading it.** A `useMemo` or `useCallback` import nothing else reads is removed
in the same fix as the unwrap, so the two land together or not at all. Where every other reading of the import is a
memo this rule unwraps too, each of those fixes retains the import, so they land one per run and the last removes it.
Pinned by `two components reading one import` and `a redundant memo beside a load-bearing one`.

**Type arguments move to the declaration.** `const scale = useMemo<number>(() => ...)` becomes
`const scale: number = ...`, and so does a factory's return type.

## Known limits

The rule trusts `hir.Compilation` and `hir.UnwrapPreservesMemoization`, and inherits their limits: only infer mode is
modelled, upstream's `Invariant` bailouts are gaps, and three unwrap paths the port can't follow read Undecided until
#qgzpt6a retires them. The type check compares the types the checker prints, so two types printed alike are taken as
the same.

## Census

Run on 2026-12-19 against the main it branches from, every rule: this rule's findings are the only ones that move.

| Tree              | Findings, each with its fix | Gaps named | Redundant, with no fix |
| ----------------- | --------------------------- | ---------- | ---------------------- |
| www               | 250                         | 44         | 93                     |
| ahra              | 263                         | 55         | 66                     |
| www-connected-app | 114                         | 27         | 52                     |
| api with Base     | 0, the compiler is off      | 0          | 0                      |

Every gap is an Undecided unwrap, most of them the array-callback path #qgzpt6a retires. The most common shape with no
fix is a block body.

The fixer, run on a copy of www until a pass changed nothing, made 244 unwraps over 9 runs, and every pass's tree
type-checked. Each changed file was compiled by babel-plugin-react-compiler 1.0.0 before and after: 240 compile to the
same code, and 4 don't, so the turn-on is held by #7c2y6ad's ruling until each is settled. Two are a memo of an
optional chain's `map` that upstream stops memoizing once unwrapped, one keeps only a dependency's optional chain as a
statement (upstream's SameChecks), and one is a hook upstream gives up on for a hook called in a function the memo
returns, which the port reads as compiled.

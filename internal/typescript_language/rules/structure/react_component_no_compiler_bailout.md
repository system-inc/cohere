# `structure/react-component-no-compiler-bailout`

|                        |                                                                                    |
| ---------------------- | ---------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `react` beside the other `structure/react-*` rules (#7c2y6ad) |
| Findings               | 72 in www, 53 in ahra, 0 in api and in Structure alone, on 2026-12-18              |
| Plugin                 | cohere-native, `structure`                                                         |
| Auto-fixable           | no, deliberately (a rewrite changes what the function does)                        |
| Needs type information | yes, the compiler's verdict reads every function through the checker               |

## What it checks

React Compiler compiles a component or hook whole or not at all. A function it gives up on renders with none of the
memoization the compiler would add, and the build passes without a word. This rule reports such a function at its
name, with the compiler's own reason and the line it points at.

The verdict is `hir.Compilation`'s, read through the project's own next.config, which keeps the reasons of the
earliest stage upstream's pipeline reaches, as upstream does. Reported:

- `compilerTodo`: a construct the compiler hasn't implemented, upstream's `Todo` category: a `try` with a `finally`
  or without a `catch`, a `throw` or a conditional inside a `try`, a computed object key, `||=` and `??=`, a tagged
  template with interpolations, a getter, `import()`, an update of a variable a closure captures, `var`, and the
  rest of BuildHIR's list.
- `compilerOptOut`: a `'use no memo'` or `'use no forget'` directive, in the function or at the top of its module.
- `compilerSuppression`: a comment turning off `react-hooks/exhaustive-deps` or `react-hooks/rules-of-hooks`, which
  tells the compiler the code may break the rules it relies on.

## Decisions

**One owner per bailout (#4b337jk).** A bailout a default-on validator causes, Hooks, Refs, Immutability and the
rest, is already an error under that validator's react-hooks rule. This rule records it as covered, a note
`bailout covered by <rule>` for each function bailing for it, and never reports it a second time. A function bailing
for both kinds is reported for its own kinds alone. Pinned by `a validator's bailout, covered by its rule`, `two
validator bailouts in a file, each covered` and `an opt-out beside a validator's bailout`.

**Undecided is a gap, never a finding.** Where the port can't tell, an `Invariant` shape upstream raises, a construct
the lowering doesn't model, a callback handed to `memo` or `forwardRef`, the function is named as a compilation gap
with the verdict's reason, so `--verbose` and `--json` list it. Pinned by `an undecided verdict` and `a memo
callback`.

**Silent where the compiler never runs.** With the compiler off, no next.config or `reactCompiler: false`, and in a
file importing `server-only`, there is no verdict and no note. A module only server components import is silent too:
next_configuration reads one file and calls it On, while Next compiles such a module only for the server, where the
compiler never runs. `ServerComponentsOnly` answers it from the program's import graph: an App Router entry, or
middleware or instrumentation, reaches the module, and no `'use client'` file or Pages Router page does. A module
both reach is reported. Pinned by `a module only a server component imports`, `a server component page` and `a
module a server component and a client component import`.

## Known limits

The import graph counts an import whose bindings are only used as types, unless it is written `import type`, so a
module a client file imports that way reads as in the browser's bundle and is judged. That errs toward a finding the
compiler wouldn't make there, never toward silence. Only infer mode is modelled; `annotation` and `all` leave every
function undecided. Upstream's `Invariant` bailouts are gaps, not findings.

## Census

Run on 2026-12-18 against the main it stacks on, every rule: this rule's findings are the only ones that move.

| Tree                      | Findings | Upstream's Todo, suppression and opt-out bailouts |
| ------------------------- | -------- | ------------------------------------------------- |
| www, its own files        | 32       | 32                                                |
| www's copy of Structure   | 40       | 40                                                |
| ahra/app                  | 23       | 24, one a server component page                   |
| ahra's Structure          | 30       | 30                                                |
| api with Base             | 0        | the compiler is off                               |
| Structure as its own root | 0        | no next.config, so the compiler is off            |

Each finding was joined to babel-plugin-react-compiler 1.0.0 run on the same files with Next's options: all 125
sit in a function upstream bails on for the kind reported, and each `Todo` finding names exactly upstream's reasons.
The one bailout left unreported is `app/(os-layout)/os/skills/page.tsx` in ahra, a server component page, which Next
never compiles. www and api ran under an empty settings file, since both refuse their own Cohere.ts over a nested
repository's override.

# `no-use-before-define`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Maybe**     |
| Violations in ahra     | **787**       |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Disallow the use of variables before they are defined

## Why this recommendation

Catches a defect rather than a preference, but the volume means it needs a plan rather than a switch.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, which is what makes the count in the table above the real cost.

## Where cohere is deliberately quieter than ESLint

ESLint reports every forward reference its options cover. cohere leaves one alone when no ordering of
the file could remove it and it cannot run before its target exists (`use_before_define_cycles.go`).
It has to be part of a cycle among the statements of one block: the declaration it names reaches back,
directly or through other statements, to the statement holding the reference, so whichever is written
first refers forward. And one of these has to hold:

- The target is a function declaration, which is initialized with its body before anything in the
  block runs.
- The reference sits in a nullary arrow or function passed straight to a decorator
  (`@OrmOneToMany(() => Post)`), which the decorator calls after both classes exist.
- The target is a class declaration, the reference sits in a function or method body or a parameter
  default, and nothing the block evaluates before the class is defined can call anything
  (`use_before_define_class_waits.go`). A class is in its temporal dead zone until its declaration has
  run, and a function body runs only when called, so with no call above the class nothing can run the
  body early. What runs above the class is every statement above it and the class's own decorators,
  `extends` expression, computed member names, static initializers and static blocks. Each has to
  evaluate only literals, names, function and class definitions, object and array literals of those,
  type assertions and operations on literals. A call to anything, `new`, a tagged template, `await`,
  `yield`, a decorator, a property read or write, a spread, destructuring, a template with
  substitutions, arithmetic on a name, or a statement other than a declaration or an expression ends
  the exemption: each can run code, through a getter or a conversion if not a call, and knowing that a
  call never reaches the body would take a call graph. The block is a file, a block or a namespace
  body, never a case clause, which an earlier clause can fall into.

ESLint's `classes: false` exempts every class read from a nested function without asking whether
anything calls it early. cohere keeps `classes: true` and exempts only the reads that cannot run early.

The class arm made three sites pass: nexus's `BaseSchema.ts`, whose `optional()` and `nullable()`
construct `OptionalSchema` and `NullableSchema`, which extend `BaseSchema` and so sit below it, and
ahra's `MindRuntimeSupervisor.ts`, whose `startMindRuntimeSupervisor()` constructs `MindRuntimeSupervisor`,
a class that reaches back to it through the functions it calls. Nothing else in ahra moved. Fixtures:
`no_use_before_define_cycle_test.go` and `no_use_before_define_class_waits_test.go`, where each silent
shape follows the look-alike that still reports.

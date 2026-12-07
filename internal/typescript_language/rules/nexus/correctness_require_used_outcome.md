# `nexus/correctness-require-used-outcome`

|                        |                                                                                                                       |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes, on at `error` in the typescript set.** The house fixes forward, in the bump that takes the release carrying it |
| Findings               | **ahra 30** (measured 2026-12-07): 28 statements, 1 `void`, 1 field read, 0 void callbacks, 0 bindings                |
| Measured precision     | 30 of 30 true: each drops a value whose type is an outcome union, and none of them reads that outcome                 |
| Plugin                 | cohere-native, `nexus`                                                                                                |
| Auto-fixable           | no                                                                                                                    |
| Needs type information | yes, to read the call's type, an arrow's contextual type and the binding a reference reads                            |

## What it checks

A call whose value is an outcome, where nothing reads its `outcome`. An outcome is read from the type, never a
name: after unwrapping one `Promise`, a union of two or more object arms (`undefined` and `null` set aside),
each with an `outcome` property typed as one string literal, naming at least two literals. Nexus's
`FileSystemResultType` is one, and so is every other spelling the house uses.

Dropped, under three messages, each at the call:

| Shape         | Examples                                                                                                    |
| ------------- | ----------------------------------------------------------------------------------------------------------- |
| Statement     | `File.remove(path);`, `await removeLater(path);`, `File.remove?.(path);`, `void File.remove(path);`         |
| Void callback | `paths.forEach(path => File.remove(path))`, any concise arrow whose contextual return type is or holds void |
| Never read    | a binding never read, or read only for other fields; `File.remove(path).removed`; `const { removed } = ...` |

Used: `.outcome` or `['outcome']` on the value or a binding of it, a destructure taking `outcome` or a rest,
the whole value passed, returned, thrown, spread or assigned onward, and an exported binding. `void` is not an
opt-out: setting an outcome aside is a `cohere-disable-next-line` with its reason. The doc comment carries the
declined shapes (outcomes inside containers, a binding written twice, a block-bodied callback returning one).

## Where it came from

Kirk's word on 2026-12-07 (`#yyrmwwf`): a rule like Rust's `#[must_use]`, for outcomes. TypeScript refuses a
read of a field only one arm carries before the outcome is checked, but lets the whole value be dropped. Nexus's
File and Directory return outcomes rather than throwing, so a dropped outcome is a swallowed error.

It reports every shape the house's first outcome rule did, which knew Nexus's five JSON and package.json outcome
types by name (`#1vf0qwd`), and those cases are among its fixtures. That rule offered `void` as its opt-out, so a
`void` before an outcome call, correct by it, is a finding here.

## The census

On ahra, 30 findings, all read. Most are `await run.pass()`-style steps in loom's tests whose outcome the test
never asserts. The rest: `flagTaskAsIntent` in the wisdom throne, whose comment says a tag failure is logged
but whose `TaskNotFound` arm is dropped and only a throw is caught; `Directory.remove` in a steward check's
`finally`; four `postCompletionGesture` calls in the wisdom controls; `readAndSay` before four rethrows in
loom's gap check; a `void restoreServicesRestartManifest(...)`; and one call in a test read through a cast to
one arm (`(answered('Golem') as { reading }).reading`) after a twin call's outcome was checked. The one `void`
is the only one in ahra before an outcome call; none is before one of the five JSON producers. CPU 200ms over
6281 files, 1.2% of rule CPU.

## Verification

- 75 fixtures, each pinned to its message id and the call's text: 25 silent (every use above, the arrow
  returning to a generic caller or with no contextual type, a contextual return of `unknown`, a single object
  with an `outcome` alone or beside `undefined`, two arms naming one outcome, a union on `kind`), 8 statements, 4 void callbacks and 9 never read; and Nexus's JSON
  outcomes, four weather station saves before (reported) and after their fix (silent), 13 dropped shapes (each
  producer, a wrapper inferred or async, a method, an optional call, a wider union, a loop and a branch, a `void`,
  a project's own alias) and 8 silent ones.
- Mutants, each red by name: accepting any union of objects (`a union discriminated on kind`); treating a
  void-context arrow body as used (the four void callbacks, and `a binding read only in a void callback`);
  counting any read of a binding as used (`a binding read only for another field`, and its element-access twin);
  lowering the bounds to one arm and one literal (`a single object with an outcome beside undefined`, `two arms
naming one outcome`).

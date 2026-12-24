# `@typescript-eslint/prefer-nullish-coalescing`

|                        |                                    |
| ---------------------- | ---------------------------------- |
| **Recommendation**     | **Yes**                            |
| Plugin                 | `@typescript-eslint`               |
| Auto-fixable           | no (a suggestion on every finding) |
| Needs type information | yes                                |

## What it checks

Enforce using the nullish coalescing operator instead of logical assignments or chaining. Three
shapes, each reported where upstream anchors it:

- **`||` and `||=` on a nullable left side** (`preferNullishOverOr`), at the operator. `a || b`
  falls through on every falsy value, so an empty string, a zero and a false take the right side
  along with null and undefined. `ignoreConditionalTests` defaults to true, so a `||` inside an
  `if`, loop or ternary test is not reported.
- **A ternary that tests its subject for null or undefined and returns it** (`preferNullishOverTernary`),
  at the whole ternary: `a !== null && a !== undefined ? a : b`, `a == null ? b : a`, `a ? a : b`. A
  test that rules out only one of null and undefined strictly is reported when the type cannot hold
  the other. Off with `ignoreTernaryTests`.
- **An `if` with no `else` whose body is one assignment to the subject it tested**
  (`preferNullishOverAssignment`), at the whole `if`: `if (a == null) a = b;` suggests `a ??= b;`,
  carrying any comments in the body out with it. Off with `ignoreIfStatements`.

The whole-file `noStrictNullCheck` complaint is not implemented. It needs a program compiled without
`strictNullChecks`, which no tree we lint has.

## Where cohere is deliberately quieter than ESLint

The `if` check is silent inside a function React Compiler compiles, decided by the same
`IsInsideComponentOrHook` that `logical-assignment-operators` and the react rules use. Its repair is
`??=`, and babel-plugin-react-compiler 1.0.0 refuses every logical assignment shorthand
(`Handle ??= operators in AssignmentExpression`), so the suggestion costs the whole component or
hook its compilation. Components that took it each went from CompileSuccess to CompileError on one
`??=`, and compiled again in the long form (#cn8sthd). `logical-assignment-operators` already stays
silent there, so without this gate the two rules would pull one site in opposite directions.

The option is ours, `reactCompiler`, on by default because every tree we lint runs the compiler; a
project without it sets `{"reactCompiler": false}`. The ternary and `||` checks are not gated: `??` is
an expression the compiler lowers, and a `||=` was refused before any rewrite. Nexus's ESLint plugin
wraps this rule with the same gate.

## Why this recommendation

`??` says what the code means where the left side can be missing, and leaves the valid falsy values
alone. The ternary and `if` forms say the same thing at greater length, and name the subject twice,
so the two mentions can drift apart.

## Agreement with ESLint

ESLint with typescript-eslint 8.67.0 and cohere, with every check on, agreed on every ternary and
`if` finding in three projects, file by file, line and column.

## What fixing looks like

Not auto-fixable. Every finding carries a suggestion, `response.title ?? this.title`
and `cookies[name] ??= value;` among them. It is a suggestion because a truthiness ternary (`a ? a : b`)
changes meaning for a falsy non-nullish `a`, and the `if` form accepts any assignment operator in its
body, as upstream's does, so `if (!a) a += b` suggests `a ??= b`. Each site needs a reader.

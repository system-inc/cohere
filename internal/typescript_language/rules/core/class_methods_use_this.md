# `class-methods-use-this`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **No**        |
| Violations in ahra     | **194**       |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Enforce that class methods utilize `this`

## Where cohere differs from ESLint

cohere takes an option ESLint does not: `privateMembersOnly`, a boolean, off by default. Off, every verdict is ESLint's. On, only a member written private is judged, with TypeScript's `private` modifier or a `#` name, read from how the member is declared rather than from its name; a public or protected member is passed over, and a static member is exempt as it always is. `exceptMethods`, `ignoreOverrideMethods` and `ignoreClassesWithImplements` still apply to the private members left. ESLint's schema has no such property, so cohere accepts it through a declared extension (`option_schema.Extensions`), and any other unknown key in the element is still refused.

The reason is where the cleanup is safe. A private helper that never touches `this` is a plain function only its own class can reach, so it can leave the class without any caller noticing, while a public or protected member may be shaped by what callers or subclasses expect. `{ privateMembersOnly: true, ignoreOverrideMethods: true }` asks for those helpers alone.

## Why this recommendation

Stylistic with a cleanup cost that is not obviously worth the convention it buys.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, which is what makes the count in the table above the real cost.

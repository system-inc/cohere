# `@typescript-eslint/no-deprecated`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Strong Yes**       |
| Violations in ahra     | **54**               |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow using code marked as `@deprecated`

## Deliberate divergence: a use inside a deprecated declaration is not reported

A declaration that is itself `@deprecated` goes away with what it uses, so a deprecated function
calling another deprecated one is one removal, not two:

    /** @deprecated use newest */
    export function alsoOld(): number { return older(); }

typescript-eslint 8.74 reports `older` there, measured. By @system_cohere_lint's ruling on #2sa23cv
(#6ay6vrt). Every use inside the tagged declaration counts, at any depth: a deprecated class's
methods, a deprecated variable's initializer, a deprecated type alias. A use beside it, or in an
untagged sibling, still reports. The fixture is
`TestNoDeprecatedLeavesAUseInsideADeprecatedDeclaration`.

## Why this recommendation

Catches a defect rather than a preference, and the cleanup is small enough to do in one pass.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, which is what makes the count in the table above the real cost.

# `vars-on-top`

|                        |               |
| ---------------------- | ------------- |
| **Recommendation**     | **Yes**       |
| Violations in ahra     | none          |
| Plugin                 | `eslint core` |
| Auto-fixable           | no            |
| Needs type information | no            |

## What it checks

Require `var` declarations be placed at the top of their containing scope

## Deliberate divergence: an ambient `var` is never reported

A `var` in an ambient context, `declare var`, or any `var` inside `declare global`, `declare module` or
`declare namespace`, declares a name and runs nothing, so there is nothing to hoist. Inside
`declare global` it is the only way to type a `globalThis` property:

    export {};
    declare global {
        var BaseMetadata: { modules: string[] } | undefined;
    }

ESLint 10.16 with typescript-eslint 8.74's parser reports that `var`, measured. By @system_cohere's
ruling on #nr5nnna (G10, #6ay6vrt). A `var` in a plain `namespace`, which runs, is still judged. The
fixture is `TestVarDeclarationsOnTopLeavesAmbientDeclarations`.

## Why this recommendation

Stylistic, but the tree already satisfies it, so enabling costs nothing and prevents drift.

# `@typescript-eslint/no-unsafe-member-access`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Maybe**            |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow member access on a value with type `any`

## Why this recommendation

Most sampled sites are `.from`/`.toString` on the `Buffer: any` global injected by @cloudflare/workers-types, so the count measures a broken ambient type, not unsafe code.

> Reviewed against real violation sites and our conventions in `CLAUDE.md`,
> which moved this from **Yes** to **Maybe**. The first pass classified rules by
> correctness-versus-style crossed with violation count, and that is blind to
> whether a rule fights a convention we chose on purpose.

## What fixing looks like

Not auto-fixable, and site-by-site is the wrong place to start. On a large project **more than a
third of the sites were `Buffer`**, and they are not unsafe code at all. `@cloudflare/workers-types`
ships `declare const Buffer: any` (index.d.ts:486), and the base TypeScript configuration lists it
after `node` in `types`, so the `any` wins over the real declaration from `@types/node`. A two-line
file calling `Buffer.from(...).toString('hex')` produces nine findings.

Removing `@cloudflare/workers-types` from the `types` array on the same tree cut the findings of the
four unsafe rules nearly in half for one config line: `no-unsafe-call` by five in six,
`no-unsafe-member-access` by half, `no-unsafe-argument` by four in ten and `no-unsafe-assignment` by
a quarter. The few new type errors it brought are real bugs the `any` was hiding (`Uint8Array`
passed where `Buffer` is required), which is the rule doing its job one level up.

The general lesson, and the reason this section exists: _*on any of the four unsafe-* rules, count
by the type that is `any` before touching a single call site._* A broken ambient declaration
concentrates hundreds of findings behind one cause, and sweeping them individually is not just slow
but wrong, because it treats a configuration defect as a code defect. Sample the sites, group them
by the value whose type is `any`, and fix the declaration if one dominates.

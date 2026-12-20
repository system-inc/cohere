# `nexus/correctness-no-node-global-on-workerd`

|                        |                                                                                                                                                   |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes, on at `error` in the typescript set.** A program with no wrangler config gets no listener, so it costs nothing elsewhere                   |
| Findings               | **api 0, with its two `no-restricted-globals` overrides and without them; ahra 0, unchanged** (measured 2026-12-14)                               |
| Measured precision     | a probe planting `process.env`, `__dirname` and `name` in api's api worker entry: the first two reported here, `name` by cohere:typescript's list |
| Plugin                 | cohere-native, `nexus`                                                                                                                            |
| Auto-fixable           | no                                                                                                                                                |
| Needs type information | yes, to tell the global from a binding of the same name the program declares                                                                      |

## What it checks

A Node global read in a file that runs on workerd. Which files run there is read from each Cloudflare Worker's
wrangler config (wrangler.json, wrangler.jsonc or wrangler.toml): its `main`, and every file that entry loads
through an import that loads, relative or through the tsconfig's `paths`, whatever folder the file sits in. A test,
a script or a container's entry is in no worker's closure, so it is Node's and never judged.

An import loads as wrangler's esbuild keeps it. esbuild drops an import none of whose bindings is used as a value,
deciding it from each file's own parse and scopes, with no type checker, and the rule decides it the same way from the
importer's syntax tree and the binder's scopes. A use in a type (an annotation, a generic argument, `implements`, a
`typeof x` type query, `x.Member` in a type, a `declare`) keeps nothing; a read, a shorthand property, a decorator, a
component's JSX tag, `ns.member` in an expression, `export { x }` and `export default x` keep the import. An import
with nothing bound (`import './setup'`), an `import x = require(...)`, an `export ... from` and a dynamic `import()`
always load, and under the tsconfig's `verbatimModuleSyntax` so does every import not written `import type`.

esbuild also keeps unused imports under `preserveValueImports`, or `importsNotUsedAsValues` set to `preserve` or
`error`. The compiler's options carry neither any more, and the rule doesn't read the tsconfig's text for them, so in a
project that still sets one, a file reached only through an import used as a type goes unjudged. That can leave a
finding unsaid, never report one wrongly.

| Names                                                           | Refused                                                         |
| --------------------------------------------------------------- | --------------------------------------------------------------- |
| `Buffer`, `process`, `global`, `setImmediate`, `clearImmediate` | unless every worker that reaches the file has Node's globals    |
| `__dirname`, `__filename`, `require`, `module`, `exports`       | always: wrangler bundles an ES module, and no flag defines them |

A worker has Node's globals when its config writes `nodejs_compat_v2`, or `nodejs_compat` on a compatibility date
from 2024-09-23 with no `no_nodejs_compat_v2`, or any compatibility date from 2026-08-04 unless a `no_` flag turns
it off. A file one worker with them and one without reach runs in the second, so it is reported.

Only a reference the checker resolves to the global is reported: a local, a parameter or an import of the same name
is the program's own binding, and a property or a type annotation is no read of the global. The operand of `typeof`
is no read either: `typeof process` is `"undefined"` on workerd and never throws, while `typeof process.env` reads
`process` and is reported. Nexus's own files are never judged, since nexus is where we probe for a runtime.

## What wrangler replaces

wrangler bundles each worker with esbuild, whose `define` replaces an expression before the worker runs. It defines
`process.env.NODE_ENV`, `global.process.env.NODE_ENV` and `globalThis.process.env.NODE_ENV` for every worker, and
each key of a config's `define`, at the top level or in an `[env.*]`, for the worker it configures. A reference that
starts one of those expressions, compared by its property chain as esbuild compares it (`process.env["NODE_ENV"]`
too, an optional chain never), is silent where every worker that reaches the file and lacks the global replaces it.
`process.env.OTHER`, and `process.env` read whole, are still reported.

## Where it came from

api restricted `Buffer`, `process`, `__dirname` and `__filename` on its workers by two `no-restricted-globals`
overrides by glob (#4j38rwd). An override's list replaces the inherited one, so cohere:typescript's browser globals went
unchecked in those files, and the globs missed api's own `source/**`, Base's foundation and every `.tsx` file a
worker loads. This rule adds Node's globals to cohere:typescript's list on workerd code rather than replacing it, and finds
that code from each worker's `main`, so the overrides come out of api's Cohere.ts.

## One finding per token

In a program with nexus's byte encodings, `nexus/consistency-no-node-buffer` already reports every `Buffer`, so this
rule leaves `Buffer` to it and says so in `--coverage`. A project with no nexus has no other rule for it.

## Options

None. Which files run on workerd, and with what, is read from each worker's wrangler config, and only on a run where
this rule is on for some file. A config that can't be read, or whose compatibility date is no date, fails the run
rather than reading as no workers. A `main` that names no file of the program, a build's output such as
`.open-next/worker.js`, is a gap the run names on a line of its own and counts on its footer: `worker site runs
.open-next/worker.js, which cohere can't trace, so nothing is judged as its code`.

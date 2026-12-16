# `nexus/correctness-no-load-time-import-meta-path`

|                        |                                                                                                                                                                                                                                             |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes, at `error`, in `cohere:next` and `cohere:system-inc/base`**, silent in a test file, which Node or the test runner runs directly and never bundles                                                                                    |
| Findings               | **0** in ahra, www-phi-health-cohere-zero, www-ahra-ai-cohere-zero, www-phi-health and www-connected-app, in both linters, after ahra's fix wave (ahra f43214af, five sites) (measured 2026-10-05)                                          |
| Measured precision     | every finding before the fix wave was a module-scope path in a module a bundle could import, or a test file or ESLint config; the rule leaves a test file alone, and no ESLint config cohere:next reaches reads a path at load (2026-12-13) |
| Plugin                 | `nexus`, in both linters: cohere's rule and Nexus's ESLint twin hold the same rows                                                                                                                                                          |
| Auto-fixable           | no                                                                                                                                                                                                                                          |
| Needs type information | no                                                                                                                                                                                                                                          |

## What it checks

`import.meta.dirname` or `import.meta.filename`, read while the module loads: in a top-level statement, a
module-scope initializer, a top-level call's arguments, a static field or block, a computed member name, a
decorator, a namespace body, or a function invoked on the spot. A read inside a function's body or
parameter, or an instance field's initializer, runs later and is quiet.

`import.meta` read whole while the module loads, as a value rather than through a member: passed, stored,
spread or returned, as in `Path.besideModule(import.meta, 'x')` or `const meta = import.meta` (#0ewm51j). A
loader that rewrites member reads leaves the bare object as it is. jiti, which loads an ESLint configuration,
evaluates the module from a `data:` URL, so the bare object's `url` is that `data:` URL and its `dirname` and
`filename` are undefined; Turbopack's has `url` and neither name. A member read made a path,
`fileURLToPath(import.meta.url)` or `new URL('x', import.meta.url).pathname`, is quiet: both loaders give
`import.meta.url` read as a member the file's own `file:` URL.

One shape is exempt: the main-module guard, `import.meta.filename` compared for equality with
`process.argv[N]` or with a call taking it. In a bundle it compares against undefined and is false, which is
right there.

One file is exempt, whole: a file only next.config loads. That is next.config at the project root, or a file
it loads by a relative specifier, transitively, that no other file of the program loads. Next's config
loader runs it in Node, never in a server bundle, so both names are defined there; Structure's
NextConfiguration.ts resolves its loader paths from `import.meta.dirname` this way. The closure is read from
the program, never from a list of file names. A file next.config loads that another file loads too, by a
relative path, an alias, or through another file of the closure, is judged, since that file can put it in a
bundle. An import for types alone loads nothing, so it neither joins the closure nor counts as another file
loading it. Nexus's ESLint twin reads one file at a time, so it has no closure and still reports such a file;
here the two linters differ.

A test file is exempt, whole: a `.test` name before a script extension (`Dog.test.ts`, `Dog.test.tsx`,
`Dog.test.a`), the notion every rule that exempts a test shares. Node or the test runner runs a test file
directly and no bundle ever includes it, so both names are defined there and a module-scope path is correct.

## Why it exists

A Next server bundle defines neither name. Turbopack gives the module a synthesized `import.meta` with only
`url` and `turbopackHot`. ahra's RunSuites.ts joined `import.meta.dirname` at module scope, Next's server
bundle reached it through the commit command line interface, and the join threw at startup and took the dev
server down (ahra 36b7fe07, #ay7a8vx). A bare `const directory = import.meta.dirname` is reported too: it
doesn't throw at load, it throws later, wherever it's joined.

## Where it runs

`cohere:next` and `cohere:system-inc/base`. In plain Node ESM a module-scope `import.meta.dirname` is the
correct replacement for `__dirname`, so the hazard exists only where a bundler moves the module. Neither set
turns the rule off for any file: the one premise that held for a whole kind of file, that a test is never
bundled, is the rule's own.

## Not covered

A function declared at module scope and called there runs its body at load. The rule doesn't follow calls.

## Options

None.

# `nexus/correctness-require-environment-variable`

|                        |                                                             |
| ---------------------- | ----------------------------------------------------------- |
| Plugin                 | cohere-native, `nexus`                                      |
| Auto-fixable           | yes, a read of one variable, a read of all, and a statement |
| Needs type information | yes                                                         |
| Options                | `buildInlinedEnvironmentVariables`                          |

## What it checks

A use of `process.env` on the global `process`, sent to nexus's EnvironmentVariables from
`@nexus/source/environment/EnvironmentVariables`: `process.env.NAME` becomes `EnvironmentVariables.get('NAME')`,
`process.env` whole becomes `EnvironmentVariables.all()`, and `process.env.NAME = value;` becomes
`EnvironmentVariables.set('NAME', value);`, so the variables a test, a Worker or a simulated world hands the work are
the ones read. The rule judges a program only where that module exports `EnvironmentVariables` with `get`, `all` and
`set`, so a project on an older nexus, whose variables are still members of Process, is told nothing. The doc comment
on `CorrectnessRequireEnvironmentVariable` holds every form it reports and every fix.

## A variable read more than once

A variable read more than once in one function body, or in the module's top level, is reported at each read with
no fix, and the message says to read it once into a local and test the local:

```ts
if (process.env.PORT) {
    port = parseInt(process.env.PORT, 10);
}
```

TypeScript narrows the second `process.env.PORT` by the guard that tested the first, so the code type-checks as
written. It never narrows a call's result, so rewriting the guard alone, or both reads, leaves the use typed as
possibly undefined. Read once into a local, the guard and the use share one value:

```ts
const portText = EnvironmentVariables.get('PORT');
if (portText) {
    port = parseInt(portText, 10);
}
```

A ternary and an `&&` chain over the same variable are the same shape. A read in a nested function is that
function's own, two different variables each keep their fix, and a variable read once keeps its fix.

## Files next.config loads

A file Next loads its configuration through is never judged: next.config at the project root, and every file it
loads by a relative specifier, transitively. Next loads it in Node before the program's path aliases resolve (Next
issue 74140) and before any environment is entered, so `@nexus/source/environment/EnvironmentVariables` can't be
reached there and the machine's own variables are the ones it runs with, so a configuration reads its
build settings from `process.env`. The closure is read from the program, never from a list of file names.
A file next.config imports for types alone, or names through an alias, isn't loaded there and is judged.

## Files of nexus's that Node loads first

A file of nexus's own that runs before the loader that resolves aliases is never judged, as the runtime that installs
that loader is, since `EnvironmentVariables` is reached through an alias. It is told by how it imports: it names at
least one of nexus's files by a relative path with its ending, `'./TestFileSeals.ts'`, the one form Node finds by
itself, and it imports no value through an alias. A file that imports nothing is judged, and so is a project's own file
whatever its imports look like, since it runs under nexus.

## Names the build writes in

A bundler replaces some reads with literals as it builds. For those, the exact spelling `process.env.NAME` is what
the build looks for: routed through `EnvironmentVariables` the build can't inline it, and a page, whose only
variables are what the build wrote in, would answer nothing. So a read of one of these names, by its dotted name or a string key,
and a test of whether it is set, `'NAME' in process.env`, is left alone:

- `NODE_ENV`, in every program, since every bundler writes it in.
- `NEXT_RUNTIME` and every name that opens with `NEXT_PUBLIC_`, in a Next program: one where a file of the program's
  own, outside `node_modules`, imports `next` or a path into it, as `cohere:next` is detected. Outside a
  Next program they are the process's like any other name.
- Each name in `buildInlinedEnvironmentVariables`.

A write, a delete, a computed key (`process.env[name]`), a destructured read (`const { NODE_ENV } = process.env`)
and the object used whole are reported for every name, since a build inlines a read of one written-out name and
nothing else.

## `buildInlinedEnvironmentVariables`

The names the project's build replaces with literals, each written exactly. It says what the build does: a name on
it is one the bundler is configured to write in, through Next's `env`, esbuild's `define` or the like, so its read
is no read of a variable at all. It is never a list of names excused from the rule. A variable the code reads at
run time belongs on `EnvironmentVariables` whatever its name, and a read that must stay as it is carries a disable
with its reason.

Each entry must be an environment variable name, `^[A-Za-z_][A-Za-z0-9_]*$`, the shape `process.env.NAME` can
spell. A config listing anything else, an empty string or a name with a space, fails to load, naming the entry. An
empty name would match a computed key, `process.env[name]`, whose name the rule reads as empty, and leave every
computed read alone.

```json
"nexus/correctness-require-environment-variable": [
    "error",
    { "buildInlinedEnvironmentVariables": ["STRUCTURE_ENV", "NEXT_PHASE", "CLOUDFLARE_ACCESS_AUTHORIZATION"] }
]
```

A bare severity leaves the list empty. `cohere:system-inc/structure` sets it to Structure's own build names.

## CommonJS files

A fix that writes the import of `EnvironmentVariables` is declined in a file CommonJS by its extension, `.cjs` or
`.cts`, where an ES `import` can't go: a `.cjs` file with one fails to load. The finding stays. The fix is declined
by extension today, so a `.js` or `.ts` file that its package.json's `"type": "commonjs"` makes CommonJS still gets
it; telling that file apart needs a read of its package.json the findings cache keys on.

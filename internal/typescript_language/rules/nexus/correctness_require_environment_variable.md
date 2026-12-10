# `nexus/correctness-require-environment-variable`

|                        |                                                             |
| ---------------------- | ----------------------------------------------------------- |
| Plugin                 | cohere-native, `nexus`                                      |
| Auto-fixable           | yes, a read of one variable, a read of all, and a statement |
| Needs type information | yes                                                         |
| Options                | `buildInlinedEnvironmentVariables`                          |

## What it checks

A use of `process.env` on the global `process`, sent to nexus's Process from `@nexus/source/system/Process`:
`process.env.NAME` becomes `Process.environmentVariable('NAME')`, so a test or a simulated world that hands the
work a process of its own is the one read. The doc comment on `CorrectnessRequireEnvironmentVariable` holds every
form it reports and every fix.

## Names the build writes in

A bundler replaces some reads with literals as it builds. For those, the exact spelling `process.env.NAME` is what
the build looks for: routed through `Process` the build can't inline it, and a page or a Worker with no process at
run time would ask a process it doesn't have. So a read of one of these names, by its dotted name or a string key,
and a test of whether it is set, `'NAME' in process.env`, is left alone:

- `NODE_ENV`, in every program, since every bundler writes it in.
- `NEXT_RUNTIME` and every name that opens with `NEXT_PUBLIC_`, in a Next program: one where a file of the program's
  own, outside `node_modules`, imports `next` or a path into it, as the house's `cohere:next` is detected. Outside a
  Next program they are the process's like any other name.
- Each name in `buildInlinedEnvironmentVariables`.

A write, a delete, a computed key (`process.env[name]`), a destructured read (`const { NODE_ENV } = process.env`)
and the object used whole are reported for every name, since a build inlines a read of one written-out name and
nothing else.

## `buildInlinedEnvironmentVariables`

The names the project's build replaces with literals, each written exactly. It says what the build does: a name on
it is one the bundler is configured to write in, through Next's `env`, esbuild's `define` or the like, so its read
is no read of a process at all. It is never a list of names excused from the rule. A variable the code reads at run
time belongs on `Process` whatever its name, and a read that must stay as it is carries a disable with its reason.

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

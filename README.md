# cohere

cohere is one command that type-checks, lints, fixes and formats a TypeScript codebase in one process,
over one type graph. It checks Go modules and Swift packages the same way, from the same command.

## Why It Exists

Writing code is becoming free; knowing it is correct is not. A gate that is slow gets skipped, and a
skipped gate enforces nothing. cohere exists so that checking every rule on every change costs little
enough to leave on.

Measured on a 3,416-file, 24.7 MB TypeScript codebase, the toolchain cohere replaces took 9.3 seconds,
and almost none of that was computation. It was boundaries: rules crossing into a JavaScript isolate, a
Tailwind plugin making a blocking round trip per class literal, and a type checker rebuilding the whole
program from scratch on every run. cohere removes the boundaries by running in the type checker's own
language. The TypeScript compiler builds the program once, and TypeScript's diagnostics and every lint
rule read that one graph, the rules in one walk of each file. That is what lets a codebase carry hundreds
of rules without each one costing another pass over the code.

cohere is also built to be honest about what it did. A run says what it covered, and a run that checked
nothing never prints green. See [A Passing Run Means Something](#a-passing-run-means-something).

## Quick Start

```sh
npm install -g @system-inc/cohere
```

Then, from anywhere in a repository:

```sh
cohere
```

That one call type-checks, lints, applies every available fix and formats, and ends on one line such as:

```
✓ 💎 2.4s (480 rules • 3,926 checked)
```

## Installation

Install it globally with npm:

```sh
npm install -g @system-inc/cohere
```

Or pin it per project, so everyone on the project runs the same version:

```sh
npm install --save-dev @system-inc/cohere
```

pnpm and yarn work the same way. The package installs two commands, `cohere` and its short form `c`,
and pulls in one prebuilt binary for your platform: macOS, Linux or Windows, each on arm64 or x64. No Go
toolchain is needed to check TypeScript. If no binary matches your platform, `cohere` exits with an
error naming the platform rather than doing nothing.

To check Go, cohere uses the `go` on your `PATH`. To check Swift, you need macOS 15 or later and the Swift
toolchain already on your machine (see [Languages](#languages)).

### Staying Current

A global install tells you when a newer release is out, in one line before its own output:

```
cohere: 0.2.801 is out, and this is 0.2.785. Update with: npm install -g @system-inc/cohere
```

Run that command to update. cohere never updates itself, so the binary a gate is running never changes under it. It
asks the registry for the latest release at most once a day, in the background, and the line appears on the next run,
so the check never slows a run or changes its exit code. It speaks only at a terminal, never when `CI` is set, and
never for a project's own install, whose version moves when the project bumps it. Set `COHERE_NO_UPDATE_CHECK=1` to
turn it off. It knows a global install by npm's prefix: `npm_config_prefix`, or the one Node runs from, Homebrew's
included. A prefix set only in an `.npmrc` leaves it silent.

A global install lives under the Node that installed it, so with a version manager such as nvm, switching Node means
installing cohere again.

## Usage

```sh
cohere              # type-check, lint, apply every available fix, and format
cohere --fix        # apply fixes and format, running no other phase
cohere --no-fix     # write nothing: report what fixing and formatting would change
cohere --lint       # report lint findings only: no fixes, no TypeScript diagnostics
cohere --types      # report TypeScript's diagnostics only
```

Add `--no-format` to any of the first three to leave formatting out. A bare `cohere` formats only the
files not on record as formatted at their current bytes, so a warm run formats what you edited and
nothing else.

A run prints the files it rewrote, then its findings, then one footer line:

```
🪄💅 app/shop/OrderRow.tsx      prefer-const ×2, prefer-nullish-coalescing
  💅 modules/catalog/Search.ts
app/shop/Order.ts:12:5 error nexus/consistency-no-abbreviated-identifier `ctx` is an abbreviation.
✗ ☠️ 0.8s • 1 finding • 2 cohered (480 rules • 3 checked • 3,923 cached)
```

A 🪄 means fixes were applied to that file and a 💅 means it was formatted. Findings print as
`path:line:col severity rule message`.

### Where a Run Starts

Run it anywhere in a repository. cohere starts from the nearest `tsconfig.json`, `Package.swift`,
`go.work` or `go.mod` at or above you, or from the repository's root when there is none, and checks that
project and every project below it, each with its own checker and its own settings, all at once. A
repository holding several projects gets one report and one footer, and the exit code is the worst of
theirs, so the run is green only when every project is.

Each file is checked once, by the nearest `tsconfig.json` that includes it, the one your editor opens it
under. A solution `tsconfig.json`, `"files": []` with `references`, includes nothing to check itself:
what it references is checked instead.

Finding projects never enters what `.gitignore` ignores, at any level, nor `node_modules`, `.build`,
`.cache` or `testdata`, nor a directory that is a repository of its own. `--directory`, `--tsconfig` or a
path narrows the run to one project.

A TypeScript project at the root formats every JSON, Markdown, YAML and CSS file the repository holds,
as well as its TypeScript.

### In CI

```sh
cohere --no-fix
```

`--no-fix` makes the run read-only, so CI reports what a developer's run would have fixed and formatted
instead of doing it on a machine nobody looks at. A nonzero exit fails the job, unformatted files
included. cohere still writes its own cache in `.cache/cohere`, which is safe to persist between CI runs
to speed them up, or to discard.

### Before You Commit

```sh
cohere --no-fix --format-only --format-all
```

This is the commit gate's format check. It answers one question: would formatting change any file, in
this repository or in the declared submodules it reads? It runs no fixes, no type check and no lint.

- `0`: no file would change, here or in any nested repository.
- nonzero: each file that would change is a finding, a nested one naming its repository. So is each
  file of this repository the formatter could not read, such as one that does not parse. A run that
  could not check one of its own files never exits `0`.

Only declared submodules are read. A git repository inside yours that `.gitmodules` does not name is
skipped, and the run lists it under `skipped nested repositories`. Drop `--format-all` to check only
the files not on record as formatted, or name paths to check only those.

## Languages

### TypeScript and JavaScript

Every TypeScript program is type-checked, linted, fixed and formatted in one process. Fixes re-read each
file from disk and re-lint it until they stop landing, so they never apply to a stale copy, and they land
only in files the lint walk checked. The formatter parses each file with the same TypeScript parser and
prints it with cohere's own printers.

### Go

A directory with a `go.work` or a `go.mod` is checked as Go, by cohere-go, which is `cohere` itself run as
a child process, so it ships on every platform `cohere` does. It loads every package once, with its
types, through the `go` on your `PATH`, formats with gofmt, and runs vet's analyzers and our own rules
over what it loaded. A `go.work` is one project over every module it uses, and a `go.mod` no workspace
uses is a project of its own.

Go rules are set under a `go` key in `Cohere.ts`, and a finding is suppressed with
`//cohere:ignore <rule> <reason>`, where the reason is required.

### Swift on macOS

A directory with a `Package.swift` at its root is checked as a Swift package, by `cohere-swift`, a program
the two macOS packages ship beside `cohere`. It runs on macOS 15 and later, and types the package with
the Swift toolchain already on your machine. On Linux and Windows there is no `cohere-swift`, and
`cohere` refuses a Swift package by name and exits `1` rather than checking nothing.

### Adamic `.a` Files

A tsconfig that lists `".a"` in a top-level `"sourceExtensions"` makes its `.a` files TypeScript source
under their own names: type-checked, linted and formatted exactly as the same files named `.ts`, and
printed as `.a` everywhere. Imports name the extension:

```ts
import { area } from './geometry.a';
```

The key is read by cohere's compiler, System, Inc.'s fork of TypeScript; `tsc` ignores it. Since `.a`
is also a static library's extension, cohere never reads a `.a` file a tsconfig doesn't claim.

## Configuration

With no settings file, cohere applies the detected sets, each where the code shows it fits:

| Set                 | Applies to                                                                                                                  |
| ------------------- | --------------------------------------------------------------------------------------------------------------------------- |
| `cohere:typescript` | every file. It composes `cohere:adamic`, the soundness set, and `cohere:style`, the taste set                               |
| `cohere:react`      | each file that imports `react` or a `react-` package, or contains JSX                                                       |
| `cohere:next`       | each file that imports `next`, and then Next's own files (`app/`, `pages/`, `middleware`, `instrumentation`, `next.config`) |
| `cohere:tailwind`   | every file, when the root stylesheet imports `tailwindcss`                                                                  |

`package.json` is never the evidence: a dependency the code never imports applies nothing. The run's
`sets:` line names each set and why. The standard format applies too, so the first run rewrites files
into it.

A project on one of our libraries, Structure or nexus, names no sets either way. When its settings file
leaves `extends` out, or it has none, cohere looks through the `paths` of the `tsconfig.json` beside the
settings file, as module resolution would, for a module only that library has, and gives the project the
library's sets, exactly as if its file had written them. The `sets:` line, `--print-configuration` and `--explain`
name the library and the pattern that reached it. A written `extends` turns this off, and a project whose
tsconfig reaches no library of ours keeps the detected sets. The table is in
[schema/Cohere.md](schema/Cohere.md#our-libraries).

To go your own way, write a `Cohere.ts` at the project root: one object, exported as the default and
checked against cohere's type, so a misspelled rule is caught where you type it, and a comment can say
why beside what it sets. cohere reads the object as data; it never runs the file. One that names no
`cohere:` set keeps the detected stack and applies its own rules and format on top:

```ts
import type { CohereConfigurationInterface } from '@system-inc/cohere/CohereConfiguration';

export default {
    // Loops read more clearly here with continue.
    rules: { 'no-continue': 'off', eqeqeq: ['error', 'smart'] },
    format: {},
} satisfies CohereConfigurationInterface;
```

A `format` block applies over Prettier's defaults, so `{}` means Prettier's defaults. A file that names
sets in `extends` chooses them instead, and they apply to every file:

```ts
export default { extends: ['cohere:react', 'cohere:next'] } satisfies CohereConfigurationInterface;
```

A `Cohere.jsonc`, the settings file's earlier name, is no longer read: a directory holding one is refused before
anything runs. `cohere --write-cohere-ts` moves one: it writes the same settings as `Cohere.ts`, reads
them back to prove they match, and deletes the `Cohere.jsonc`.

| Key                     | What it sets                                                                                                                                               |
| ----------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `extends`               | a set cohere carries (`cohere:<name>`), a path to another settings file, or a list of them, applied first and in order                                     |
| `rules`                 | each rule's severity, `"off"`, `"warn"` or `"error"`, with options where a rule takes them                                                                 |
| `overrides`             | a list of `{ "files": [...], "rules": {...} }` blocks that change rules for matching paths                                                                 |
| `ignorePatterns`        | paths cohere never checks, beyond what git ignores                                                                                                         |
| `reasons`, `departures` | why this file turns a rule off, or sets it differently from the file it extends; cohere prints them                                                        |
| `format`                | `printWidth`, `tabWidth`, `useTabs`, `semi`, `singleQuote`, `trailingComma`, `bracketSpacing`, `bracketSameLine`, `arrowParens`, `endOfLine`, and `ignore` |

Every key, with an example, is in [schema/Cohere.md](schema/Cohere.md), generated from the loader itself.
The type the file satisfies ships in the package as `schema/CohereConfiguration.d.ts`, generated from the
same loader, so an editor with `@system-inc/cohere` installed checks the file as you type.

To see what applies:

```sh
cohere --rules                  # every rule cohere implements for your project's language
cohere --rules-enabled          # the rules your settings turn on for one file
cohere --print-configuration src/a.ts  # each rule's resolved severity and options for one file, as JSON
cohere --explain src/a.ts       # what every rule did on one file, and why it ran or did not
```

### Suppressing Findings

A disable comment with a reason suppresses a finding on the next line:

```ts
// cohere-disable-next-line no-debugger -- inspect this fixture in the debugger
debugger;
```

`cohere-disable-line` covers the same line, and `/* cohere-disable rule-name */` covers a block until a
matching `/* cohere-enable rule-name */` or the end of the file. A range opens and closes only in a block
comment: written as `// cohere-disable rule-name` it does nothing, and `unused-disable` reports it.
Comma-separated names suppress several rules, and omitting names suppresses every rule. The equivalent
`eslint-` spellings also work.

A directive that silences nothing while its named rules ran reports as `unused-disable`, an error by
default, and `--fix` removes it. So does one naming a rule the config turns off for its file, since a rule
that is off can never report. Set its severity like any rule:

```json
{ "rules": { "unused-disable": "warn" } }
```

A directive names a rule by its registered name, by an alias the rule declares (the Nexus twin
`nexus/require-await` names core `require-await`), or by a key your config turns the rule on under, such as
`@typescript-eslint/require-await`. Any other plugin prefix names no rule and silences nothing: under one of
our own plugins it is reported as unknown, with the registered name.

## A Passing Run Means Something

A green run over a probe that never fired looks exactly like a green run over a clean tree. cohere is
built so the two never look the same.

- **The footer says what was covered.** Every run ends on one line: the verdict, the time, what it found,
  and in parentheses the rules that ran and the files checked fresh or answered from the cache.
- **Gaps show even when the run passes.** Anything the run did not check is on the footer line, as in
  `✓ 💎 2.4s (…) • 💅 formatting not checked`. The same goes for a phase that could not run, a rule that
  skipped every file, and a run narrowed to some of the files.
- **Nothing checked is a failure.** A run that finds no project fails, and so does one whose every
  project was skipped.
- **A crash fails the run.** A rule cohere could not finish on a file is printed as a crash line and
  never passes.
- **A missing binary is an error, never a fallback.** There is no path where cohere hands off to
  something that might do nothing.
- **A broken input holds the fixes.** An import that resolves to nothing, as on a checkout whose
  `node_modules` was never installed, prints as an `unresolved-input` warning, and lint fixes are held
  until it loads.

For a program deciding whether to trust a passing run, `--json` carries a summary with `gaps`, everything
the run did not check.

## Output

```
✓ 💎 2.4s (480 rules • 3,926 checked)
✓ 💎 0.7s • 2 cohered (480 rules • 3 checked • 3,923 cached)
✗ ☠️ 0.8s • 1 type error • 2 findings (480 rules • 3 checked • 3,923 cached)
```

| Word        | Means                                                                       |
| ----------- | --------------------------------------------------------------------------- |
| **cohered** | files cohere rewrote, fixed or formatted, the files listed above the footer |
| **checked** | files a phase examined fresh in this run, by type-checking or linting them  |
| **cached**  | files the cache answered for, unchanged since a run that checked them       |
| **rules**   | the rules that ran                                                          |

Checked and cached together are every file in scope but the ones a gap on the line names. A count of
zero is left out. On a terminal the verdict and time are bold, what was found is red, and the
parentheses are dim; a pipe, a file or `NO_COLOR` gets no color codes.

- `--verbose` prints everything a run can say: each phase, the coverage summary, overrides, skips, notes,
  memory and the total.
- `--phases` puts where the time went first in the footer: 🕸 the graph, 🪄 fixing, 💅 formatting,
  🔷 the type check, 👑 lint.
- `--json` prints newline-delimited JSON, one object per line, each with a `kind`: `finding`, `fixed`,
  `formatted`, `crash`, and a `summary` last. A finding's `suggestions` are the repairs its rule offers and cohere never
  applies. A finding about a folder's name has no `line` or `column`.
  [schema/CohereOutput.schema.json](schema/CohereOutput.schema.json) describes every field. Read `--json`
  rather than the human view, whose layout can change.

### Exit Codes

| Code | Meaning                                                                                                               |
| ---- | --------------------------------------------------------------------------------------------------------------------- |
| `0`  | no problems found                                                                                                     |
| `1`  | problems found, cohere crashed on a file, cohere could not run (a settings error, say), or there was nothing to check |
| `2`  | the command line was wrong, such as an unknown flag                                                                   |

`1` covers both findings and failures, so in CI the output says which one it was.

## Flags

### What Runs

| Flag             | What it does                                                                                                     |
| ---------------- | ---------------------------------------------------------------------------------------------------------------- |
| `--fix`          | apply fixes and format, running no other phase                                                                   |
| `--fix-passes N` | how many times a file may be re-linted while fixes keep landing (default 10)                                     |
| `--no-fix`       | write nothing to your source; report what fixing and formatting would change, and exit nonzero if anything would |
| `--no-format`    | leave formatting out of a bare run, `--fix` or `--no-fix`                                                        |
| `--lint`         | run the lint rules only, without fixing and without TypeScript's diagnostics                                     |
| `--types`        | report TypeScript's diagnostics only, running no rules and fixing nothing                                        |
| `--unused`       | report code that is never used: unreferenced exports and unreachable statements                                  |
| `--unused-all`   | list the unused findings already marked `cohere-keep`, not only count them                                       |
| `--unused-deep`  | also group the unused code into islands by what reaches what                                                     |
| `--duplicates`   | report functions that compute the same thing, written more than once (TypeScript and Go); never fails a build    |

### Formatting

| Flag            | What it does                                                                                                |
| --------------- | ----------------------------------------------------------------------------------------------------------- |
| `--format`      | format the files not on record as formatted, or the paths you name                                          |
| `--format-all`  | format every file, not only the ones not on record as formatted                                             |
| `--format-only` | format only, proposing no fixes and running no other phase; with `--no-fix`, the commit gate's format check |

### Scope

| Flag                        | What it does                                                                              |
| --------------------------- | ----------------------------------------------------------------------------------------- |
| `--directory PATH`          | the project root (default: the nearest project above you)                                 |
| `--tsconfig PATH`           | the tsconfig that defines the program (default: the nearest `tsconfig.json`)              |
| `--lint-configuration PATH` | the settings file (default: `Cohere.ts` at the project root)                              |
| `--languages LIST`          | check only these languages: `go`, `typescript` (with JavaScript and Adamic) and `swift`   |
| `--formats LIST`            | format only these kinds of file: `json`, `markdown`, `yaml`, `css` and `graphql`          |
| `--host-build-only`         | in a Go project, check this machine's build alone, not every build its files name         |
| `--stdin-filepath PATH`     | with `--fix`, read one file from stdin and print the fixed text, writing nothing          |
| `--stdin-files`             | with `--fix`, answer many `--stdin-filepath` saves from one framed stdin stream           |
| `--jobs N`                  | with `--stdin-files`, how many records run at once (default: 4, or one per core if fewer) |

### Reports and Output

| Flag                    | What it does                                                                                   |
| ----------------------- | ---------------------------------------------------------------------------------------------- |
| `--verbose`             | print everything a run can say                                                                 |
| `--phases`              | put where the time went first in the footer                                                    |
| `--json`                | print newline-delimited JSON for a program to read                                             |
| `--coverage`            | name every rule under the coverage fact that describes it, not only count them                 |
| `--adamic-readiness`    | say what share of the files are Adamic-ready, in the footer and in `--json`                    |
| `--open`                | open files with remaining findings in `code`, in report order                                  |
| `--explain FILE`        | report what every rule did on one file, and why it ran or did not, writing nothing             |
| `--print-configuration` | print each rule's resolved severity and options for one file, as JSON, and exit                |
| `--rules`               | print the rules cohere implements for your project's language, and exit                        |
| `--rules-enabled`       | print the rules your settings turn on for one file, with severity, and exit                    |
| `--version`             | print the version, what this binary was built from, and the Swift contract it speaks, and exit |

### Performance and Diagnostics

| Flag                | What it does                                                                         |
| ------------------- | ------------------------------------------------------------------------------------ |
| `--no-cache`        | read and write no cache, so every phase computes from source                         |
| `--single-threaded` | use one type checker instead of several                                              |
| `--timing`          | report what building the graph cost and the CPU each rule cost, most expensive first |
| `--timeline`        | in a Go project, report when each phase and each build began and ended               |
| `--profile FILE`    | write a Go CPU profile of the run to `FILE`; add `--no-cache` to profile a cold run  |
| `--cache-dump`      | print what this project's cache holds, and exit                                      |

## How It Works

cohere is one Go binary built on [System, Inc.'s fork](https://github.com/system-inc/typescript-go) of
[typescript-go](https://github.com/microsoft/typescript-go), the TypeScript compiler's Go port. Its rules
are compiled in rather than loaded, which is what makes them cheap to run.

1. **One graph.** The compiler reads, parses and binds the program once. TypeScript's diagnostics and
   every lint rule read that graph, the rules in one walk of each file.
2. **Fixes until they settle.** Each file with fixes is re-read and re-linted until no more land, up to
   `--fix-passes` times. The fixed program is type-checked before any of it is written, and every rule is
   asked again over it, until a round finds nothing left to fix or 16 have run. A rule's fixes in
   a file that would leave a type error the project didn't have are held, every other fix lands, and each
   finding held says `not fixed` and the error. That catches type errors in the project the run checks,
   and not a fix that changes what code does, an error in another project that imports a fixed file, or
   a file no tsconfig holds.
   A rule's fix that would delete a comment is held too, and the finding names the comment.
3. **Formatting in the same process.** Each file is formatted once its fixes settle, with cohere's own
   printers.
4. **A cache.** cohere keeps its cache in `.cache/cohere` at the root it ran at, and decides what
   changed from content hashes, so a warm run checks what you edited and answers the rest from the cache. The cache ignores
   itself in git, and deleting the directory between runs is always safe.
   On macOS and Linux cohere returns once its report and exit code are out and finishes the cache on its
   own; with `CI=true` or `COHERE_WAIT=1` it returns when the cache is written too. Set one of them in a container whose
   first process reaps nothing (`docker run` without `--init`), where each finished run would stay as a dead process.

The npm package is a thin Node launcher that resolves one per-platform binary package, the same shape
oxlint and tsgo use. How cohere is built, and why, is in [CONTRIBUTING.md](CONTRIBUTING.md).

## Editor Support

[editors/vscode](editors/vscode) is a VS Code extension that formats on save with cohere, replacing the
Prettier extension. A save applies what `cohere --fix --format` would write for the same text, so the
editor and the gate agree, except that a save doesn't wait for the fixed program to be type-checked.

## Verifying a Release

Every release is built by [release.yml](.github/workflows/release.yml) in GitHub Actions, from a commit
on this repository. `@system-inc/cohere` ships a `SHA256SUMS` of every binary, and before each run the
launcher checks the binary against it. A binary that differs, from a corrupted download or from
tampering, is refused by name and never run.

To check a project install yourself, run these from your project's root, putting in your version and
platform:

```sh
npm audit signatures

cd "$(dirname "$(realpath node_modules/@system-inc/cohere)")"
gh release download v0.1.0 --repo system-inc/cohere --pattern SHA256SUMS --output - | shasum -a 256 -c --ignore-missing
gh attestation verify cohere-darwin-arm64/bin/cohere --repo system-inc/cohere
```

- `npm audit signatures` checks the registry's signature and the provenance each cohere package was
  published with, which names the workflow run and commit that built it.
- `shasum` checks the installed binaries against the `SHA256SUMS` attached to the GitHub release, which
  reaches you without going through npm. It exits nonzero on any mismatch.
- `gh attestation verify` checks the binary against the build attestation the release made for it,
  signed through Sigstore.

## Reporting Bugs

Report a bug at <https://github.com/system-inc/cohere/issues>. Include the output of `cohere --version`,
the rule, the smallest code that shows it, and what cohere printed. A crash line already says most of
that, so paste it whole.

## Contributing

How cohere is built, and why, is in [CONTRIBUTING.md](CONTRIBUTING.md). To build it from source:

```sh
git submodule update --init libraries/typescript_go
go build ./...
go run ./command/cohere
```

cohere checks itself: a bare `cohere --no-fix` at the root reads 0.

## License

cohere is licensed under either of the Apache License, Version 2.0 ([LICENSE-APACHE](LICENSE-APACHE))
or the MIT license ([LICENSE-MIT](LICENSE-MIT)), at your option. It is built on the TypeScript compiler,
whose notice is in [NOTICE](NOTICE), and on the projects credited in
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).

Unless you explicitly state otherwise, any contribution you intentionally submit for inclusion in cohere,
as defined in the Apache-2.0 license, is dual licensed as above, without any additional terms or
conditions.

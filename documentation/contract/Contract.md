# The contract

What a child prints and how the Go driver renders it. Two children speak it, cohere-swift
(`swift_language/`) and cohere-go (`internal/go_language/`), so it lives here in `documentation/`,
beside neither; TypeScript stays in process and never speaks this. The contract exists so a Swift
or Go run reads exactly like a TypeScript run: same finding lines, same phase line, same coverage
notes, same accounting, same exit code. Someone who knows how to read one already knows how to
read the others.

cohere-swift was the first child. cohere-go is the cohere binary itself in a hidden mode, `cohere
go-language --contract 4 --root <dir>`, which the driver runs as a child exactly as it runs
cohere-swift, so a crash or an out-of-memory in a Go load ends that child and prints as nothing
checked rather than taking the driver down with it. One renderer serves both children; only its
words differ (`contractLanguage` in command/cohere: "cohere-go", "Go files", a `go` label on a
compiler finding with no rule).

The fixtures in `testdata/` are the agreement made executable. The Go renderer's tests, cohere-go's
record tests and the Swift encoder's tests all read them, so no side can drift without another's
test failing.

| Fixture                     | What it pins                                                                                                                                                                                                                                                                                                  |
| --------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `Clean.jsonl`               | Every phase ran or was reused. One file is excluded with its reason. Exit 0.                                                                                                                                                                                                                                  |
| `Findings.jsonl`            | A compiler warning with its group, and a rule finding whose message has a newline. Lint still runs after a warning. The binary was built from a modified tree. Exit 1.                                                                                                                                        |
| `TypesBail.jsonl`           | Under `--no-fix`, a compiler error cuts lint off as `notReached`. The run is incomplete. Exit 1.                                                                                                                                                                                                              |
| `CrashWithoutSummary.jsonl` | The stream stops after the fix phase. The driver must say nothing was checked and exit 1.                                                                                                                                                                                                                     |
| `Unreadable.jsonl`          | One file the child could not read: named beside the excluded files, every phase ran, nothing found, and still incomplete with exit 1.                                                                                                                                                                         |
| `LintOnly.jsonl`            | `--lint`, a real run: fix and types skipped as `not requested`, lint ran and found two, and the summary calls the run complete, which it is. Exit 1, for the findings.                                                                                                                                        |
| `FormatOnly.jsonl`          | `--no-fix --format-only`, a real run: the fix phase ran with no fix proposed and found one file the formatter would change, which is the one finding; types, lint and unused skipped as `not requested`, and the summary calls the run complete. Exit 1, for the finding.                                     |
| `GoClean.jsonl`             | A clean run as cohere-go writes it: its provenance names a go toolchain and no swift-syntax or swift-format, and the driver renders it in Go's words, with nothing in the output saying Swift. Exit 0.                                                                                                        |
| `GoFindingsLost.jsonl`      | cohere-go lost four findings of three rules: every phase ran and nothing was found, and the lint record's `findingsAccount` names each place under `unaccounted`, so the run is incomplete and the driver's footer names the first of them. Exit 1.                                                           |
| `NotJudged.jsonl`           | `--lint` over code that doesn't type-check: the lint record's `notJudged` names two files for one reason and one for another, every requested phase ran, nothing was found, and the run is incomplete. Exit 1.                                                                                                |
| `NotWritten.jsonl`          | A bare run whose fix phase reached one file through a link to outside the root: `notWritten` names it with its real path, its formatting is a `format` finding and the fix it was not given a `rule` finding, the file inside beside it is written, and the run is incomplete. Exit 1.                        |
| `Unused.jsonl`              | `--unused`: after lint, each rule's `unused` records then its `unusedCoverage`, `unused-import` first and `unused-declaration` second (the declaration section names every skip reason the rule has), the unused phase ran, and the summary counts no findings and exits 0, because the report is not a gate. |

**Version 2** (2026-10-02) added the `unreadable` record. Before it, a file the child could not read was a
note on stderr: the summary said the run fell short and the driver believed it, but could not say
which files. Both sides moved to 2 in one commit, and each refuses the other version.

**Version 3** (2026-10-03) removed the summary's `nothingToCheck`. It named why a run had nothing to look
at, which only `--changed` over an unchanged tree ever produced, and `--changed` is gone from TypeScript
and Swift alike (ff50e94, 68e37a8). cohere-swift had written it empty since, so the field, its fixture
(`NothingChanged.jsonl`) and the driver's `0 files checked` rendering went together. A summary over
a run that skipped every phase is now the gap it is, and one that calls itself complete is refused.

**Version 4** (2026-11-25) renamed the provenance record's `engine` to `program`, which holds the same value, the
program's name, `cohere-go` or `cohere-swift` (#9gjmwgs). Both sides moved to 4 in one commit, so a child from before
it, an override, a pinned bench binary or a cached build, is refused by its version rather than read as naming no
program. Every field added within contract 3 is part of 4.

## Why records and not text

The child could print cohere's text lines itself. It does not, because the lines are the driver's
to keep. `edit.Summary.String` carries a comment about a refusal breakdown that drifted
away from the count it qualifies. `printRuleDiagnostic` carries one about message newlines that
silently dropped four findings. Each printer carries rules like these, learned the hard way. A
second implementation of those printers in Swift would have to relearn every one, and the two
would disagree the first time either changed. So the child reports what happened as data, and
the driver feeds that data to the printers it already has. A `phase` record becomes a
`pipelineReport.record` call. A `fix` record becomes an `edit.Summary` printed by its own `String`.

## The transport

- **stdout:** one JSON object per line, UTF-8, nothing else. A line that does not parse as a
  record is a protocol error. The driver stops and says the child is broken; it does not skip
  the line, because a skipped line is a finding nobody sees.
- **stderr:** prose for a human, passed through untouched. Notes that a TypeScript run prints
  to stderr (a submodule it could not read, a file lost from scope) go here. A file the child could
  not read is not one of them: it is an `unreadable` record, so the driver can name it.
- **Records stream in pipeline order.** The driver prints each one as it arrives, so a slow
  types phase shows its fix line first, the way a TypeScript run does.

## The invocation

The driver resolves the project root (the nearest directory holding `Package.swift` or
`tsconfig.json`, nearest wins), then runs:

```
cohere-swift --contract 4 --root <absolute package root> [flags] [paths]
```

The root may also be an Xcode project's directory, one holding `project.yml` (an xcodegen spec) or
exactly one `*.xcodeproj`, and no `Package.swift` (#ybspptb). A `Package.swift` beside them wins.
cohere-swift generates a spec's project into its own scratch, never beside the spec, and reads the targets and
their Swift files from the project file. A root holding two projects, or a workspace and no project, is
refused with exit 2 and a sentence, as is a spec xcodegen refuses and a machine without xcodegen.

A root holding no project at all is a scripts-only root (#wpd36zj): discovery gives one to the Swift files no
project claims, at the discovery root, inside a repository or not. It has no target, so no
package or Xcode check runs, and its files are its standalone scripts (see `project`), each checked alone. Its
walk skips what discovery never enters (`node_modules`, `.build`, `.cache`, `.git`, `testdata`), and a file
below a project of its own is left out entirely, since that project runs or is covered by one that does. Its
inputs record names no walk of the root, only the scripts, the files it read and the file set's listings and
ignore files. Outside a repository it walks by the tree's own ignore files, as a package root does there
(#13nbb1s), so no Swift file is left to the gap the driver once named, `Swift files no package checks`, whose
`gaps.unclaimedSwift` its `--json` summary no longer writes.

`--contract` is the version the driver speaks. A child speaking a different version refuses
the run, prints a sentence on stderr naming both versions, and exits 2. The first record the child
writes is `provenance`, which carries its own `contract` field. The driver refuses a mismatch
there too, because the record and the flag are two independent ways for the versions to disagree.

The driver asks the toolchain once per process tree and hands the answers down, so a child need not ask
again (#nkk91tv). Each is optional, and a child that finds one missing, or unusable, asks for itself:

- `COHERE_SWIFT_VERSION_OUTPUT` is what `swift --version` printed, unchanged. The child reads its
  `swiftlang-` token exactly as from its own call, and ignores a value without one.
- `COHERE_SWIFT_EXECUTABLE` is the `swift` that `xcrun --find swift` names. The child uses it only when it
  is an absolute path to an executable file.

Both feed the child's cache keys, so the driver never passes on a value it did not ask for or receive
from the cohere process that started it: a cohere run from a shell drops any it inherits and asks fresh
(internal/driver/swift_toolchain.go).

A run keeps one cache folder, at its run root (#f2dnhaz), and hands each project's run its folder there:

- `COHERE_CACHE_DIRECTORY` is the project's cache directory, absolute: `<runRoot>/.cache/cohere` for the root,
  and `<runRoot>/.cache/cohere/projects/<project>` for a project below it. The child keeps its own cache there,
  cohere-go's entries and cohere-swift's scratch, and refuses a relative value with exit 2. Without it, the child
  keeps its cache in `<root>/.cache/cohere`, its own root's. Only a project's run is handed one: a cohere run from a
  shell drops any it inherits (internal/driver/cohere_invocation_handed_cache_directory.go).

## Records

Every record has `kind`. Fields not listed are not part of the contract and the driver ignores
them. Durations are integer milliseconds. Paths are absolute, as `sourceFile.FileName()` is for
TypeScript.

### `provenance`, always first

```json
{
    "kind": "provenance",
    "contract": 4,
    "program": "cohere-swift",
    "version": "0.1.0",
    "commit": "<40 hex or dev>",
    "sourceTreeModified": false,
    "toolchain": "swiftlang-6.4.0.34.1",
    "swiftSyntax": "604.0.0",
    "swiftFormat": "604.0.0"
}
```

`sourceTreeModified` drives the same warning the TypeScript run prints: no commit reproduces these
findings. For cohere-swift it covers its own inputs, `swift_language/Package.swift`, `swift_language/Package.resolved`
and `swift_language/Sources/`, the files the launcher's cache key reads: true when any of them differs from the
commit, tracked or untracked, and never for a change elsewhere in the repository. `--version` prints
exactly this record and nothing else.

### `project`, the Swift counterpart of `graph built in`

```json
{
    "kind": "project",
    "root": "/…/shop",
    "package": "Shop",
    "elapsedMilliseconds": 412,
    "filesInPackage": 152,
    "filesOurs": 149,
    "filesInScope": 149,
    "scopeDescription": "",
    "targets": [{ "name": "ShopCore", "kind": "library", "files": 14, "languageMode": "6" }],
    "excluded": [{ "file": "/…/Scratch.swift", "reason": "ignored by git", "source": ".gitignore:3" }]
}
```

- `filesInPackage` is every `.swift` file in a root target, and every standalone script the run checks.
  `filesOurs` is the subset that is not ignored by git and not excluded. Dependencies, including local ones
  like `Vendor/SwiftTerm`, are never counted, because they are not root targets. Ignored by git means by the
  repository's rules alone, every `.gitignore` and `info/exclude`, matched case sensitively, never the machine's
  global excludes file or `core.ignorecase` (#jgk8ppa), so one tree counts the same files on every machine.
- A standalone script (#13nbb1s) is a file of ours: a `.swift` file git would list that no target compiles,
  with a `#!` line or a statement at its top level, the code `swift <file>` runs, whose nearest project (a
  `Package.swift`, a `project.yml` or one `.xcodeproj`) is the root or a local package the run covers. It is
  in `targets` as a target of its own, kind `script`, one file, named for the module `swift <file>` compiles it
  into (its file's stem, or `main`, numbered past the first when two scripts share one). This is additive within
  contract 3. Every rule and the formatter judge it as they judge a `main.swift`. A file below a nested project is left
  to that project's run, as `no target of this package compiles it`, which the driver leaves out under a
  project it runs. Any other file no target compiles is excluded with a reason the driver counts as a gap:
  `no target of this package compiles it, and it holds only declarations, so it is no script to check alone`, or,
  for a script whose imports name both macOS (AppKit, Cocoa) and iOS (UIKit),
  `a script whose imports do not settle its platform: it imports AppKit for macOS and UIKit for iOS, so neither SDK was guessed at`.
  A folder that could not be listed is excluded itself, `file` naming the folder, with a reason that is a gap too.
  Outside a git repository, a `git archive` copy say, "git would list" reads the package's own ignore files as git
  would were its root a repository's, so a script there is checked and every other such file named, as in a checkout.
- A Swift file of a target the platform this run checks for never builds (#19c4rxr) is excluded, neither checked nor
  linted, with a reason the driver counts as a gap, in `gaps.unchecked`, which doesn't fail the run:
  `not built on macOS, the platform this run checks: every dependency on its target is only for Linux`. The manifests say
  so, by the conditions on the dependencies that name the target. A target SwiftPM leaves out for any other reason is
  not excluded: its files are ours, have no compiler record, and make the run incomplete. If SwiftPM's build server
  lists an excluded file after all, the types phase writes a `buildFailed` finding at it.
- An excluded entry's `source` names the rule that excluded the file, as `path:line` with the line counted from 1: the
  ignore file's line that decided, or the line that excluded a directory above the file. The path is relative to the
  project's root (`.gitignore:3`, `Sources/.gitignore:1`, `../.gitignore:2` for a repository whose root is above the
  package's), or absolute for an ignore file outside the work tree, as a worktree's shared `info/exclude` is. It is
  absent where no rule is the cause: a package manifest, a vendored file, a file no target compiles, a file inside
  another repository. cohere-swift has no `ignorePatterns`, so no Swift source names a settings file. A
  narrowing excludes no file here; the driver counts what it left out from `filesInScope`. Additive within contract
  3 (#08cv2mp): the driver quotes it when every file was excluded,
  `no files checked: 1 file excluded, ignored by git (.gitignore:3)`, and a reader before it ignores it.
- `filesInScope` equals `filesOurs` on a whole-package run. A run narrowed by named paths sets it
  lower and describes the request in `scopeDescription`, which the driver prints in the
  parenthesis of `N in scope (…)`.
- `assemblyInScope` is cohere-go's alone: the `.s` files in scope that the host's build compiles, which vet's
  `asmdecl`, `framepointer`, `buildtag` and `directive` judge. The counts above are of Go files and leave them out, the
  lint record's `filesWalked` holds them, and one left out is in `excluded` with its reason as a Go file is. Absent
  when there are none. Additive within contract 4 (#s62p0az).
- C files, headers and the other files go hands to another compiler (`.c`, `.h`, `.cc`, `.m`, `.S` and the rest of
  go/build's list) are in no count of cohere-go's and never in `excluded`. Of all the rules only `buildtag` and
  `directive` read one, and only the comments that open it, so calling it checked would claim more than was done. A
  finding may name one all the same: one of the project's own, inside the named paths, beside Go that was checked. A
  run narrowed to such files alone has nothing to check (#ytrxn0x).
- `elapsedMilliseconds` is the time spent describing the package. The accounting line bills it as
  the graph, because it is the step nothing can skip.
- Written on every run that checks anything, since every such run describes the package first.
- `projectKind` says what `package` was read from: `SwiftPackage`, `XcodeGen` (a spec, generated into
  cohere-swift's scratch), `XcodeProject` (a committed project, read where it stands) or `Scripts` (a scripts-only
  root, whose `package` is its directory's name and which reads nothing). It is additive within
  contract 3, and a child from before it writes none. For an Xcode project, `package` is the project's
  name, and each native target's kind is Xcode's product type in SwiftPM's words: an app or an extension
  is `application`, a unit-test or interface-test bundle `test`, a framework or library `library`, a
  command-line tool `executable`.
- An Xcode project's types are built with xcodebuild (see `types`). Its index is not read yet, so `--unused`
  is `notReached` there (#9ktapz2). The package rules, which judge settings an Xcode project keeps elsewhere,
  are offered no package there and listed as silent.

Rendered (whole package, then scoped):

```
package described in 412ms: 152 Swift files in the package, 149 of them ours
package described in 412ms: 152 Swift files in the package, 149 of them ours, 3 in scope (Sources/ShopOrders)
```

Excluded files print as coverage notes under the lint line, grouped by reason. Up to five files of a
reason are named, `  not checked: <file> (<reason>)`; more are counted, `  not checked: <n> files
(<reason>)`, because 107 vendored files named one per line buried the verdict on the first real run.

cohere-go writes an excluded entry's `source` as cohere-swift does (see the bullet above): for a file git
ignores, the ignore file's line that decided, relative to `root`, `../.gitignore:4` for one above it. A file the
build constraints leave out has none, since no line of a file decided it.

```json
{
    "kind": "project",
    "excluded": [{ "file": "/…/scratch.go", "reason": "ignored by git", "source": ".gitignore:1" }]
}
```

### `unreadable`, between `project` and the first `phase`

```json
{ "kind": "unreadable", "file": "/…/Latin1.swift", "error": "it is not valid UTF-8 or could not be opened (…)" }
```

One per file the child could not read, so nothing in it was checked. `error` is a sentence. The driver
prints each under the lint line with the excluded files, grouped and counted past five the same
way, as `  not checked: <file> (could not be read: <error>)`, and counts it as a gap: a summary calling
the run complete with any `unreadable` record is a protocol error. An `unreadable` record before
`project` or after any `phase` is refused, so every file a run could not read is known before a phase
reports on the files it could.

### `finding`

```json
{
    "kind": "finding",
    "source": "rule",
    "file": "/…/BookList.swift",
    "line": 159,
    "column": 61,
    "endLine": 159,
    "endColumn": 62,
    "severity": "error",
    "rule": "cohere-swift/force-unwrapping",
    "messageId": "forceUnwrap",
    "message": "…why, not only what…",
    "fixes": [],
    "suggestions": []
}
```

- `source` is `compiler`, `rule`, or `format`.
- `line` and `column` are 1-based. Columns count UTF-8 bytes, as swiftc and `go vet` print them and
  as swift-syntax, sourcekitd and the compiler's serialized diagnostics count. The driver prints
  them as they are. A TypeScript finding is no record of a child's, and its column counts UTF-16
  units, as tsc's does. `endLine` and `endColumn` are exclusive and optional.
- `severity` is `error` or `warning`. Both are findings: both count toward the exit code. The
  severity is kept so the line can say which one the compiler called it.
- `fixes` hold edits as `{"start":<byte>,"end":<byte>,"text":"…"}`, using 0-based UTF-8 byte
  offsets into the file as the child read it, so cohere-swift's, whose reader drops a leading byte order mark, count from
  after one, and cohere-go's count the mark. The child applies fixes itself, in its own fix phase.
  Fixes in a record describe what a `--no-fix` run withheld; they are never instructions for the driver.
- `suggestions` are `{"message":"…","fixes":[…]}`: repairs offered and never applied, by the child or the driver. Every
  edit is in the finding's own `file`. cohere-go leaves out a suggestion that reaches into another file, and a naming
  rule's rename, whose one edit would leave every use of the old name behind. Some of cohere-swift's rules offer them
  too, `cohere-swift/sorted-first-last` among them.

Rendered, one finding per line. Newlines in `message` are collapsed to spaces, as
`singleLineDescription` does:

```
/…/BookList.swift:159:61 - force unwrapping crashes on nil … [cohere-swift/force-unwrapping/forceUnwrap]
/…/Broken.swift:3:23 - error: cannot convert value of type 'String' to specified type 'Int'
/…/Warning.swift:2:9 - warning: variable 'neverMutated' was never mutated; consider changing to 'let' constant [#VariableNeverMutated]
/…/Unformatted.swift:12:1 - not in the standard format; a run without --no-fix rewrites it [cohere-swift/consistency-require-formatting/notFormatted]
```

The compiler line is the TypeScript shape `file:line:col - error TS2322: message`. Swift
diagnostics have no number, so the compiler's warning group takes the place of the code, written
the way swiftc writes it, `[#Group]`. A compiler finding with no group has no bracket. For compiler
findings, `rule` holds the group name without the `#`, or `""`.

The driver shows each suggestion and says it was not applied. In the text views it is a line under the finding, once in a
project for each rule and message:

```
  · suggestion, not applied: Remove self-assignment
```

Under `--json` every finding, a TypeScript one included, ends in `suggestions`, `[]` for none:

```
"suggestions": [{ "message": "Remove self-assignment", "edits": [{ "start": 75, "end": 88, "text": "" }] }]
```

There `edits` count from the file's first byte whichever child or rule measured them: the driver adds the three bytes of
a dropped mark. Every edit is in the finding's own `path`. A suggestion is taken whole, and two in one file may each
hold the same edit, an import both need, which is made once. A suggestion has a `messageId` where its rule gives one, as
TypeScript's do and Go's and Swift's don't. A TypeScript suggestion that deletes a comment has the comment's text in
`deletes`, and its line in the text views ends "It also deletes a comment." A replayed run gives back the same
suggestions.

### `unused` and `unusedCoverage`, only under `--unused`

```json
{"kind":"unused","file":"/…/Main.swift","line":1,"column":1,"endLine":1,"endColumn":18,
 "rule":"cohere-swift/correctness-no-unused-import","messageId":"unusedImport","message":"…why…","subject":"import Foundation",
 "suggestions":[{"message":"Remove `import Foundation`","fixes":[{"start":0,"end":18,"text":""}]}]}
{"kind":"unusedCoverage","rule":"cohere-swift/correctness-no-unused-import","filesChecked":217,
 "filesNotChecked":{"it has #if, and the index describes only the configuration the build compiled":1},
 "checked":471,"skipped":{"re-exported with @_exported, which is API":0},"found":15,"elapsedMilliseconds":2525}
```

The `--unused` report: code that was written and is never used. It is the Swift counterpart of the
TypeScript unused report and keeps its rule, a report and not a gate. An `unused` record carries a
finding's place and words, but it is not a `finding`: the summary does not count it and it never
moves the exit code. Failing a build over code that is safe to remove and never breaks one would make
the report something people route around rather than read.

- Each `unused` record names one thing to remove. `subject` is that code as written and short
  (`import Foundation`), for the report's one line per item. `suggestions` hold the removal, offered
  and never applied: the report does not rewrite.
- Exactly one `unusedCoverage` record follows a rule's `unused` records, and its `found` equals how
  many came. It states the population beside the result, so a report that checked nothing never reads
  like a report that found nothing: `filesChecked`, `filesNotChecked` by reason (a file the index
  cannot vouch for), `checked` (the items judged), and `skipped` by reason (items never reported by
  design).
- Both come after the `lint` phase record and before the `unused` one. An `unused` phase that `ran`
  without an `unusedCoverage` record is refused, as is a count that disagrees.

Rendered after the lint line, in the TypeScript report's shape:

```
unused: a report, not a gate — nothing here fails a build

  imports nothing uses — 2
    /…/Main.swift:1:1 — import Foundation
    /…/Tally.swift:2:1 — import Combine
  looked at 2 files and 5 imports (cohere-swift/correctness-no-unused-import)
  not checked for unused imports: 1 files (it has #if, and the index describes only the configuration the build compiled)
  not checked for unused imports: 1 files (the build has not compiled it as it stands)
  never reported: 1 imports (re-exported with @_exported, which is API)
```

Files not checked and items skipped are counted by reason, sorted by reason. The section header and its
lines are left out when nothing was found.

`unused-import` reads the index store the types phase's check, or an Xcode root's build, writes. An import is used when something written in the file
resolves into its module, or into a module it re-exports, or when a declaration the file refers to
names that module in its signature (the index leaves out some member references, so a value of the
module's type reached through a closure parameter is caught by the signature that hands it over). An
import that is used is still reported, with `messageId` `redundantImport`, when the file's other imports
already bring everything it brought: `import AppKit` beside `import SwiftUI`, which re-exports AppKit
whole. That check believes only re-exports read from each module's own text: a `.swiftinterface`'s
`@_exported import` lines, and for a Clang module the headers its map re-exports and what they import on
lines the build certainly compiled, a whole module or one header at a time. It tries the widest import
first so the narrower one stays, and judges each removal against what the ones before it left, so every
import reported can go together. A file the index cannot vouch for is not checked: one the build has
not compiled as it stands, one with `#if` (the index describes the configuration the build compiled),
one with a reference no module claims. `@_exported` imports are API and never reported.

`unused-declaration` reads the same index, after `unused-import`, and writes its own `unusedCoverage`
record. A declaration `private` or `fileprivate`, or inside a type or extension that is, is judged
against its own file's record, since nothing outside the file can name it. Any other declaration is
judged against every record of the package, its tests included; one declared public in a library
product's target, or in a target a library product re-exports, is API and never reported. A declaration
is used when a record holds a reference to it from outside its own text (a function that only calls
itself is not used), when another declaration overrides or witnesses it, when a call of its struct's
synthesized memberwise initializer passes it, or, for a property wrapped by an attribute, when its
`$name` or `_name` is referenced. `subject` is the keyword and the name (`func after(_:_:)`,
`var stopping`), and the suggested removal takes the declaration's lines with the comments written above
and trailing it. Only the outermost of nested unused declarations is reported, so every one reported can
go together. What the index cannot see, or what removing would change without breaking the build, is
counted under `skipped` by reason and never reported: overrides and witnesses, what the Objective-C
runtime reaches or can find by name, XCTest's test methods, entry points and previews, members the
compiler calls by name, declarations an attribute may register and the types that hold them, Codable's
coding keys, initializers, a stored property of a type whose conformances reach `Encodable` or
`Decodable` or what the index cannot see into, of a SwiftUI view (SwiftUI compares them to decide when to
draw), or of a type descending from another package's (which may read it by reflection), an instance's
stored property whose initializer runs code, a field of a struct of plain numbers (its bytes may be a
shader's constants), cases an enum's conformances or raw values may reach, and a name that appears inside
`#if` or in a file the build has not compiled as it stands. Files are left unchecked for the reasons
`unused-import` gives.

### `fix`, the fix and format phase's summary

```json
{
    "kind": "fix",
    "filesConsidered": 149,
    "filesRewritten": 2,
    "fixesApplied": 5,
    "fixesRefused": 1,
    "refusalsByReason": { "overlaps another fix": 1 },
    "filesReformatted": 2,
    "filesNotFormatted": 0,
    "notFormattedReasons": {},
    "formatScope": "Sources/ShopCore",
    "changedFiles": [
        { "file": "/…/Pane.swift", "fixedBy": { "cohere-swift/private-over-fileprivate": 3 }, "formatted": true },
        { "file": "/…/Ring.swift", "fixedBy": { "cohere-swift/legacy-constructors": 2 }, "formatted": true }
    ]
}
```

The driver fills an `edit.Summary` from it and prints that summary's `String()`, then
`format scope: <formatScope>`. Fixes and formatting are separate counts, as they are for
TypeScript. Every file in scope is in the standard format. A file the formatter could not format
(the formatter failed on it, or a file in scope does not parse, so nothing was rewritten) counts in
`filesNotFormatted` with its reason. A formatter that formatted nothing therefore never reads like
a formatter that found everything already correct.

`changedFiles` names every file the phase wrote, once each. Each entry carries `fixedBy`, the fixes that
landed in it counted by the rule that proposed them (empty when only the formatter changed it), and
`formatted`, whether the formatter changed it. Its length is `filesRewritten`. A run that writes nothing,
under `--no-fix` or with nothing to change, writes it empty. The driver reads it with #ytqqv8v's
output: it lists these files and counts them as cohered, and refuses a stream whose list length differs
from `filesRewritten`. Until then it ignores the field, as below.

The field is additive within contract 3 (@system_cohere_build's ruling on #s4k5yb9). A field this
document does not list is ignored by the driver, so an older driver loses only the list, never a
count or a verdict. The counts stay what the verdict reads, and the list never changes an exit code. A
child from before the field writes no `changedFiles` at all. The driver reads that as _not listed_,
never as _no files changed_, and renders the counts alone. `Clean.jsonl` is such a stream.

cohere-go's fix record carries `notWritten`, additive within contract 3 as `changedFiles` is: every file the
phase would have written and did not, since it is reached through a symbolic link to a real path outside the root
(#hwz114g), as `{"file":"<root>/shared/sum.go","realPath":"<elsewhere>/shared/sum.go"}`, sorted by file, and `[]`
when there were none. A fix never writes such a file: it is checked, its findings stand, and the run is incomplete.
The driver names each file with its real path and counts them in the footer, and reads a stream without the
field, from a child before it, as naming none.

cohere-swift writes `notWritten` too. It names every file the phase would have written and did not, since its real
path, every link resolved, lies outside the run's root (#723rzxm, the rule #hwz114g gives all three children), sorted
by file:
`"notWritten":[{"file":"/…/Linked/Outside.swift","realPath":"/elsewhere/Outside.swift"}]`, `file` as the run reached
it and `realPath` where it is. Such a file is checked, read only, as `--no-fix` checks it: none of its fixes lands, lint
walks the text on disk, so what they would have fixed is reported, and when the formatter would change that text it
is one `notFormatted` `format` finding at the first line that moves. It is never in `changedFiles`, and its fixes and
reformat are not counted in `fixesApplied` or `filesReformatted`. Each is a gap: the run is incomplete, exit 1, and a
summary calling it complete is refused. The driver names each in the account as
`  not written: <file> → <realPath>` and counts them on the footer, `⚠ not written: 1 file reached through a link
outside the root`, and `--json` lists them in the summary's `gaps.notWritten`. A link inside the root is written
through: a temporary file in the target's own directory, given the target's permissions, then renamed onto the target,
so the rename never crosses a filesystem and the link stays a link. The field is additive within contract 3, in
cohere-go's shape: cohere-swift always writes it, `[]` when there were none, and a stream from a child before it has
none, which the driver reads as nothing withheld.

cohere-swift's fix record carries `formattingNotChecked` when formatting the run asked for was skipped: today only
while a `.swift-format` stands at or above its files (#bj5egnw, see Config), as
`"formattingNotChecked":"a .swift-format is at or above the files, so formatting was skipped until it is deleted"`.
No file is formatted or reported unformatted, every file in scope counts in `filesNotFormatted` under that reason,
and `formatScope` says formatting was skipped. The driver names it as the gap a TypeScript run without a
formatter names, `💅 formatting not checked` on the footer and `gaps.formattingNotChecked` under `--json`. It does not
move `complete`: every phase ran, and the leftover's own finding fails the run.

A `--no-format` run's fix record carries it too, as `"formattingNotChecked":"formatting was turned off by --no-format"`
(#tv49q78), so the footer marks it as it marks a TypeScript `--no-format` run. There nothing stood in the way, so no
file counts in `filesNotFormatted`, and `formatScope` says formatting was left out. The field is absent whenever
formatting ran, so a run that formats writes the bytes it always did, and additive within contract 3: a stream
without it reads as nothing skipped.

cohere-go's gofmt reads every readable file of ours in scope: the host build's, the ones its build constraints leave
out, which another build may lint, and placed files (#hkd0np1), which compile only as a package of another module
(#wb98e07). gofmt reads no types and needs no build, so each is formatted, and reported under `--no-fix`, at its
own path, and cohere-go writes no `formattingNotChecked` for them. The long-line wrap, which reads the host's load,
changes the host build's files alone. A `--no-format` run's fix record carries it as cohere-swift's does,
`"formattingNotChecked":"formatting was turned off by --no-format"` (#yy6zrs0), with `formatScope` saying formatting
was left out.

### `types`

```json
{
    "kind": "types",
    "diagnostics": 1,
    "files": 149,
    "elapsedMilliseconds": 2187,
    "filesWithoutRecord": [],
    "build": "checked without building: the build server prepared the dependencies in 4.1s, and 12 frontend jobs checked 149 files of 8 modules with -emit-sib in 6.2s, scratch <root>/.cache/cohere/swift; prepare built no plugin host tool"
}
```

Rendered as `types: 1 diagnostics over 149 files in 2.187s`. Each entry in `filesWithoutRecord`
prints `  types: no compiler record for <file>, so its diagnostics are unknown`, and any such file
makes the run incomplete. The types phase reads each file's serialized diagnostics (`.dia`), not
the compiler's stdout, so a file with no `.dia` is a file the child cannot vouch for.

`build` says in words how the records were had: a check into the scratch, the last check's records
reused, or edited files checked in process. A run whose checks all succeeded may end it with what the
scratch prune removed, as `; the scratch prune removed 6.9 MB: 226 index records no unit names`. The
prune runs after such a check, at most once an hour per scratch. It removes the index store's records
no unit names and the scratch of a package that is no longer local, each unused for an hour, and never
touches a check in flight or the build server's build descriptions, whose cache the build system bounds itself.

At an Xcode root (#gg0x95n) the build is xcodebuild, one per native target that compiles a file of ours,
through the scheme Xcode makes for it, for the generic device of the platform its `SDKROOT` names: `build`, or
`build-for-testing` for a test bundle. It writes only into the scratch (`xcode-build` as derived data,
`xcode-packages` for packages), never into `~/Library/Developer/Xcode/DerivedData`, signs nothing, and holds
run-script phases to their declared files (`ENABLE_USER_SCRIPT_SANDBOXING=YES`). Beside the build, the one write a
check leaves in the developer's tree is the empty `.swiftpm/xcode` and `.swiftpm/configuration` xcodebuild makes in
each local package the project links, which no flag stops (#8f8vy1n): removed after each build, they moved the
package directory's times, which the inputs record names, so every build cost each project naming that package its
next replay. Left there, they move it once. Any other empty folder a build made in a package's `.swiftpm` is
removed, a folder holding a file stays, and no file is ever deleted. Packages resolve into the scratch,
under `--no-fix` too (#s8p20fe): a generated bundle is in the scratch already, and under `--no-fix` a committed
bundle is built through a workspace in the scratch that names it, so its pins land there and the bundle is left as
it was found. A resolution the repository commits (a committed bundle's own, or one kept in the bundle beside a
spec that git does not ignore) is preferred, and under `--no-fix` the build is held to it as it stands. A resolve
that fails is a finding at the spec or the committed project file that says so in xcodebuild's words. Its records
are judged by the same rules as a package's, and `build` reads
`xcodebuild of <n> targets for <platforms>, derived data <path>; built in <seconds>, the build an Xcode root is allowed, since xcodebuild has no action that checks without building`, then, when a package it links holds those folders, `; it leaves the empty .swiftpm/xcode and .swiftpm/configuration xcodebuild makes in each local package the project links, in <n> packages here, the one write into the tree a check allows`, or that the last build's records were reused
because no input changed, then names each build that failed and the step it failed at, and each target not built and why (an `SDKROOT` naming no platform the child knows). A failure no file of
ours carries an error for is a finding at the spec or the committed project file, and a build that left no
record leaves every file it was for in `filesWithoutRecord`, never an empty report.

A package is checked, never built (#11fs5xp): no object, no code generation, no link. The check has three
steps, all into the scratch:

- `swift package experimental-build-server`, SwiftPM's Build Server Protocol server, gives each target's compiler
  arguments (`sourceKitOptions`) and prepares the dependencies' modules (`buildTarget/prepare`, Swift Build's
  prepare-for-indexing), bodies skipped and no object written, under `<scratch>/out`;
- each owned module's frontend jobs, planned by the driver as `-typecheck`, run as `-emit-sib` with their output
  sent to /dev/null, so the diagnostics a build reports after type checking (missing returns, constant overflow,
  infinite recursion, use before initialization, exclusivity violations, Swift 6's sending data races) are
  reported too. Each file has its own record under `<scratch>/check/<Target>.build` and its own index unit in
  `<scratch>/index-store`, which the typed rules and `--unused` read. A batch that fails is checked again one file
  at a time, since a failed batch leaves its other files' records unreadable, and a compiler a signal ends is a
  finding at the file it crashed on, `messageId` `compilerCrashed`;
- each owned C, C++ and Objective-C file is checked with `clang -fsyntax-only` and its target's arguments, and each
  error in it is a finding at its place. Its warnings are not reported, as a build never reported them;
- the dependencies' declarations, which a build left in its index beside the project's own, are indexed for
  `--unused` and the typed rules: each dependency module's files with `-typecheck`, every function body skipped, and
  every C-family file of the graph in the same `clang -fsyntax-only` pass. A file a unit newer than it already
  describes is not indexed again.

A build server that fails before the compiler runs, a package `--no-fix` cannot resolve among them (SwiftPM keeps a
package's pins only beside its Package.swift, so a package that names a remote dependency and has no
Package.resolved cannot be resolved without writing into the tree), is a named gap in a run that finishes
(#4txsasr): one `buildFailed` finding at the package's Package.swift in the check's words, `build` reading
`not checked: <those words>`, and every file of ours in `filesWithoutRecord`. The finding is no type error in any
file, so lint still runs over every file, and each file the typed rules cannot judge says the failed check is why.

After an edit, when only files changed since the last successful check, the check looks again only at what the
edit could change: the targets holding an edited file, every owned target that imports one of them, directly or
through another, and the owned C-family files when one of them or a header changed. Every other target's records
are the last check's, and `build` counts them, as `, 3 modules no edit could change read from the last check's records`.
A scoped module that imports no other scoped module needs nothing prepare emits again, so it is checked while prepare
runs, counted as `, 1 module of them alongside prepare, since they import no edited module`.
When the edits are all to Swift files, prepare covers only the edited modules' own dependencies, and the check emits
each interface a scoped module imports itself: one `-emit-module` job with the testable variant's arguments and bodies
skipped, as prepare's, into `<scratch>/check/interfaces/<Target>`, which every module checked after searches first.
Prepare emitted an owned module twice, its testable variant and its product's, and the check reads only the first.
`build` says so after prepare's time, as `, only the edited modules' own, and the check emitted the interface of Core
itself in 6.1s`. The scratch lists those interfaces, whose prepared copies are older than their sources, until a check
that prepares everything, after a C-family edit or any other, empties the list.
An edit to anything else, a manifest or a resource, checks everything.

A local package that holds test files of ours is checked in a session of its own, under `<scratch>/local/<package>`,
since the root's build server lists a local package's libraries and not its tests. Under `--no-fix` the server is
held to the package's own `Package.resolved` (`--disable-automatic-resolution`). A server that fails is the types
phase failing by name, never a build in its place. The one build a check allows is a build-tool plugin's host tool,
which prepare compiles and links because the plugin runs it: `build` counts it on every run, as
`; prepare built 1 plugin host tool, the build a check allows, a tool a build-tool plugin runs and not the project's code: encuda in 9.8s`,
or `; prepare built no plugin host tool`, then, when SwiftPM compiled a build-tool plugin itself so it could run it,
`; SwiftPM compiled 1 build-tool plugin to run them: CudaBuild`. A failed job no file of ours carries an error for is a finding at the
manifest, `messageId` `buildFailed`.

A package is checked for the macOS host when its manifest names macOS among its `platforms`, or names no platform.
One whose `platforms` leave out macOS (#ee9ct1r) is never judged against the host's SDK, which it does not target:
it is checked the same way for the first platform it names among iOS, tvOS, watchOS and visionOS, the build server
given `--triple arm64-apple-<system>` and that platform's SDK, and `build` begins
`for <platform>, the first platform the package names, since it names no macOS: `. A package whose platforms name
none of those (Mac Catalyst alone), or whose platform's SDK is not installed, is not checked: `build` begins
`not checked:` and says why, and every file is in `filesWithoutRecord`, so the run is incomplete.

Each SwiftPM plugin of ours, the root's and a local package's (#19c4rxr), is checked beside the package, in the same
record, since the build server gives no arguments for one: its findings among the rest, `files` counting its files. The
check is a package's frontend jobs, `-emit-sib` to /dev/null with a record and an index unit for each file, the plugin's
files one module, into `<scratch>/package-plugins`, whose index and compile arguments the typed rules and `--unused`
read beside the package's. Its arguments are the ones SwiftPM compiles a plugin with: against the toolchain's
`PackagePlugin`, for the macOS version that library runs on from, with the language mode and the
`-package-description-version` its package's tools version gives. `build` counts the plugins checked, and names each file
of a plugin that could not be, with why, which is in `filesWithoutRecord`.

Each standalone script (see `project`) is checked after the package or the Xcode project, alone, as `swift <file>`
runs it, in the same record: its findings among the rest, `files` counting it. The check is a package's frontend
job, `-emit-sib` to /dev/null with a record and an index unit for the script, into `<scratch>/scripts`, whose index
and compile arguments the typed rules and `--unused` read beside the package's. Its arguments are ours, in
one shape for every script: `-swift-version 6`, each upcoming feature `toolchain-require-upcoming-features`
requires, and `-strict-memory-safety` with `-Werror StrictMemorySafety`. Its imports choose the SDK: UIKit is iOS,
checked with `-target arm64-apple-ios<version>` at the iOS SDK's `DefaultDeploymentTarget`, and anything else the
macOS host. After the compiler's own words, each error in a script says in a parenthesis that it was checked alone,
as `swift <name>` runs it, and that a script needing other files to compile belongs in a package with them, since a
script needing companion files fails exactly so. `build` ends by counting the scripts checked alone with `-emit-sib`,
by platform, and names each script kept unchecked because this Xcode lacks its SDK, which is in `filesWithoutRecord`.

The scripts' check indexes the SDK modules they import (`-index-system-modules`), which `--unused` and the typed rules
read. Into an empty store, every `--no-cache` run and every first run, it seeds them first from the toolchain's SDK
index seed (#f6pqraj): a store of the SDK's units alone, never a project's, under
`~/Library/Caches/cohere/sdk-index/<key>`, outside every project, cloned in whole. The key is everything the units
depend on, each part compared: the seed's format, the contract, `swift --version`'s whole output, the SDK's path and
build version, the target, the index flags, the job's whole argument list without its own file and outputs, and the
modules the scripts import, since Clang writes an SDK header's record differently in another import context. A
unit the seed cannot vouch for (its bytes, the bytes of a record it names, or the module file it was indexed from
not as recorded) is taken out with every unit that imports it, and indexed afresh; a seed that cannot be read, or none, is a miss, and
the check indexes everything, then makes the key's seed from what it wrote, in a folder of its own renamed into
place, never changed after. A hit touches its key's folder, and a publish removes every key's folder untouched for
fourteen days that no reader holds. The types record says so, additive within contract 3, as
`"sdkIndexSeed": {"key": "<the key's SHA-256>", "hit": true}`, absent when the store was not empty or no seed
applied; the driver names it under `--verbose` and in `--json`'s summary as `swift.sdkIndexSeed`, never in
the default line. `COHERE_SDK_INDEX_SEED_ROOT` points the seeds elsewhere, for a bench or a proof.

cohere-go's types record carries two more fields, additive within contract 3, so a driver that does
not read them yet loses only what they count. cohere-go type-checks every package from source and runs no
cgo tool, so a dependency's package `"C"` is faked, and every C name is of an invalid type.
`withheldInDependencyCgo` names each file of a dependency outside the root, whose package has cgo files, where a
type error was withheld because the expression it is about uses package `"C"` or something the package's cgo
files declare: not the project's to fix. Each entry gives the file's package and how many errors it held, as
`{"package":"net","file":"<goroot>/src/net/cgo_unix.go","errors":1}`, sorted by file, and the list is `[]` when
nothing was withheld. A parse or list error is never withheld, nor a type error that uses nothing of the cgo
files, nor anything in the project's own packages. `withheldDependencyCgoDeclarations` counts the declarations
of such dependencies that use the same, or what it left without a valid type: functions, which every rule was
given without their bodies, as an assembly function is given, and package-level variables, given without their
initial values. It is `0` when there were none. For a project with cgo files of its own, go list
-compiled has the cgo tool translate every package with cgo files instead, and those are type-checked from
its outputs, so both are empty then, and the record's `build` says so.

cohere-go type-checks and never builds, with one exception: cgo's preprocessing, which go list
-compiled has the cgo tool run for a project with cgo of its own. So cohere-go's types record
carries one more additive field, `cgoTranslation`, that counts the exception on every run:
`"cgoTranslation":{"packages":3,"milliseconds":2140}` is how many packages the cgo tool translated,
the project's and its dependencies' with cgo files alike, and how long that took. On a load that
translates nothing, which runs no cgo tool, it is `{"packages":0,"milliseconds":0}`, written and never
left out, so a driver can always say whether a run built anything.

A finding in a project's file that imports `"C"` names that file, at the line and column its author wrote. The rules
read the cgo tool's translation, whose types are whole, with the file's own positions, comments and name, and the file
is counted once in `filesWalked`. A finding there carries no suggestion, since its words come from the translation's
names. One that starts at a name of C's, as a call `C.free(pointer)` does, or at the import, is of the tool's
making: it is counted in the lint record's `withheldAsGenerated`, whichever rule made it, and never written, even where
the author's own code is at fault, as in `C.int(value) == C.int(value)`. Everything else is judged as if C were a plain
Go package, but for a struct type of C's: the cgo tool declares it in the package that imports "C", so a rule that asks
whose type it is hears this package's, as go vet's and staticcheck's do. An unkeyed `[]C.point{{0, 0}}` is no finding of
`composites`, and a field by field copy out of one is `S1016`'s. Where a translation is more than the file and
the edits cohere-go knows, nothing is placed by a guess: the lint record's `crashes` names the file and says where, and
the run reads incomplete. The file the tool generates beside its translations is nobody's to check, so `filesWalked`
leaves it out, and our own rules' findings in it are counted as withheld, as in any generated file. This is additive
within contract 4: before it, such a file's findings were withheld or dropped.

cohere-go's types record also carries `censusMissed`, additive within contract 3 (#yyv7nr2, #hd5bsqh), only when
its load reached a file in the workspace that its census never counted: each such file with its package, sorted by
file, as `{"package":"example.com/b","file":"<root>/b/b.go"}`. The census counts every file go reads in the
workspace, those git ignores included, so such a file is one no count of the run accounts for, as at a root or a
go.work use reached through a symbolic link, where the census once walked nothing. Such a run is never complete: the
child notes why and writes `complete` false, and a driver refuses a summary that calls it complete. A run whose
census holds every file its load reached never writes it.

cohere-go's types record also carries `memory`, additive within contract 3: the memory limit its process held its
heap under and where it came from, as
`{"limitBytes":5750000000,"source":"Available","availableBytes":11500000000}`. The limit is half the memory
available when the run started, the ceiling the driver's policy set, held from the first allocation (#jrr6a5x). A
run that keeps more than half of it is handed to Go's own collector under a limit of four fifths of what was
available, unless it keeps more than that too, and the lint record says so as `"memoryLimitRaisedTo":9200000000`,
absent when the limit was never raised (#hescjc6); the driver then ends its line with `; raised to 8.6 GiB, since
the run kept more than half of it`. `source` is `Available` then; `Environment` when the user's `GOGC` or
`GOMEMLIMIT` decided, with `environment` naming them and `limitBytes` the limit they left, `0` for none; or
`Unreadable` when available memory could not be read, and the child set 8 GiB as a bound alone. The driver prints
it in the account `--verbose` prints, once the lint record says how many builds ran at once under it, as `memory
limit 5.4 GiB, half of the 11.5 GB available: 3 builds at once`. When one cohere run checks several projects, the
Go and TypeScript project children it runs at once share its half, and `"sharedBy":4` says how many, so the limit
is that half divided by it, said as `half of the 73.3 GB available shared by 4 projects at once`; it is absent for
a Go project alone or beside only Swift and format projects, whose children hold no share. It is left out of a run
the child was not started for as a process of its own.

cohere-go's types record also carries `headersUnshared`, additive within contract 3 (#tb538na), only when its
listings did not share each Go file's header. Every build of a run lists its packages in process through go/build's
directory read, and the child carries a copy of that read which parses each file's header once for the run, every
build still matching each file to its own target. The copy is used only by a binary linked by a Go release whose
go/build is the copy's, byte for byte. A binary another release links reads through go/build itself, the same
listing at more CPU, and says why in words, naming both releases, as `"headersUnshared":"this binary links go/build
of go1.28.0, and the copy that reads each Go file's header once a run is of go1.27.0's, which only go1.27.0, go1.27.1,
go1.27.2, go1.27.3 ship, so every build's listing parsed every header itself"`. It changes no finding and no count. A
run whose listings shared the headers never writes it, and a driver that does not read it loses only the reason.

**Only compiler errors cut lint off.** In TypeScript every diagnostic the checker reports is an
error, so "any type diagnostic bails" and "any type error bails" were the same rule. In Swift they
are not. A warning (`variable was never mutated`) is a finding and fails the run, but the code
still means what it says, so lint runs and its findings are not noise. An error means the semantics
are wrong, so lint is recorded `notReached` with the detail
`types bailed: N type errors — lint findings against wrong semantics are noise`.

The types phase always covers the whole package, even on a scoped run. In Swift a change in one
file changes what other files in the module mean, and the compiler checks the whole module
regardless. Narrowing what is reported to the scope would hide findings the edit caused. The
driver prints `  types: covered the whole package, not only the N files in scope` when the two
differ.

### `duplicates`, cohere-go's, only under `--duplicates`

```json
{
    "kind": "duplicates",
    "ran": true,
    "notRun": "why, written only when ran is false",
    "floor": 11,
    "files": 412,
    "filesIgnored": 0,
    "functions": 19643,
    "hashed": 19640,
    "groups": [
        {
            "digest": "…",
            "size": 136,
            "members": [
                { "file": "/…/a.go", "line": 12, "name": "decompress", "size": 136, "digest": "…" },
                { "file": "/…/b.go", "line": 30, "name": "decompress", "size": 136, "digest": "…", "kept": "port of …" }
            ]
        }
    ],
    "withheld": 0,
    "belowFloor": 210,
    "refused": [
        { "file": "/…/c.go", "line": 4, "name": "run", "reason": "unsupportedInstruction", "detail": "*ir.Select" }
    ],
    "notRead": { "generated": 4 },
    "crashes": [{ "file": "/…/d.go", "error": "…" }],
    "deadSuppressions": [{ "file": "/…/b.go", "line": 9 }],
    "elapsedMilliseconds": 9,
    "cache": { "unit": "packages", "read": 430, "hashed": 10 }
}
```

The duplicates report (#jfvhbj7): functions whose canonical IR is one graph, at size 11 and up. It is
cohere-go's alone and additive within contract 3; cohere-swift is never given `--duplicates`, which the driver
answers for it as a report that did not run.
It is not a `finding`: the summary does not count it and it never moves the exit code. Its fields are
`internal/duplicate_functions`' `Report`, which the driver prints as it prints a TypeScript run's report.
Exactly one comes, after the `unused` phase record and before `inputs`, when `--duplicates` was named, and never
otherwise; a run that asked and ends without one is refused. When the lint phase did not run, `ran` is false and
`notRun` says why, since the report reads the lint phase's pass.

### `timing`, after `lint`, only under `--timing`

```json
{
    "kind": "timing",
    "extraBuildsFromSource": 2,
    "processCpuMicroseconds": 80000,
    "load": {
        "listCpuMicroseconds": 2000,
        "listChildrenCpuMicroseconds": 150000,
        "parseCpuMicroseconds": 4000,
        "parsedFiles": 24,
        "typeCheckCpuMicroseconds": 12000,
        "typeCheckedPackages": 3,
        "exportDataCpuMicroseconds": 6000,
        "exportDataPackages": 37
    },
    "rules": [{ "name": "cohere-go/consistency-no-shouting", "cpuMicroseconds": 2500, "packages": 3, "calls": 640 }],
    "shared": [
        {
            "name": "build_intermediate_representation",
            "kind": "intermediateRepresentation",
            "cpuMicroseconds": 8000,
            "packages": 40
        },
        { "name": "syntax_dispatcher", "kind": "dispatcher", "cpuMicroseconds": 1500, "packages": 3 }
    ],
    "measuredCalls": 2300,
    "measuringCpuMicroseconds": 230
}
```

Additive within contract 3, and cohere-go's alone: under `--timing` it says what the run's CPU went to, so a Go
rule is timed before it lands as a TypeScript one is (#3apgjer). It is written once, after the lint record and before
`inputs` and the summary, and never in a run that did not ask, which the driver refuses as a broken stream, as it
does a second one. cohere-swift refuses `--timing` and writes none.

Every CPU figure is microseconds of the kernel's thread clock, read on a thread held for the work, so a rule that
waits, sleeps or is descheduled costs nothing and none is wall time. Each figure has the measuring's own cost taken
out, said once in `measuringCpuMicroseconds` beside `measuredCalls`, the pieces of work measured.

- `rules` holds one entry for each rule that ran, most expensive first, summed over every package and build:
  `packages` is how many its analyzer ran on, dependencies analyzed for facts included, and `calls` how many times a
  dispatcher called its listener, 0 for a rule that walks on its own.
- `shared` holds the analyzers no single rule owns, most expensive first, each with its `kind`:
  `intermediateRepresentation` for the child's intermediate representation build; `dispatcher` for a dispatcher's
  walk less its calls into the listeners, which are billed to their rules; and `analyzer` for any other several rules
  read, such as `inspect`. A kind the driver does not know is refused.
- `load` is the load's phases, each summed across the goroutines that ran it, so each runs past the load's wall.
  `listChildrenCpuMicroseconds` is the CPU of the go commands the listing ran, which no thread of this process spent.
- `processCpuMicroseconds` is every CPU microsecond the process spent up to the record. The rows (rules, shared, the
  load's own phases and measuring) are said against it, and what they leave is printed as its own line, what no row
  measures, never spread over the rows.
- `extraBuildsFromSource` is how many builds beside the host's the run checked, written only
  when there were any and absent otherwise. None of them restored anything from the host's run, since a timed run keeps
  nothing for them, so every package of every build was checked from source and the rows include that work
  (#4y4qd3z). The driver says so in a sentence beside the table, so the rows are never read as a run that restored.

`rules` and `shared` are `[]` when empty, never left out, and the driver refuses a record missing either. When
the thread clock cannot be read, `unavailable` says why, every CPU figure is 0 and means nothing, and the counts are
still real; the driver then leaves the CPU columns out rather than print zeros:

```json
{
    "kind": "timing",
    "unavailable": "this platform has no per-thread CPU clock",
    "processCpuMicroseconds": 0,
    "load": {
        "listCpuMicroseconds": 0,
        "listChildrenCpuMicroseconds": 0,
        "parseCpuMicroseconds": 0,
        "parsedFiles": 24,
        "typeCheckCpuMicroseconds": 0,
        "typeCheckedPackages": 3,
        "exportDataCpuMicroseconds": 0,
        "exportDataPackages": 37
    },
    "rules": [{ "name": "cohere-go/consistency-no-shouting", "cpuMicroseconds": 0, "packages": 3, "calls": 640 }],
    "shared": [],
    "measuredCalls": 0,
    "measuringCpuMicroseconds": 0
}
```

The driver prints the record as TypeScript's timing table under the lint line, and under `--json` writes it
through as a `timing` line before the summary (schema/CohereOutput.schema.json). A run under `--timing` is a
measurement, so the run cache never replays it and never records it.

### `inputs`, just before `summary`

```json
{
    "kind": "inputs",
    "files": [
        "/…/go.mod",
        "/…/go.sum",
        "/…/p/p.go",
        "<goroot>/VERSION",
        "<goroot>/bin/go",
        "<goroot>/src/fmt/print.go"
    ],
    "directories": ["/…", "/…/p"],
    "probed": ["/…/.git"],
    "absent": ["/…/Cohere.jsonc", "/…/staticcheck.conf", "/go.work"],
    "trackedIgnored": [{ "index": "/…/.git/index", "root": "/…", "scope": "" }]
}
```

Additive within contract 3, and written once, just before the summary, or the `timeline` record under `--timeline`:
by cohere-go in a check run whose load ran, and by cohere-swift in a check run that described its project
(#nkk91tv), unless an Xcode build's package state could not be read, since what it read is then not all known. It declares what the run's
verdict was decided from, so the driver can replay that verdict without starting the child when nothing it
names has moved: `go list`, SwiftPM and the children read in subprocesses and in their own processes, where the driver
cannot observe them. cohere-go's record names:

- `files` are the files whose bytes the verdict can depend on: every file of every package in the loaded graph, the
  standard library's and the module cache's too, the project's census, every module's go.mod, each module root's
  go.sum and `vendor/modules.txt`, the go.work in use and its go.work.sum, PATH's `go`, the `bin/go`, `VERSION` and
  `go.env` of the toolchain that ran (one in the module cache when `GOTOOLCHAIN` switched), the go env file, the
  settings file, a staticcheck.conf at or above an analyzed package, the ignore files, exclude file and git index of each
  repository a module of the root lies in, and the files read to tell whether a generated file's generator is one of
  ours. A file in the build cache is never one: go writes it during the run, and its bytes follow from what is named.
- `directories` are the directories whose listing decides which packages or files exist: every directory under a
  module root, or a local replacement's, that `./...` could reach, the package and embedded directories among them, and
  every one the census or the look for a generator listed, at its real path. One may hold another module's root, as a
  module nested in another has it. None is in the build cache or below a directory whose name starts with `.`, such as
  `.cache`, since a listing the run writes into would never let one replay. One above the project's own root, which a
  go.work that uses `..` gives, moves with everything beside the project, so the driver records no such run and says
  why. The standard library's and the module cache's directories are the toolchain's and pinned versions', which the
  files above stand for.
- `probed` (#954wsqn) are the directories the run only asked about, a repository's `.git` and a directory a link was
  followed to among them. The verdict depends on each being there and on nothing in it, so the driver holds one to
  being the same directory still and never to its listing, which every git command moves.
- `absent` are paths whose absence the run depends on: a go.work in each directory above a module root while none
  is in use, and each of the files above that is not there. An ancestor is only ever named this way, as a path. One in
  a directory `directories` names is left out, since its appearing moves that listing.

cohere-swift's record (`RunInputs.swift` says why each is enough) names:

- `files`: every file below each root a build reads, as each package's description names them (#5ssmnpm), the
  root's, its local packages' and its path dependencies' outside it: each target's folder, resources and header search
  paths, what a C-family target's includes and module maps read outside its folder, each package's manifests and
  `Packages/`. A package whose description cannot bound what its build reads, one with a target applying a plugin,
  passing a compile flag that may read a file or including what the scan cannot place, and a path dependency SwiftPM
  could not describe, is walked whole, and the run names each and why on stderr in one `note:` line; an Xcode root is walked whole with each package its project links. Each is walked as the
  build-input snapshot walks it: no directory whose name starts with `.` is entered, so neither `.git`, `.build` nor
  cohere's `.cache` is, and everything else is, ignored by git or not, with the hidden files in each walked directory
  but `.DS_Store`. A folder beside the targets that no build reads is not named. Beside them, every target's sources,
  each package's `Package.swift` and `Package.resolved`, the ignore files, the repository's git config and the git
  index the file set consulted, a `.git` file a worktree points through, the settings file, and the toolchain's
  files: the `swift`, `xcrun` and `xcodebuild` PATH finds (and `xcodegen` at a spec's root), the `swift` xcrun names
  with `swift-frontend`, `swift-build` and `swift-package` beside it, the toolchain's `ToolchainInfo.plist`, its
  Xcode's `version.plist`, and each SDK's `SDKSettings.json`. A remote dependency's checkout lives in the child's
  scratch and is pinned by the resolved file.
- `directories`: every directory those walks listed, every directory the file set's walk listed (a hidden one it
  entered among them), and the directory holding each target source. None is in cohere's cache directory, which
  the file set's walk no longer enters, since the driver writes its table there after every run.
- `absent`: each of the files above that is not there, a `.git` in each directory from a package up to its
  repository, and a `.swift-format` in each directory from a file of ours up to the repository.

The driver adds what only it knows: the settings file it handed the child, the child binary it ran, the `swift`
its own `swift --version` went to, and for a child built from the working tree, that child's sources. A Swift
record lists every directory whose listing it read, so the driver records no directory holding a file beyond
those: a git config in `.git`, or a toolchain's binary, is decided by its own signature, never by a directory every
git command or install moves. Which toolchain xcrun would pick, and how the child was chosen, are keyed rather than
named (internal/driver/swift_run_cache.go), since a replay asks neither.

`trackedIgnored` (#m1daxxk) names each git index among `files` that the run read only for what it decides of a walk:
which paths its ignore rules exclude are tracked, and which are gitlinks. Each entry is the index, the root of the
repository it belongs to, and the directory the run walked, relative to that root and slash separated, `""` for the
root. cohere-go names the index of each repository a module of the root lies in, scoped to the nearest directory
holding every module there. cohere-swift names the index its file set read whole (#jem2gsa), scoped to the nearest directory holding every path the file set asked it
about, the package's root and each target source, local and path packages' among them, so `""` when they lie in
different subtrees of the repository: a scope too wide only costs a miss, and one too narrow is a stale replay. Both
read the repository's rules alone, case sensitively (#jgk8ppa), a worktree's shared `info/exclude` among them, as
the digest reads them. The driver keys such an index on `gitignore.TrackedIgnoredDigest` over that scope rather
than on its bytes, which git rewrites on a `git status` and on every `git add`, so a replay survives what decides
nothing. An index the reader cannot read whole, a split or sparse one among them, is keyed on its bytes as an index
not named here is. A reader before it ignores the field, and keys every index on its bytes.

Every path is absolute and cleaned, each list is sorted, without duplicates, and `[]` when empty, and two runs over
an unchanged tree write the same record. A superset only costs a miss, and a path left out is a replay that goes
stale, so whatever the load, or a later cache of the child's, reads to decide a verdict must be named here. A
check run whose load failed, or that asked for no load, writes none, nor does a Swift run that could not describe its
project, and the driver records nothing for either.

### `timeline`, cohere-go's, the last before `summary`, only under `--timeline`

```json
{
    "kind": "timeline",
    "timed": true,
    "stamps": [
        { "label": "main.begin", "wallMicroseconds": 3200, "userMicroseconds": 2100, "systemMicroseconds": 900 },
        {
            "label": "host.load.end",
            "wallMicroseconds": 412000,
            "userMicroseconds": 1630000,
            "systemMicroseconds": 210000
        },
        {
            "build": "windows/amd64",
            "round": 1,
            "label": "check.analyze.begin",
            "wallMicroseconds": 618000,
            "userMicroseconds": 2410000,
            "systemMicroseconds": 260000
        }
    ]
}
```

Additive within contract 3, and cohere-go's alone: under `--timeline` it says when each phase of the run and each
build began and ended, so a reader sees where the wall time went. It is written once, the last record before the
summary, after `inputs` when there is one, and never in a run that did not ask, which the driver refuses as a
broken stream, as it does a second one and any record but the summary after it. The child refuses `--timeline` on a
run that is no check, `--rules`, `--rules-enabled`, `--version` and the editor's save, by name with exit 2, rather
than accept it and write nothing. cohere-swift refuses `--timeline` and writes none.

Each stamp holds its wall from the moment the child package initialized and the process's user and system CPU from
the process's start, all in microseconds, so the cores busy between two stamps are their CPU's difference over their
wall's. The two start at different moments, so the first stamp's CPU over its wall is no figure. `stamps` are in the
order taken, which is the order of their wall, and `[]` when there are none, never left out.

A stamp's `label` names a moment, such as `host.load.end`, `handover.begin` or a build's `gate.taken`. `build` is the
extra build the stamp is of, its name as the lint record's `builds` name it, and omitted for the host's run and the
run's own steps. `round` is a load's: 1 for a load that runs again after its first, as the long-line wrap's load or a
reload for a question does, 2 for the next, and omitted for the first. A check carries the round of the load it runs
over, so a run's only check can read 1. No two stamps of a record share their build,
round and label. Begins and ends do not always pair: a run with no extra build stamps `handover.begin` and no
`handover.end`, and a build that fails or finds type errors stamps no `end`.

The switch changes nothing of the run: the cache, the builds' width and every finding are what they are without it.
`--timing` does change a run's shape, turning every cache off and running the builds one at a time, so a run under
both writes `timed` true, omitted otherwise, and the driver says so beside the table. When the process's CPU clock
cannot be read, `unavailable` says why and every CPU figure is 0; the wall is still real, and the driver leaves the
cores out rather than print zeros:

```json
{
    "kind": "timeline",
    "unavailable": "the process's CPU clock could not be read",
    "stamps": [{ "label": "main.begin", "wallMicroseconds": 3200, "userMicroseconds": 0, "systemMicroseconds": 0 }]
}
```

The driver prints the record as a table, each stamp's build, round, wall and the cores busy since the stamp before
it, and under `--json` writes it through as a `timeline` line before the summary (schema/CohereOutput.schema.json). A
run under `--timeline` prints another run's clock if replayed, so the run cache never replays it and never records it.

### `lint`

```json
{
    "kind": "lint",
    "findings": 3,
    "rulesRun": 15,
    "filesWalked": 149,
    "nodesVisited": 412233,
    "elapsedMilliseconds": 96,
    "reusedFrom": "",
    "rulesSilent": ["cohere-swift/consistency-no-print"],
    "rulesWatchedAndQuiet": 9,
    "crashes": [{ "file": "/…/X.swift", "error": "…" }],
    "notJudged": [{ "file": "/…/Y.swift", "reason": "…" }],
    "rulesScopedOff": { "cohere-swift/consistency-no-print": 12 },
    "rulesNotConfigured": [],
    "configNote": "",
    "filesReplayed": 140
}
```

Rendered by the existing lint line and coverage printers:
`lint: 3 findings — 15 rules over 149 files, 412233 nodes visited, in 96ms`, followed by the rule
coverage, crash, and config notes. `reusedFrom` names the phase whose walk was reused (`fix`), and
the line then says so instead of printing a duration.

`notJudged` names each file cohere-swift's typed rules did not judge where nothing of its own failed on it, and
why (#qbwphz7). It is additive within contract 4 and left out when there are none; cohere-go writes none. The
file's code does not type-check, or it uses code of ours that does not, which only a `--lint` run meets, since a
type error stops lint in a run whose types phase ran; the check that would have described it never started or
failed; or a rule asked whether a module is the project's own while a target's could not be told. What is
cohere-swift's to mend stays in `crashes`: SourceKit failing on a file, a demangler that will not load, a symbol it
cannot place or read, an Xcode target's settings nobody could read, and a file nothing describes in a run whose
check finished. A file is in one of the two, never both, and `crashes` wins; the driver refuses a record that names
one in both. Only a file some typed rule applies to is named, and its typed verdict is neither read from the store
below nor kept. Every other rule judged it, so it is in `filesWalked` and counted as checked.

`reason` is a clause that follows "since", worded for one file or many, and never names the file, so the driver
groups by it and prints it as it came, once with its count, and the files below it under `--verbose`:

```
  3 Swift files not judged by the typed rules, since the code there, or code it uses, doesn't type-check; `cohere --types` shows why
```

The footer counts them, `⚠ 3 Swift files not judged by the typed rules`, and `--json` lists them in the summary's
`gaps.notJudged`, each with `file`, `reason` and `language`. Any makes the run incomplete, so it exits 1 and is never
replayed, and a summary calling the run complete over one is a protocol error.

`filesReplayed` counts the files of `filesWalked` whose every rule's verdict was read from the
child's lint verdict store, `<scratch>/lint-verdicts.json`, rather than computed this run
(#da5fx6d). It is additive within contract 3, as `changedFiles` is: cohere-swift always writes it, a
stream from a child before it has none, and a driver that does not read it loses only the
count. Every other field reads as it would without the store: a replayed file is still in
`filesWalked` and `nodesVisited`, its findings are written, and it counts toward each rule's
coverage, so a run that replayed and a run under `--no-cache` write the same stream but for this
field and the elapsed times. A verdict is replayed only under the key it was kept under. The store
is keyed as a whole by the child (the executable's sha256) and the enabled rules with their
options. Each file is keyed by its bytes, its path and its package root, both with links resolved,
its target and the target's kind, and a standalone script's platform. Its typed rules' verdict is
also keyed by the index record that describes the file as it stands, by store and record name (a
content address of what the file's names resolve to), and by the modules the package owns. Never
kept: the package rules, a typed verdict sourcekitd answered, a typed verdict for a file no source
described, a verdict holding a rule's failure, and a file whose text moved during the run. Under
`--no-cache` nothing is read or kept, and the count is 0. A file the compiler examined this run, one
whose record the types phase's check wrote or that its in-process check asked sourcekitd about, is
left out of the count though its verdict was read, since the driver reads the count as the files
no phase checked (#se9msvb): so a standalone script, checked on every run, is never counted.

cohere-go writes `filesReplayed` too, always, since #q5bqgkx. Its cache restores packages, not files
(`cache` below), so for a Go run the count is the files of `filesWalked` that only packages the
findings cache restored hold: a file of a package analyzed from source, as a package's own file is
when its test variant is analyzed beside a restored package, counts as computed, and so does a file
of a package an earlier wave of the same run analyzed. Like `filesWalked`, it counts the host's
build. The driver reads it from either child into the summary, `checked` and `cached`
splitting `filesInScope` as a TypeScript run's do and `cache.filesReplayed` beside them, and a
record from a child that sends none leaves every walked file checked.

cohere-go's lint record carries `offReasons` (#v11k0g2), additive within contract 3 and
cohere-go's alone: for each rule the settings' go block turns off and explains under its `reasons`, the
reason, as `"offReasons":{"cohere-go/consistency-no-utils-file-name":"Off until ..."}`. It is always
written, `{}` when no off is explained, so a driver tells a child that explains its offs from one
that never does: it prints a reason beside its rule in the coverage, as `off: ...`, and marks a
rule off with no reason given, which only a project outside our tiers can have. cohere-swift writes
none, and its offs are marked neither way.

cohere-go's lint record carries `withheldAsGenerated` and `withheldAsCopied`, additive within contract 3
and cohere-go's alone: by rule, how many findings of our own rules it dropped because their file is
generated, or a copy of upstream source, as `"withheldAsGenerated":{"cohere-go/x":2}`, each `{}` when
none. The driver says them so a withheld finding is never invisible (#gqy2c8a): counted in the
footer when there are any (`3 findings withheld in generated files`), by rule under `--verbose`, and
in the summary's `withheld`, `{"asGenerated":{...},"asCopied":{...}}`, on every Go run. Neither is a
gap, and neither moves the verdict. cohere-swift writes neither, and its summary has no `withheld`.

cohere-go's lint record carries `findingsAccount` (#p34jyy2), additive within contract 3 and cohere-go's
alone: what became of every finding its rules made, so a finding a step loses is named rather than read
as a clean run:

```json
{
    "kind": "lint",
    "findings": 9,
    "findingsAccount": {
        "made": 14,
        "taken": 6,
        "printed": 9,
        "dropped": { "duplicate": 4, "fromAnotherBuild": 5, "suppressed": 1 },
        "unaccounted": [{ "rule": "cohere-go/asmdecl", "file": "/…/a_arm64.s", "count": 1 }]
    }
}
```

`made` is counted as each rule reports, every build's and placed package's, and `taken` counts the
findings a build beside the host's took from the host's run rather than make. `printed` is the lint
record's `findings`, and `dropped` counts each finding the phase did not write where it was dropped,
by why, `{}` when none:

| Reason                 | The finding is                                                                                                    |
| ---------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `duplicate`            | one its build holds already, as a rule that reaches one place in two ways makes                                   |
| `generated`            | one of our own rules' in a file another party's tool generated                                                    |
| `copied`               | one of our own rules' in a copy of upstream source                                                                |
| `writtenByCgo`         | in what cgo wrote for a package that imports "C": its own file, or the name it gave one of C's in a file of ours  |
| `crashed`              | of a rule that did not finish on the package, or in a file cgo's translation of which was not read: see `crashes` |
| `replacedByHost`       | in a function body the build left to the host, whose findings there it took                                       |
| `ignoredByGit`         | in a file git ignores                                                                                             |
| `ignoredBySettings`    | in a file the settings' ignorePatterns leave out                                                                  |
| `inRepositoryOfItsOwn` | in a file of a repository below the module that is its own                                                        |
| `outsideNamedPaths`    | in a file outside the paths the run was narrowed to                                                               |
| `checkedWherePlaced`   | in a file its placed package's build checks, and reports on, instead                                              |
| `placedUnchecked`      | in a placed file the project record says no build checks, and why                                                 |
| `placedNotOurs`        | in a file the settings place only so a package compiles, which the project does not hold                          |
| `suppressed`           | withheld by a `//cohere:ignore` comment                                                                           |
| `fromAnotherBuild`     | another build's too, and written once                                                                             |
| `notInEveryBuild`      | of a rule that keeps only what every build reports, and some build did not                                        |
| `judgedWhereCompiled`  | about a `//cohere:ignore` comment, by a build that leaves the file out, where another compiles it                 |
| `ruleOff`              | about a `//cohere:ignore` comment, by a rule the settings turn off                                                |

A reason counts only while it is true of the file. In a file the project's census lists, Go, assembly or
another language's beside them, it is the one the step that dropped the finding gave. In any other, as an
output of cgo in the build cache, it is the one the run knows the file by, whatever the step:
`writtenByCgo`, `placedNotOurs`, or `crashed` for a translation of cgo's it could not read as its file. A
finding in a file the run knows by none is unaccounted. `unaccounted` is each rule
and file whose two sides differ, sorted by file, then rule, and absent when there are none: `count`
findings made that were never written nor dropped for a reason that holds, or, below 0, written or
dropped more often than made. `made` and `taken` together are always `printed`, every count of `dropped`
and every `count` of `unaccounted`, and the driver refuses a record where they are not, or whose
`printed` is not its `findings`. `made`, `taken` and `dropped` move with what the findings cache held and
with the builds a run checks, so they are no part of the verdict; `unaccounted` is.

A run with anything unaccounted is never complete: the child writes `complete` false, the driver refuses
a summary that calls it complete, the footer names the first places (`3 findings lost: cohere-go/asmdecl
in a_arm64.s and 2 more`), `--json` lists every one in the summary's `gaps.findingsUnaccounted`, and the
run cache never records it. Every run whose lint phase ran writes the account, so a Go run whose lint
record has none fails too, as `no account of what became of the findings` and `gaps.noFindingsAccount`,
whatever its summary says: a driver never reads a missing account as one that adds up. cohere-swift
writes none, and its runs say nothing of it.

cohere-go's lint record carries `childProcessesAfterLoad` and `childProcessesAfterLoadNamed`
(#sktb2y8), additive within contract 3 and cohere-go's alone: how many go commands the run started
after its first load began, and each by go and its first arguments, sorted, as
`"childProcessesAfterLoad":2,"childProcessesAfterLoadNamed":["go list -e -f","go list -m -json"]`. On
darwin go starts a child with fork, which marks the whole address space copy-on-write, so each child
started once the child's heap has grown makes every resident page fault again; a run of
every build with builds beside the host's starts every go command they need before that load, and
reads 0. A run of one build starts its lister's two beside its census (#q9ezwvw), and reads 0 too,
except under `--timing`, where it starts them inside its first load, as it always has. Both are absent
when none started, and no key and no verdict reads them. They count the go commands of the run's
cached loads, which are every load the host's lint and its builds make: a load with no cache account, as
the rename's, records none, and neither does a go command x/tools or go/build starts on its own, so a 0
says nothing wider than that.

cohere-go's lint record carries one more field, additive within contract 3 as the types record's
are, so a driver that does not read it yet loses only what it counts:
`"cache":{"on":true,"hit":412,"missed":3,"written":3,"unstorable":0,"factsDropped":1,"factsSkipped":0,"waves":1}`.
It is what the child's per-package findings cache did, by package. Every package the load reached,
each analyzed package and test variant and each dependency, was either `hit` or `missed`, or
restored from the system cache (see `standardLibraryFromSystemCache` below). A hit is
restored from its entry, and no analyzer runs on it. A package's key holds its dependencies' keys, so
an edit misses every package above the one edited, though most come out of an analysis as before.
So the packages whose own inputs moved are analyzed first, and each package above them is then
restored by a second key, its own inputs and what the analysis of everything below it came out as
(its types without positions and the facts it exported), when that key holds an entry and every
answer of a fact computed on demand that the entry read of another package still holds; what still
misses is analyzed together, so `waves`, the times the lint phase analyzed packages, is at most 2,
and 0 when everything hit. A package one of whose findings names a file outside it, as vet's
structtag names the line of a field embedded from another package, never takes the second key. On
the load from source a hit by its first key is neither parsed nor type-checked, and its types are
read from the entry's export data only when a package that missed imports it; one restored by its
second key was type-checked, since only the first wave could say it would hit. A miss is checked
and analyzed from source. Of the misses, `written` got an entry, and `unstorable`
held what no entry can hold, a fact gob cannot encode or types export data cannot carry, so it got
none and is checked again next run; a miss that is neither had a load error, had a rule fail on it,
or its write failed, which the child says on stderr. `factsDropped` counts the facts the written
entries left out because nothing outside their package can name their object, such as a wrapper
closure printf marks: no importer can look such a fact up, so leaving it out changes no finding.
`factsSkipped` counts the restored facts whose object the package's export data does not hold, which
no importer can name either, once for each analyzer whose action restores them. A build restores a
package's facts only where a pass above it inherits them, so it counts only the facts of the
restores it makes, never those of a package it restored that nothing it analyzed imports. The
record's count is the host's run's alone, so this describes the extra builds' own counts, which the
record does not carry. The entries live in `go/` in the project's cache directory, `COHERE_CACHE_DIRECTORY` or
`<root>/.cache/cohere`, beside the driver's own cache. The cache changes no finding and no other field of any record: a run with it and a run under
`--no-cache` write the same stream but for this field and the elapsed times. Under `--no-cache` the
child reads and writes no entry, and every count is 0 with `"on":false`. A project with cgo of its
own is cached the same way, its packages with cgo files keyed on the cgo tool's outputs.

cohere-go also keeps a system cache: the Go standard library's entries, one table for each build
context, in the user's cache directory (`$COHERE_SYSTEM_CACHE` when set, an absolute directory, and
otherwise `cohere` in the directory Go's `os.UserCacheDir` names), shared by every project the same
child checks. Each table is keyed on everything its entries read: the child's own identity, the Go
version, the target, cgo, the go flags, and the analyzers that learn facts with their options, and
each entry in it on its files' bytes by their paths below `GOROOT`. A standard-library package whose
key matches is restored from it, in a cached run and under `--no-cache` alike, since those entries are
of cohere and the Go installation and nothing of the project's tree; any mismatch computes it.
`"standardLibraryFromSystemCache":258` counts those packages, every build's summed, which are neither
`hit` nor `missed`, and is written only when it is not 0. Under `--no-cache` it, and `factsSkipped`
of what it restored, are the only counts that can be other than 0, with `reloads`. Under
`--no-system-cache` the child neither reads nor writes the system cache. A system cache the run
cannot keep, a directory it cannot find or write, is never an error: the run computes what it would
have held, and `"systemCacheNotKept"` says why in one line, written only when there is a reason.
`"systemCacheWritten"` counts the entries the run's builds added to their tables, summed, and `"systemCacheOff":true`
says the run was under `--no-system-cache`, each written only when not 0 or false.

A few facts are computed only when a rule asks of a function (#w7zmvat), from the function's
package's syntax, which a restored package does not have. Every entry a run writes holds every
answer of its package, computed whole under its key, as the system cache's entries do, so a question of
a restored package reads its answer from the entry and reloads nothing. An entry can still hold
only some, as one a run writes when computing them all would need a package it restored and
nothing answers. A question of a restored package that nothing holds an answer to is never
answered "no fact": the pass is handed a placeholder and runs on, so it names every package it
needs, and the run loads those again from source, never restoring them, and runs again; the pass
that ran on placeholders is dropped unwritten, until a round needs no package it did not load
already. `"reloads":2` counts the packages so loaded and `"reloadRounds":1` the rounds, each written only when it is not 0.
Beside them, `"replays":35` counts the questions answered by replaying the order the push walked a
package in, which a cold run makes too; it is written only when it is not 0. A package loaded again that still cannot answer is a crash naming it, never a quiet answer.

`"problems":2` counts what kept the findings cache from being read or written in the lint phase,
the host's build's and every other build's alike (#27r8r24): keys that could not be computed, an
entry that could not be encoded, a write that failed, or an entry an extra build could not write
through. The child says each one on stderr, as `the findings cache: ...`, and the count carries
them into the record, so a run read only through `--json` still shows its cache could not be
written. A problem never changes a finding. Of the misses whose write failed, only the first is a
problem, so `"writeFailed":412` counts every one, every build's, and a store that refused 412
writes says 412. Each is written only when it is not 0.

`"packs"`, additive within contract 3 and cohere-go's alone, is what the extra builds did with their packs,
every build's summed (#b2t9xmf), and each build's record carries its own as `"packs"` too: `{"read":14,
"missing":0, "recordsServed":10920, "recordsStale":0, "recordsMissed":0, "shardReads":512, "written":0}`. Each extra
build keeps one pack of each store it reads records from, its findings cache's and the system cache's, a single file
holding every record its last run read or wrote there, named by the build's context and the child, and the system
cache's by the project too, so another build, child or project never reads it. The build reads it once before it
reads its hits, rather than open each record. A pack also holds, for each shard directory of the store its records
were read from, the directory's modification time taken before they were read, and a record is served only while its
shard's time is still that one: the store changes a file only by adding or removing a name in its shard's directory,
so any write, removal or trim there since moves it, and the record is read from the store, as a run with no pack
reads it. A shard the run itself writes to after reading its time is read from the store for the rest of the run, a
reload's included, and its time is not kept in the pack, so the next run reads it from the store too. A time within
two seconds of the clock when the run read it is never trusted, as git distrusts a file
changed in the second it read it, so a file system with coarse times cannot hide a write later in the same tick. `"read"` counts the packs read whole, and `"missing"` those there were none of, as on a
build's first run or a new child's, which is no refusal. `"recordsServed"` counts the records the packs served, for
which no record file was opened, `"recordsStale"` those a pack held whose shard had moved, and `"recordsMissed"` the
records asked that no pack held, each read from the store, found or not. `"shardReads"` counts the shard times read,
each shard of each store once a run whatever the builds. Everything past the record is read as without a pack, its
body and export data from the store, so a record a pack serves whose body or export data the store no longer holds
is a miss, checked from source. `"refusedBy"` counts each pack that was there and was ignored whole, by the first word
of why: `unreadable`, `short`, `sum`, `version` or `malformed`, and is absent when none was; a pack carries its
format's version and one sha256 over its contents, and no record is ever served from one that does not match them, so
a build whose pack was refused reads its store as it would with none, and its findings are the same. `"written"`
counts the packs written at a build's save, or by a build that ran none, as one whose load found type errors, which
happens when its run read or wrote a record its pack did not hold, a shard's time moved, or its pack was missing or
refused, so a warm run whose packs served every record writes none.
The system cache's trim counts a pack in its size cap and deletes it once unread for five days, as any entry there.
The project's store is never trimmed, so its packs are kept in a directory of the child that reads them, and the
first pack a run writes there removes every other child's, file by file, so they stay one for each build. Beside
each pack the store keeps an empty marker that the build has run under that child, named as the pack is, in a `ran`
directory the removal never reads, written once and only stat'd after (#s8e6z0n). A marker says the build's restore
ran, not that its store holds entries: a build that failed to type-check marks its run too, so a tree whose every
extra build was broken and is then fixed takes one slow run, its builds checking from source, and settles after it.
The host's build keeps no pack, and a run with no extra build writes no `"packs"`.

`"hostReadCold":"buildPacksMissing"`, additive within contract 3 and cohere-go's alone, says the host's build read its
findings store cold (#s8e6z0n). A host whose store holds every package restores nearly all of them, so it keeps for
the extra builds only what it checks from source, and a build whose own store holds nothing then checks every package
itself, one build at a time. So when the run's lint phase checks at least one extra build, each restoring from the
host's run, and every extra build's pack of the findings store is missing, under either loader, and so is its ran
marker, which the first pack write of another child never removes, all of which a stat of each tells before the
host's first restore, the host looks up nothing in its store, by first key or second, checks every package from source
and keeps each for the builds, which restore from it as on a cold run. It writes no entry the store holds already, so
a warm store stays exactly as it was, and a store new to the child is filled as on any cold run, each entry's second
key with it. The system cache is read and written as always, and so is each build's own store. `"hit"` is then 0 and
`"missed"` every package the host reached outside the system cache; the field is absent when the host read its store
as always.

Under `--build-dependence`, with a store, cohere-go keeps block 1's dependence record of each package the host
checks beside the package's entry, and reads it back for each package it restores, so its graph of the host is built
from records rather than syntax (#6a3kjvz); the cache record then writes `"dependenceRecords"`, additive within
contract 3 and cohere-go's alone, absent from every other run: `{"read":1308, "written":0, "backfilled":0,
"aliasSkipped":0, "unreadable":0}`. `"read"` counts the records found under their packages' keys, `"written"` those
written beside their entries, `"backfilled"` the packages restored by their own key with no record, checked once more
so their records are written, `"aliasSkipped"` those restored by a second key's alias with no record beside the entry
the alias leads to, which go without one, and `"unreadable"` the records that did not decode, each a problem, whose
packages are checked from source so their records are written again, one restored by its own key counted in
`"backfilled"` too and one by an alias in `"aliasSkipped"`. `"droppedAfterBackfill":0`, written only when not 0,
counts the hits made misses in a load that backfilled any: a backfilled package asks the facts of everything below
it. `"aliasRead"`, written only when not 0, counts the packages restored by a second key's alias whose record is the
one beside the entry the alias leads to, read in place of their syntax as `"read"`'s are (#6a3kjvz piece 4). A record that could not be written counts in `"writeFailed"`. The standard library the host restores from the
system cache's table has no entry in the store: when the switch loads it from source for its graph, its packages' records
are written into the store under keys derived from each package's own standard-library key, the child and the
toolchain, and read back by a later run in place of that load (#6a3kjvz). `"standardLibraryRead"`,
`"standardLibraryWritten"` and `"standardLibraryUnreadable"` count those, each written only when not 0, and a
standard-library record that could not be written counts in `"writeFailed"` too.

cohere-go checks a file under every build our own files constrain on, the host's and the fewest others under
which every file compiles at least once (#72n9mq0), unless `--host-build-only` names the host's alone (#qqyq61s), and
when it checks more than one it writes `builds`, additive within contract 3, the host's first:

```
{
    "builds": [
        { "target": "darwin/arm64 cgo", "host": true, "compiledFiles": 412, "analyzedPackages": 349,
          "findingsAdded": 0, "findingsDropped": 0 },
        { "target": "windows/arm64", "host": false, "compiledFiles": 398, "analyzedPackages": 351,
          "findingsAdded": 6, "findingsDropped": 1 }
    ]
}
```

`target` names the build as `GOOS/GOARCH`, with ` cgo` when cgo is on and its tags after `tags`. Every build
analyzes every package its load holds, through a findings cache of its own keyed on its target, cgo and flags, and
`analyzedPackages` counts those of ours, the ones it took from the host's run without analyzing them again included,
so it is the same number cached and cold; a build whose load found a type error analyzes none. The findings, the withheld
counts and the crashes above are the merge of every build's: a finding stands if any build that compiled its file
and analyzed its package reports it, but for a rule whose findings stand only where every such build reports them
(U1000, and each staticcheck check whose documentation says so), and a `//cohere:ignore` is unused only if it is
unused in every such build. `buildtag` and `directive` also judge the files a build leaves out, so each build applies
the `//cohere:ignore` comments of those too, for these two rules alone: in a file no build compiles, a comment naming
another rule is neither used nor unused, since that rule never ran there (#kvngxvc). `findingsAdded` counts the
findings that stand which this build reported and the host's did not, and `findingsDropped` those it reported that the
merge left out. A run of one build writes no `builds`, so its record reads as it always has. A file no build compiles
stays a named gap, in the summary's `gaps.unchecked`, and its exclusion reason in the project record says why no build
compiles it rather than which constraint the host's build fails: `no target platform compiles it: !linux && !darwin` for
a file whose constraint only rules out the platforms the project's files name, which a target in the settings' go block
can check (#ntamp9e), `only another architecture than the host's ...`, or `a program of its own, ...` (#rkw4xcn).

The editor's save, `--stdin-filepath`, checks no build, the host's or another's (#8ckjpag). It answers with one file's
text, what `--fix` would write for the buffer, and writes no record. It loads at most the file's package and what that
imports, under the host's build. So a mistake that only another platform's build can see is no part of its answer, one
the buffer itself makes among them, and the next run over the saved file reports it.

A type error only another build finds is a finding of that build, so the lint phase writes it as a compiler finding
record, after the types phase has ended, and the lint record counts it in `typeErrors` (#rw6tg3a), additive within
contract 3 and written only when it is not 0. The phase's finding records are `findings` plus `typeErrors`, and the
driver refuses a lint record whose two counts do not add up to the records that came with it.

Each build's entry says what it covered that no other build did, additive within contract 3 (#ytnvt8k), each field
absent when there is nothing to count. `filesAlone` counts the files of ours in scope that only this build compiles
and that a rule ran on. `notLinted` lists the files of ours in scope that the host's build leaves out and no build
analyzed, absolute and sorted, each under the first build that compiles it, and `notLintedReason` says why: a build
whose load found a type error analyzes no package (`"the windows/arm64 build compiles it, and its load found a type
error, so it analyzed no package"`). The project record names such a file `checked by` its build, since it is written
before any build runs, so the driver reads `notLinted` and names those files as not checked, `not linted: ` and
the reason, in the summary's `gaps.unchecked` and the footer's count, rather than as checked by the build.

An extra build restores from the host's run each package its own findings cache does not hold whose own files,
module and import map are the host's and whose every read of other packages reads the same in the build: the
objects its type check reached, the rules' lookups, the facts its analyzers read and the answers it asked, each
compared by what an importer can observe of it, never by bytes. Its findings and facts are then the host's, so the
merge is the one checking it would give. Each count below is written only when it is not 0: the host's
`"entriesKept":349` counts the packages it kept an entry of for the other builds, and an extra build's
`"untouched":280` the packages the host kept that its walk left untouched, restored unjudged and never analyzed,
since nothing they import, at any depth, changed in the build, their findings the host's and their files the host's
checked files, never a gap, `"takenFromHost":210` those of them that are packages of ours, which `analyzedPackages` counts too,
`"visited":21` those its walk visited, each judged,
`"restoredFromHost":301` the packages it restored, `"declinedAtLoad":12` those its load checked after all, since
what they read of types did not hold, and `"declinedAtCheck":3` those its check declined, since a fact or answer they
read did not. `"declinedBy"` counts each decline, and each package never restored, by why: `ownInputs` (its own files differ), `noHostEntry`, `neverRestorable` (what it read cannot be recorded, as with cgo), `readsUnknown`, `exportData` (its export data did not read), `typeReads` (a type it read), `lookups` (a rule's lookup), `factReads` (a fact), `deprecations` (a deprecation), `answers` (an answer that differs) or `unnamedAnswers` (an answer its record could not name, so the build could not check it).
`"reloadRounds":2` counts every time the build was loaded again, and `"reloadRoundsBy"` each of those under every
reason it had: `hostDecline` (a package its check declined, at most 2 such rounds) or `missingAnswer` (a question
reached a restored package with no answer of it kept). `"writtenThrough":301` counts the packages it restored whose
entry it then wrote to its own findings cache, once their restore held, so its next run hits them there rather than
check them from source, since the host, hitting its own store then, keeps nothing to restore them from; under
`--no-cache` nothing is written, and it is absent. `"systemCacheRestored":290` counts the standard-library packages
the build restored from the system cache's table of its own build context, and `"systemCacheWritten":12` the entries
it added to that table, each absent when 0. `"sharedBodyHits":1561` counts the packages a build hit in its own
findings cache or the system cache whose body it took from the run's memo of decoded bodies, the bodies the host's
run read from either store and those an earlier build read, rather than read and decode it again. Under
`--no-cache` the host's hits in the system cache fill the memo still, so a build whose standard library records name
the bodies the host read counts them; a body the host never read counts in every build that took it after another
read it, and which build read it first turns on the schedule when builds run side by side, so two runs of one tree
can count otherwise. It is absent when 0, as when the host read no body from either store and no build read one
another had. `"packs"` is what an extra build did with its packs, as the cache record's `"packs"` sums them, absent on
the host's record. `"inheritedFiles":40` counts the distinct files an extra build took
the host's findings of at least one syntax-only rule on, rather than walk them again in a package it checked from
source, since such a rule's findings on a file are the file's alone, and `"inheritedFindings":12` the findings it took,
each rule's on each file once. `"standingDeclarations":6` counts the standing declarations an extra build's confined
rules took the host's findings in, rather than hear those function bodies again, under `COHERE_STANDING_BODIES=1` on
the body reach census's path, each counted once per file of each package that took it, and `"standingFindings":9` the
findings they took there, each absent when 0. Under `--timing` nothing is restored from the host, and nothing inherited,
so every figure is of work that ran.

Each build's record also says where its time went, each figure in wall milliseconds and written only when it is not
0: `"loadMilliseconds":1200` loading the workspace and `"lintMilliseconds":2400` running the rules, every reload
included, an extra build's `"decideMilliseconds":310` deciding which packages restore from the host's run, summed
across the goroutines that decided, so it can exceed the load and lint it ran within, and the host's
`"keepMilliseconds":180` keeping its packages for the other builds, within its lint: their keys, which a run without
a store computes only for this, and what each entry holds of the run's answers, since the entries themselves are
encoded when a build first asks for them, and the host's `"waitMilliseconds":40`, how long the other builds
waited after its lint for its walks of what each package read of others to end, before any could start. An extra
build's `"shareGateWaitMilliseconds":900` is how long its first load waited at the share gate, in a run without a
findings store, for every build to arrive and then its turn (#ghb3rcn); its `loadMilliseconds` leaves that wait out,
so a build's load time is its own whatever its position.

An extra build's record also says what weighed its lint (#b2t9xmf): `"checkedFromSource":120` the packages of its
whole graph its loads checked from source rather than restored, summed over every load, and `"packagesLoaded":1400`
every package its first load loaded, dependencies and test variants included. A build loaded again after a decline
also writes `"checkedFromSourceRounds":[20,100]`, each load's count in order (#k8gty9e); the first load's count over
`packagesLoaded` is the share that weighs its lint. `"checkedFromSourceAtGate":30` is what its first load would check
from source as it reached its type check, every package not restored, where a run without a findings store holds it
at the share gate (#ghb3rcn), written whatever the run: a lower bound on that first count, since a restore decided
late can still decline, and over `packagesLoaded` the share the gate reads, so a tree whose gate and final shares part
widely is findable from the record. The extra builds' lints
share a budget of one whole build: each takes that share of it once its load has ended, or all of it at or above one
half, so no two near-full builds lint at once, and they are admitted in the order they became ready, a light build
never passing a heavy one already waiting. `"lintWaitMilliseconds":850` is how long its lint waited for that weight,
written only when it is not 0, and `"lintWaited":true` whether it waited at all, so a wait under a millisecond still
reads as one. The host's record writes none of these, and none reaches a key or the verdict.

Beside `builds` cohere-go writes `"buildsAtOnce":3`, additive within contract 3: how many of the builds beside the
host's ran side by side, decided once (#b2t9xmf, #rmzehfg, #ghb3rcn). The first build on another platform comes first,
then every other in build order, the host's own before the other platforms (#awbzy9y). When the memory decides the
width in a run with a findings store, the first runs alone until its load has ended; there a collection measures the
live heap, the build's holding is that heap less the host's, measured the same way as the builds started, and the rest
start once the width is decided. A run without a store, under `--no-cache`, decides it at a share gate instead, and
so does a run with a store whose host missed at most 0.10 of the packages its store hit or missed, the
standard-library packages left out since the system cache holds them cold too (`$COHERE_SYSTEM_CACHE`, or else the
user cache directory, computed on a machine's first use and shared by every project), mostly restored (#ybjbqm2),
unless it judges each build's dependence (`--build-dependence`), whose builds restore nothing from the host, so every
share would be high and the measured rule is taken from the start: every build starts at once, lists, builds its
graph and restores, and waits before its type check, until every build has
reported its share there, `checkedFromSourceAtGate` over `packagesLoaded`, or ended. When every share is at or under
0.10, `"buildsWidthFromHostLive":true` says the width was decided from the host's live heap alone, each build's holding
taken as 1.2 times it. Otherwise the first build passes the gate alone and is measured as its load ends, its holding
taken as 1.2 times what it holds; the others' listings and restores are live then, so it reads high, which errs
narrow. Builds pass the gate in that order, each once every build before it has passed or ended, and a build after one
that failed is turned away there, before its type check. A run with a store whose host missed more, a cold fill,
takes no gate and no 1.2: there the gate cost about 3 CPU-s at cohere's root at every width tried, cause unmeasured,
while warm and after a leaf edit it read 0.07 to 0.10 s faster. A build is taken to
hold `"buildsWidthPeakFactor":3.5` times its holding at its lint's peak in a run with a findings store, and 2.5 times
under `--no-cache` (#hv090f4), each the largest ratio measured in its mode across 14 builds of two trees rounded up
to the next half, and the width is
`floor((limit - live) / (holding * factor))`, no more than the builds and at least one, and one at a time under
`--single-threaded` or a limit not read from the memory available. The slack adds one build past that, never two,
when it is fewer than the builds and one more fits by the largest ratio measured unrounded, 3.22 with a store and 2.16
without one, with 512 MiB to spare: `live + (width + 1) * holding * measured + 536870912 <= limit` (#ewkp7w0);
`"buildsWidthSlack":true` says it did, absent when it did not. Beside it, `"buildsWidthLiveBytes":2147483648` is the
host's live heap and `"buildsWidthBuildBytes":536870912` the holding budgeted each build, so a reader redoes the
arithmetic with the types record's `memory` limit, and two runs of one workspace are given the same width; all three are
absent when the decision needed none, because nothing could make the builds more than one at a time.
`"buildsPoolSize":16` is how many slots the run's one pool holds, which every load and check of the run shares, the
host's and every extra build's, so however many builds run side by side the run never runs more of that work at once
(#ckm0hsp): one per core, one under `--single-threaded`. Each build notes into its own buffer, and once every build has
ended their results are taken in build order and their notes in the order they started, up to and including the first
that failed in that order, so the records and stderr are those of a run one build at a time, byte for byte, but these
seven fields, which no key and no verdict reads. All seven are absent when `builds` is.

Under `--timing`, whose builds run one at a time, each extra build's record writes `"heldAtLoadEndBytes":1170372464`,
what it held beyond the host's live heap as its load ended, measured by a forced collection, and
`"heldAtLintPeakBytes":3555149280`, the most it held while its rules ran, sampled by one every quarter of a second, and
`"lintPeakOverLoadEnd":3.038`, the second over the first to the thousandth. That ratio is what `buildsWidthPeakFactor`
stands for, so a tree whose ratio passes it shows in one run: a build whose ratio passes the largest measured in the
run's mode, 2.16 for a timed run, which reads no store, is named with its ratio and the constant in the lint record's
`"buildsPeakProblems":["the build linux/arm64 held 2.170 times ..."]` and on stderr (#ewkp7w0), absent when none is. A
build under `--timing` restores nothing from the host's run, so it holds more as its load ends than one that restores,
and its ratio reads lower than the width's case.

Under `--build-dependence` in a run of every build, each extra build's record writes `"dependence"`, additive within
contract 3 and cohere-go's alone (#qkq4gx5): which of the host's package-level declarations the build can change,
observed only, so no finding, key or verdict reads it. A unit is a function, a type spec, or a var or const spec, and
it is dependent when its file is not one both builds compile, when an object it declares reaches a dependent object,
or when its body reads one by a kind of use the change reaches. `"workspace"` and `"dependencies"` each count
`"units"` and `"dependentUnits"`, their `"nodes"` and `"dependentNodes"` in syntax nodes, the `"packages"` with
units and the `"dependentPackages"` among them, those with a dependent unit or a unit only the build compiles, with
their `"dependentPackageNodes"`, and the `"buildOnlyUnits"` and `"buildOnlyNodes"` only the build compiles, which no
count of the host's holds. `"graphMilliseconds":900` is the host's graph, built once from its load for every build,
and `"judgmentMilliseconds":40` this build's judgment on it. Such a run reads the findings cache and the system
cache's standard-library entries (`$COHERE_SYSTEM_CACHE`, or else the user cache directory, computed on a machine's
first use and shared by every project) as any other run does, and its lint waits for the load to end. The host's graph
holds only what the host checked from source, so when it restored packages from export data the record writes
`"restored"`, additive (#ss4t5g6): `"packages"` it restored; the standard library among them is loaded from source
once a run, beside the host's lint, onto a graph of its own, `"standardLibraryPackages"` that load reached, in
`"loadMilliseconds"` for its list, parse and type check and `"graphMilliseconds"` for its graph, and judged per build,
`"standardLibraryUnits"` and `"standardLibraryDependentUnits"`, which `"dependencies"` include, so the totals are
those of a host that checked every package from source. Each object of a restored package a unit reads is answered by
its counterpart in that graph, found by its path: `"answered"` counts those, `"withoutCounterpart"` those whose path
names nothing alike there, and `"withoutPackage"` those of a package no graph holds, a warm store's say, the last two
called dependent, failing wide. `"standardLibraryFromRecords"` counts the standard library's packages its graph took
from the records the findings store keeps of them, which that load then skips, and `"standardLibrarySideLoaded"` those
it loaded, each written only when not 0. The host's record never writes it, and neither does a run without the switch.

Its `"facts"` is the build's facts census (#0ghk7vj), written once its lint has run. Under the switch every extra build
restores nothing from the host's run, so its facts are its own, and such a run is slower than a plain one. It reads and
writes its own stores as a plain run's build does, the project's and the system cache's (#wzre5eg), so it restores the
standard library the system cache holds under its own build context, and checks from source and writes there what it
does not. The standard
library the host restored from the system cache's table is compared through the table: its facts by their objects'
counterparts in the standard library's graph, its answers by the unit of that graph declaring each function, an answer
the build asked compared with the table's for the function the build's answer is about, never by the build's own
objectpath, which names a method by its place in a method set another build's files can change, and its units counted
beside the host's, a host unit's call into it among the calls. A fact about an object no
objectpath names, a function's local closure, has no side in the table and is left out, as is every fact of a package
an extra build restored. Every fact an analyzer exported about an object in a file both builds compile, or about
a package both have, is compared with the host's by the digest of its value, a fact only one build exported counting as
different, and so is every answer the fact resolver computed in both builds, by its encoding. `"kinds"` counts them
by `"analyzer"` and `"factType"`, an answer's type being `"answer"`: `"compared"`, `"equal"` and `"different"`, the
same three for the workspace's objects alone, `"askedInOne"` for answers only one build asked, a question rather than a
fact that moved, and up to three `"examples"` of a difference. `"workspace"` and `"dependencies"` count, by each unit's
scope, `"differingUnits"` and `"differingNodes"`, the units declaring an object whose fact differs, `"firstOrderUnits"`
and `"firstOrderNodes"`, the units the judgment calls independent that call one of those statically, the callers a
model judging each unit once would judge again, `"boundUnits"` and `"boundNodes"`, the same followed to a fixed point
that takes each such caller as differing in turn, an upper bound on what the facts compared reach, since a fact the
census leaves out (`"unkeyed"`) is never counted as differing, and `"callerUnits"` and `"callerNodes"`, every
independent unit that calls a dependent one, the most that facts through call bodies can put in play. Where the
standard library's graph is records, the store's, with no types, a restored package's facts are matched on both sides
by their objects' declaring units and names, the host's found by the name the records give each object, the build's by
its position, and an example names the build's object at its own position, or the unit's start, said so, where the
build has none. `"unkeyed"` counts the facts the census left out of a package the host restored whose graph is
records, and the build's answers it could not place in any package the graph holds; elsewhere a closure's fact, and a
host fact with no counterpart in a graph loaded from source, are left out uncounted, as before. `"unkeyedParts"` says
why, its parts summing to it:
`"unnamed"`, a host fact no record name reaches; `"closures"`, a build fact about an object no objectpath names;
`"unplaced"`, a fact whose object no unit declares or holds, with the build's facts of its package, kind and name, or
of its kind where it has no name; `"pathOnly"`, a host fact held by a method's or a field's path alone, which nothing
pairs exactly, with the build's facts of its kind in its unit that no named host fact claims; `"collisions"`, two facts
of one kind meeting under one unit and name on either side, which nothing tells apart, with the other side's fact
there, or where the host's meet, the build's facts of the kind in the unit; and `"answers"`, a build's answer about a
function, or about a parameter or result of one, that no unit of the graph places, or that two of the host's answers
meet at. Both are always written, since every count beside them leaves those out. `"withoutSyntax"`, additive
(#wzre5eg), counts the facts the census left out, on either side, of a package both builds have by one ID that the
build restored rather than checked from source, from the system cache or from its own store: the build has no syntax
of such a package, so none of its facts is compared, the standard library's in every build that restores it. A fact is
counted where it would have been compared, about the package itself or about an object in a file both builds compile,
one both sides hold counted on each, and so is each fact the build's entry holds by a path alone. It is always written
too: a census that counts no fact as different has compared only what `"kinds"` counts, and this says what it did not.
`"compiledInOne"`, additive (#w5dbvdm), counts the facts the census left out, on either side, of a package both builds
have by one ID, about an object in a file the two do not both compile: the other build has no such object, so the fact
is no comparison's, of a build that checked the package from source and of one that restored it alike, and neither
`"kinds"` nor `"withoutSyntax"` counts it. Each is counted on the side that holds it, and it is always written, beside
`"withoutSyntax"`: that says what was left out for want of the build's syntax, and this what was left out for want of
the other build's file. A package one build alone has is no census's, and its facts are in no count.
`"milliseconds"` is the comparison's wall time.

### `phase`

```json
{
    "kind": "phase",
    "name": "types",
    "outcome": "notReached",
    "elapsedMilliseconds": 0,
    "detail": "1 type diagnostics — lint findings against wrong semantics are noise"
}
```

`name` is `fix`, `types`, `lint`, or `unused`. `outcome` is `ran`, `skipped`, `notReached` or
`reused`; these are the phases.go outcomes, spelled in camelCase. The child writes exactly one
`phase` record per phase, every run, in pipeline order, including phases that did not run. A
missing phase record is a protocol error, for the reason `markRemainingNotReached` gives: a phase
absent from the report reads the same as one the reporter forgot.

A phase the caller did not ask for is `skipped` with the detail `not requested`, exactly, or for
unused `not requested — ` and how to ask for it. That detail is the only one that means nobody
asked, and it is not a gap: `--lint` asked for lint and got all of it. Any other `skipped` detail on
a phase that reports findings is a gap. The driver reads the command line too, the way the
TypeScript run does (no phase flag asks for fix, types and lint; `--fix`, `--types` or `--lint`
only for those named; any `--unused` flag for unused as well). So a phase it asked for that comes
back `not requested` is a protocol error, not a smaller run.

### `rule`, only under `--rules` and `--rules-enabled`

```json
{ "kind": "rule", "name": "cohere-swift/force-unwrapping", "severity": "error" }
```

`--rules` prints names, sorted. `--rules-enabled` prints `name<TAB>severity`. The development-build
note goes to stderr, as it does for TypeScript.

### `summary`, always last

```json
{ "kind": "summary", "findings": 4, "complete": true, "exitCode": 1 }
```

- `findings` is the sum of every `finding` record. The driver counts the findings it received
  and refuses a summary that disagrees. Two counts that should agree and do not are a defect.
- `complete` is false when any file, or any phase the caller asked for, that could have produced a
  finding did not run. A phase skipped as `not requested` is not one of them. The
  driver prints `this run did not check everything` from its own phase records anyway. A summary
  calling the run complete over a gap its records show (a requested phase not run, a file without a compiler
  record, a rule crash, a file not judged, an `unreadable` file) is a protocol error. The other direction is believed: a
  child that says it fell short where no record shows it is taken at its word.
- `exitCode` is what the child will exit with.

cohere-go's summary also carries `unguardedWorkspaceSums`, additive within contract 3 (#34r3v1y), only when one
of the run's go list commands ran beside a go.work with no side copy of it: each go.work.sum go may have rewritten,
sorted. In workspace mode go writes every sum it read that go.work.sum lacks, whatever `-mod` says, so the child runs
every go list with `GOWORK` at a copy of the go.work outside the tree, and spells what go prints from the copy's place
back as go spells it from the tree's. Where that cannot be made exact, as beside a vendor directory, the command runs
in the tree, and the summary names the file. It is a gap, never a failure: every file was checked, `complete` does not
move, and the driver names each file under `--verbose`, as `go list may have rewritten <path>`, marks the footer
`⚠ go list may have rewritten go.work.sum`, and names each in `--json`'s
`gaps.unguardedWorkspaceSums`.

```json
{ "kind": "summary", "findings": 0, "complete": true, "exitCode": 0, "unguardedWorkspaceSums": ["/work/go.work.sum"] }
```

cohere-go's summary also carries `goVersionsDiffer`, additive within contract 3 (#10jd42n), only when a load of the
run listed its packages through go list because the go command's `GOVERSION` is not the Go release cohere-go was
built with: `goCommand` is the one, and `builtWith` the other. cohere-go lists in its own process with the go/build
compiled into it, while go list reads files with the toolchain's own copy, so on another release it leaves the
listing to go list, which is exact and slower. It is neither a gap nor a failure: every finding stands, `complete`
and `exitCode` do not move, and a listing kept from an earlier run, which lists nothing, never writes it. The driver
says it once in the footer, as
`⚠ the go command is go1.27.4 and cohere was built with go1.27.1, so go list listed the packages, which is slower; install Go go1.27.1, or build cohere from source, to list in process`,
under `--verbose` in its account, and in `--json`'s summary as `goVersionsDiffer`.

```json
{
    "kind": "summary",
    "findings": 0,
    "complete": true,
    "exitCode": 0,
    "goVersionsDiffer": { "goCommand": "go1.27.4", "builtWith": "go1.27.1" }
}
```

cohere-go's summary also carries `placedPackages`, additive within contract 3 (#hkd0np1), only when the settings
place a package in another module: each placed package as `<module>/<package>`, sorted. Beside it,
`placedPackagesChecked` (#qabzp0w) counts the ones the run's lint phase loaded and judged, every one fresh, since no
cache answers for a placed package, and is left out when it judged none, as under `--types`. The driver refuses a
count above the packages named. The lint record's `filesWalked` and `filesReplayed` are the host's files alone, so
the driver says these apart: the footer as `1 placed package checked`, a replay of the whole run as
`1 placed package cached`, and `--json`'s summary as `placedPackages` with `checked` and `cached`.

```json
{
    "kind": "summary",
    "findings": 3,
    "complete": true,
    "exitCode": 1,
    "placedPackages": ["tool/placed_oracle"],
    "placedPackagesChecked": 1
}
```

cohere-go's summary also carries `storeSweep`, additive within contract 3 (#6vbh4x0), only when the run's sweep of the
project's findings store removed something or left something to remove. Every executable, a release or a rebuild, keeps
entries of its own there, and a run removes those of every other executable but the two used most recently, once every
finding is written and before the timing and timeline records. `removedFiles` is how many files it removed, at most
twice the files of the run's own entries or 10,000, whichever is more, and past 2 s no more than the run's own entries
hold, so a store that holds many sets comes down over several runs, and `milliseconds` is how long it took.
`identitiesLeft` counts the executables' sets still to remove, and `flatLayoutLeft` is whether the files an older
cohere kept in the store's own directory are, once no run uses them. `unrecognized` counts the paths it met and left
since no store writes them, a link or a person's file, each named on stderr. It is neither a gap nor a failure:
`complete` and `exitCode` do not move, and a run with no store, as under `--no-cache`, never writes it. The driver says
it under `--verbose` in its account, as `store sweep: removed 26,800 files of other executables in 1.4s, 12 sets left`,
marks the footer `⚠ the findings cache holds 1 path no store writes` when `unrecognized` is not zero, and carries it in
`--json`'s summary as `storeSweep`. A replay of the whole run starts no child, so it sweeps nothing and says none of
this.

```json
{
    "kind": "summary",
    "findings": 0,
    "complete": true,
    "exitCode": 0,
    "storeSweep": {
        "removedFiles": 26800,
        "milliseconds": 1412,
        "identitiesLeft": 12,
        "flatLayoutLeft": false,
        "unrecognized": 1
    }
}
```

## Exit codes

| Child exit       | Meaning                                                                                                              | Driver                                                                                              |
| ---------------- | -------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| 0                | summary written, `findings` 0, `complete` true                                                                       | exits 0                                                                                             |
| 1                | summary written, findings or an incomplete run                                                                       | exits 1                                                                                             |
| 2                | the child could not run: bad flag, contract mismatch, no package, toolchain missing, refused config (a `format` key) | prints the child's stderr, then `cohere: cohere-swift did not run, so nothing was checked`, exits 1 |
| other, or killed | crash                                                                                                                | `cohere: cohere-swift exited <code> without a summary, so nothing was checked`, exits 1             |

An exit of 0 or 1 without a `summary` record is a crash. An exit code that disagrees with the
summary is a protocol error. The driver owns the final exit code, and there is no path through
it where a run that did not finish prints green.

## Flags

| Flag                                        | Swift meaning in phase 1                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                         |
| ------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `--no-fix`                                  | Writes nothing to the project: no source, no `.build`, no `Package.resolved`. Builds go to the child's cache outside the project. A package is built from its own `Package.resolved` with resolution disabled, since SwiftPM keeps pins nowhere else, so one with remote dependencies and none fails by name; an Xcode project resolves into the child's scratch, held to a resolution the repository commits when there is one. The fix phase runs in check mode, recorded as `ran`: each file the formatter would rewrite becomes one `format` finding at its first changed line.                                                              |
| `--fix`                                     | Fix and format only.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                             |
| `--types`, `--lint`                         | That phase alone, as for TypeScript. A `--lint` run whose typed rules apply to a file still checks, skipped when no input changed, because those rules read the check's index and compile commands, the way TypeScript's lint still loads the checker (#q1574nq). Nothing the compiler said is reported, and types stays `skipped` as `not requested`.                                                                                                                                                                                                                                                                                           |
| `--format`                                  | Formatting is on by default for Swift, unlike TypeScript, where it waits on parity with the existing gate. For Swift that parity is measured: swift-format 604.0.0 as a library is byte-identical to `xcrun swift-format` on 952 of our files. The flag is accepted and changes nothing.                                                                                                                                                                                                                                                                                                                                                         |
| `--format-all`                              | Accepted and changes nothing. Swift formats every file in scope by default, because formatting all of Presence costs a few seconds, not the minutes that made TypeScript format only changed files. Named paths still narrow the scope.                                                                                                                                                                                                                                                                                                                                                                                                          |
| `--format-only`                             | The fix phase narrowed to formatting, as TypeScript's `--format-only`: no rule is asked for a fix, and types, lint and unused are skipped as not requested, so nothing is compiled. With `--no-fix` it is the format gate: each file the formatter would change is a `format` finding, and nothing is written. `--format-all` widens it to every file. Named with `--fix`, `--types`, `--lint`, `--unused` or `--no-format`, the run is refused with exit 2.                                                                                                                                                                                     |
| `--no-format`                               | Formatting left out of a bare run, `--fix` or `--no-fix`, as TypeScript's `--no-format`: the fixers run, types and lint run, and no file is formatted or reported unformatted. The `fix` record counts nothing formatted, its `formatScope` says formatting was left out, and its `formattingNotChecked` puts `💅 formatting not checked` on the footer. Named with `--format`, `--format-all` or `--format-only`, the run is refused with exit 2.                                                                                                                                                                                               |
| `--no-cache`                                | Every phase from source, as TypeScript's `--no-cache`. The run uses a scratch of its own in the system's temporary directory and removes it when it ends, so it reads no package description, build, compiler record or index a run before it left, and writes nothing to the project's `.cache`. Every cache the child keeps lives under its scratch, so this is all of them. It costs a cold build.                                                                                                                                                                                                                                            |
| `--covered-packages`                        | Prints one `coveredPackages` record after `provenance` and exits 0, building nothing: `checked` is the root and each local package inside it whose files a run at this root checks, and `vendored` each local package under `Vendor/`, whose files the run lists as not checked. It comes from the run's own traversal (manifests only), so the driver can skip a nested package a run already covers (#sxs26s3). At an Xcode root `checked` is the root alone: a local package the project links is outside it and runs as its own. Paths are absolute, standardized as Foundation spells them; compare after resolving symlinks on both sides. |
| `[paths]`                                   | Narrow fix, format and lint to the scope. Types still reports the whole package (see `types`).                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                   |
| `--settings-source <file>`                  | The settings file the driver read for the child, which reads no settings file itself (#znqn563): the one the driver's `--lint-configuration` named, or else the root's `Cohere.ts`, or its `Cohere.jsonc` where it holds no `Cohere.ts`. Every message about the settings names this file, and the inputs record names it there or absent. Given with `--settings-json` and only with it, when there is a file: one without the other is a usage failure, exit 2.                                                                                                                                                                                |
| `--settings-json <file>`                    | What the driver read of `--settings-source`, as plain JSON with no comments, the file alone and never its `extends`, and the only settings the child reads. The driver writes it in the project's cache directory and rewrites it only when its bytes change, and the inputs record never names it, since a rewrite with the same contents must not stop a replay.                                                                                                                                                                                                                                                                               |
| `--settings-candidate <file>`               | Repeated: each name whose presence decides the root's settings, `Cohere.ts`, read, and `Cohere.jsonc`, refused. The inputs record names each there or absent, so either appearing misses the replay, and with no source the note for a root without settings names the first. None when `--lint-configuration` named a file. `--lint-configuration` itself is not accepted.                                                                                                                                                                                                                                                                      |
| `--fix-passes <n>`, `--single-threaded`     | As for TypeScript.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `--rules`, `--rules-enabled`, `--version`   | `rule` and `provenance` records.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                 |
| `--unused`, `--unused-all`, `--unused-deep` | The `--unused` report: `unused` and `unusedCoverage` records after lint, never counted as findings (see those records). Today it holds `unused-import` and `unused-declaration`, each with its own `unusedCoverage` record. It reads the index the types phase writes, so on a run without types it reads the last check's and counts every file that check did not see as it stands as not checked. A bail before it (a file that does not parse, a type error) records `unused` as `notReached`. `--unused-all` and `--unused-deep` ask for nothing more yet and run the same report.                                                          |
| `--duplicates`                              | The driver's for Swift, never given to the child, which has no duplicates report: the run checks as it would and prints a duplicates report that did not run, saying why. cohere-go answers it with a `duplicates` record (see that record).                                                                                                                                                                                                                                                                                                                                                                                                     |
| `--timing`                                  | Go takes it: cohere-go writes one `timing` record after lint (see that record), which the driver prints as TypeScript's timing table. Not implemented for Swift yet: cohere-swift refuses it with exit 2 and names the flag.                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `--timeline`                                | Go takes it: cohere-go writes one `timeline` record just before the summary (see that record), which the driver prints as a table. Not implemented for Swift: the driver refuses it by name against a Swift root, and never gives it to the child.                                                                                                                                                                                                                                                                                                                                                                                               |
| `--host-build-only`                         | Go takes it: cohere-go checks the host's build alone, and names each file only another build compiles as a gap, where without it every build is checked (#qqyq61s). Not implemented for Swift: the driver refuses it by name against a Swift root, and never gives it to the child.                                                                                                                                                                                                                                                                                                                                                              |
| `--explain <file>`                          | Not implemented for Swift yet. The child refuses with exit 2 and names the flag. A flag that is accepted and ignored reads as a run that did what was asked.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                     |
| `--tsconfig`                                | Meaningless for Swift. The driver refuses it against a Swift root.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                               |
| `--directory`                               | Resolved by the driver into `--root`.                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                                            |

## Config

Rules are configured in the `swift` block of the project's settings file, `Cohere.ts`. Keys are `cohere-swift/<rule>`,
and values are severities and strictness options, never allow lists or ignore names.

A value is a severity, or an array of a severity and one object of options. Only a rule that reads an
option may be given it: today that is `cohere-swift/file-length`'s `max`, a whole number at or below the
standard
2,000, which the rule then judges by. An option no rule reads, a value of the wrong type, a `max`
above the standard one (an allowance) and more than one object are each refused by name with exit 2, never
dropped (#4x9h976). The block holds only `rules`, and a rule name cohere-swift does not have is refused the
same way, as is any other key in the block (#naazhm0).

**Formatting is not configured.** Swift has one standard format, built into cohere-swift
(`Sources/CohereSwift/Format/StandardSwiftFormat.swift`, ruled 2026-10-03 in #mg4dgjm), the way
TypeScript's Prettier options live in one block of the Nexus tier. Every file cohere-swift owns is
formatted with it, and nothing a repository carries changes it.

A `.swift-format` at or above any file cohere-swift owns, up to the repository root (the package itself
outside git), is a finding, never a stop (#bj5egnw): one `format` finding at its line 1, an error, rule
`cohere-swift/consistency-require-formatting`, messageId `leftoverConfiguration`, saying to delete it and
to bring any setting it needs to the standard format instead. Types and lint run as they would, so one run
shows the whole tree. Only formatting is skipped while the file is there, since that is where the two
formats would pull the same lines apart, and a writing run never formats: the fix record says so in
`formattingNotChecked` (see `fix`). A `.swift-format` above the repository root belongs to someone else
and is not looked at.

A `format` key in the settings file, at the top level or in the `swift` block, is refused by name with
exit 2 before anything is checked, as a bad flag is. The refusal names the file and the key and says to
remove it, and to bring any setting it needs to the standard format.

**Where the config lives.** The driver reads the settings file beside `Package.swift`, `Cohere.ts`, or the file
`--lint-configuration` names, and hands the child its settings (`--settings-json`) and the
file's name (`--settings-source`). When there is none, every rule runs at `error`, and every run says so in
one line naming the defaults in force and where a config would go:
`  config: no Cohere.ts beside Package.swift, so every rule ran at error — put one at <root>/Cohere.ts to change that`.
That is not the permissive default the TypeScript loader refuses. The TypeScript loader refuses to
lint with nothing configured because the output would look like a clean run. Here, every rule runs,
and the line says why. Approved by @system_cohere, 2026-10-01.

The line travels in the `lint` record as `"configNote"`. It is empty when a config was read, and the
driver prints it under the lint line whenever it is not empty.

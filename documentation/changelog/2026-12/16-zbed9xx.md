A `Cohere.ts` may name the `runtimes` its TypeScript runs in, each with its own tsconfig and the roots of its
program. cohere reads and checks the block, refusing a bad name, a missing tsconfig or an empty `roots` by file and
key, and `--print-configuration` names each runtime and whether the file asked about is one of its roots (#zbed9xx).

Each runtime's files are type-checked under its own tsconfig. After the fix phase, a runtime's program is built from
its roots, the project files a glob matches or whose prologue holds a directive, and from every declaration file the
project's tsconfig includes, so an ambient `*.svg` module or a `declare global` serves a runtime as it serves the
project. It reports the type errors of every project file it holds, the ones it reaches by a type alone included; the project's own tsconfig reports the
files no runtime holds. A type error found by two runtimes is one finding naming both, `(Node, WebBrowser)` at the end
of its line and `runtimes` in `--json`, and `--verbose` gives each runtime its own `types under` line. A runtime whose
roots match no file, ignored files aside, is refused by name, since a runtime that checks nothing can't read green.
A submodule's own `Cohere.ts` names the runtimes of its files, and each repository's runtimes root only the files its
settings govern; a submodule's runtime is named by its path, `libraries/base: Node`, since two repositories may each
name a Node, and two names that differ in case alone are refused. A runtime whose roots match none of the files its
settings govern, read from the repository's own listing, is refused; one that roots none of a project's files but some
elsewhere, as a runtime the root's settings write for a project discovered below them, is noted in that project, named
in `--json` under `gaps.runtimesNotChecked`, and left unchecked there. A runtime reports only the files its tsconfig
type-checks, so a file it skips, under `noCheck`, `skipLibCheck` or JavaScript without `checkJs`, stays the project's
own program's to report, and one that checks none of its files is noted the same way. The footer counts every runtime
a run did not check, `⚠ 1 runtime not checked`, so such a run never reads plain green. Each runtime keeps its own types
cache, in `.cache/cohere/runtimes/<Name>`, keyed on its name, its roots and its own tsconfig chain, so a warm run
replays what that runtime's program found before and never another's.

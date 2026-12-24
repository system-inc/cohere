Each runtime lints the files it loads at run time, under its own tsconfig's globals, so a rule that reads types judges
`document` in a WebBrowser file as the DOM declares it, and the project's own program lints the rest, a file every
runtime reaches by a type alone among them. A finding two runtimes make is one finding naming both, as a type error
is, and a run that only lints builds the runtimes for their walks. Each runtime is walked right after its own type
check, so at most one runtime's program stands beside the project's own. Fixes still run on the project's own program
alone, so a fixable finding only a runtime makes is reported and not fixed, and `--explain` explains under the
project's own tsconfig. In a file a runtime type-checks, a repair from a rule that reads the program, its checker or
its options, lands only when every runtime that type-checks the file reports the same finding with the same edit, and
that runtime's type check of the file, run over the repaired text before anything is written, finds nothing new: so
prefer-const lands where every program agrees, while `Object.hasOwn` is held where a runtime's lib lacks it. Each
runtime is built and asked in turn, only on a run with such a repair, which on an ahra-sized tree costs about 1.3 to
1.6s for one runtime of 2,600 files and nothing on a run without one. A held repair's finding says why, `not fixed:
WebBrowser does not report it` on its line and `fixHeld` in `--json`, and the footer counts them, `⚠ 1 repair held`,
as `repairsHeld` does in the summary; a repair that reads no program still lands. In a file a runtime lints, a dead
directive is removed when every runtime that lints the file finds it dead alike, and held, and said so, otherwise.
`--no-fix` and `--fix` decide alike. Which files a runtime holds is read before the fix, and only on a run with such a
repair, from the project's program, or from that runtime's own program, built for it, when the two resolve imports
differently, `checkJs` turning `allowJs` on and the target choosing the module kind among it, when their `types` or
type roots differ at all, when the type packages both load lead to a project file, as a workspace link in
node_modules can, or when a file it reaches carries a `/// <reference>`. A suppression is reported unused only if
every program that linted its file left it unused.
Each runtime's cache keeps its lint findings beside its types, keyed as they are. A dynamic import a runtime can't
resolve, `import(name)`, is a named gap, `gaps.runtimeUnreadImports` in `--json` and `⚠ 1 dynamic import not read` on
the footer, and the unused report counts an export as used when any runtime's program refers to it (#zbed9xx).

A folder's name spells its words out (#zyq63kk): `consistency-no-abbreviated-folder-name`, a check discovery makes
on every folder its walk enters, so a `docs/` of Markdown is judged, for TypeScript, Go and Swift projects alike.
Its words are policy/NameWords.json's, today `docs` as documentation, which file names are judged by too and
identifiers never are. The outermost offending folder is reported once, at its path with no line, counted as a
finding, and fails the run; a `--directory` or `--tsconfig` run of a whole project judges its folders too. It is
keyed in `rules` as `unused-disable` is, on in `cohere:style` as an error, and a settings chain that does not
load fails the run rather than reading it as off. With a finding standing, a single project's run
takes the several-projects path: its project runs as a child, `--verbose` ends on `1 project • 1 folder finding`,
and `--json` carries two summaries, the project's and the folder check's, labelled `. (folders)`.

cohere's own `docs/` is `documentation/`, and `internal/docs_data/` is `internal/documentation_data/`, package
`documentation_data`, so the folder check reads cohere itself clean (#zyq63kk). The website's data is
`documentation/generated/` from here, written by `go run ./internal/documentation_data/tools/generate`, and a reader
of `docs/data/` follows it at its next copy or pin. `documentation/` holds no Go, since the go command ignores a
package named documentation: every language's rule names, which the Go file-name rule and the folder check read,
are `internal/rule_names`, a Go file the same generator writes and its freshness check holds, where they were an
embed of `rules.json`.

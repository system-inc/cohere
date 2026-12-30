A disable comment in use for a rule that asks where an import leads stays when another fix lands in its file (#khbxe5z).
A fix that sorted an import's names, or wrote its module's name as an alias, had the rules asked again about the new
text, and there every import led nowhere on a Mac or on Windows, and on any system one whose module's name the fix had
written. So `boundaries/dependencies`, `nexus/consistency-require-test-beside-subject` and
`nexus/localization-no-untranslated-value` found nothing, their comment was taken out as unused, and the next run
reported the code. `--fix` and an editor's save both did it. The rules are now told of each import what a program over
the new text says.

`nexus/consistency-require-test-material-in-tests-folder` lost its comment another way, on any system: once a fix had
moved the lines, it reported a test's import where it stood before. It now reads the new text. And on a Mac or on
Windows, no fix landed in a Worker's main that enters its environment first, since a later pass took the import that
enters for a missing one.

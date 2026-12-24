A root that's a Go workspace or a Swift package is format-checked too: when it holds JSON, Markdown,
YAML or anything else the house formatter reads, outside every TypeScript project's directory, the run
adds a `Format` project there, the format phase alone, so a misformatted file in it fails the commit gate
as one in a TypeScript project always did. It needs no file of its own, and the summary counts it.

The format walk never enters `testdata`, whose fixtures are what their tests read, and the account counts
each one it skipped.

A declared submodule the root's `ignorePatterns` name isn't read by the nested format check, and a note
says so.

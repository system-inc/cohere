Go. A directory with a `go.work` or a `go.mod` is a Go project, checked by cohere-go, which is
`cohere` itself run as a child of itself (`cohere go-language`), so there is nothing more to install. A
repository holding TypeScript, Swift and Go gets one report and one footer, counting each language's
projects, and the worst exit wins. A workspace checks every module its `go.work` uses, and a module
no workspace uses runs on its own, with a note when a workspace above it leaves it out. A cohere-go
that crashes, prints nothing or stops early is reported as nothing checked, never as green.

A failure cohere prints is one sentence: its first letter capitalized and a closing period, as in
`cohere: No tsconfig.json, Package.swift, go.work or go.mod in /repo or any directory above it, ...`.
A path, a file, a quoted value or another tool's output at the end keeps its spelling. A script that
matched the old lowercase opening of a failure line should match the new one.

The errors that name the markers cohere looks for name all four.

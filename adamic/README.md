# adamic

cohere written in Adamic, the language that compiles TypeScript's syntax to native code with types it proves.

## What this folder holds

The port of cohere into Adamic: every tool cohere's Go runs (the lint rules, the formatters for TypeScript, CSS,
JSON, YAML, Markdown and GraphQL, gitignore, suppression and the rest), rewritten as `.a` files Adamic compiles,
with `.ts` where a piece still has to reach Node. It was written inside Adamic's own repository, under
`stage1/cohere`, as Adamic's first real program, and moves here so it lives beside the Go it has to match.

It arrives in steps, each its own change:

1. This folder and its README.
2. The port and the fixtures it reads, copied from Adamic's repository at a named commit, with no Go.
3. A step in steward that runs this folder's tests as a Loom job.
4. The Go test suite that holds the port to cohere's Go, as its own module here, listed in `go.work`, with the
   Adamic compiler pinned as the submodule `libraries/adamic`. Adamic pins cohere in turn, so that submodule is
   marked `update = none` and a plain `git clone --recurse-submodules` of cohere never follows the loop.

Adamic's repository keeps the port's history: `git log` there, at the commit each step names, is its blame. The
records of the port's past runs (logs, evidence, validation) stay there too.

## Why `.ts` is still here

Adamic's standard library doesn't exist yet. It comes after Adamic 1.0.0, when Adamic compiles TypeScript's own
compiler natively and passes TypeScript's tests. Until then a `.a` file can't read a file or start a process, so
the pieces that have to are `.ts`. Each becomes `.a` once the library can carry it.

## How it's judged

cohere's Go is the oracle. Every port answers byte for byte as the Go does: findings, fixes, suggestions and
formatting. Where they differ, the port is fixed, or the Go's owner is told the Go is wrong. The port is never
made to disagree with the Go on purpose.

The tests need clang, Node, TypeScript's source and the Adamic compiler, so they run as a Loom job, never on
Shackler or a developer's machine. A change to anything they read needs a green job at its own commit before it
integrates.

## Where it's going

When the port does everything cohere's Go does, byte for byte, in `.a` alone, it moves into Adamic's repository as
`adamic cohere`, which judges TypeScript, `.a`, JSON, CSS, Markdown, YAML and GraphQL on the compiler's own type
graph. Today's Go cohere then stays frozen as the checker for Go and Swift.

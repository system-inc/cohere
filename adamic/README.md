# adamic

cohere written in Adamic, the language that compiles TypeScript's syntax to native code with types it proves.

## What this folder holds

The port of cohere into Adamic: every tool cohere's Go runs (the lint rules, the formatters for TypeScript, CSS,
JSON, YAML, Markdown and GraphQL, gitignore, suppression and the rest), rewritten as `.a` files Adamic compiles,
with `.ts` where a piece still has to reach Node. It was written inside Adamic's own repository, under
`stage1/cohere`, as Adamic's first real program, and lives here now beside the Go it has to match.

It was copied from Adamic's repository at adamic 7cd9a8fbe7f66e1aa10fedf0bc82f4eacf30f595: the `.a`, `.ts` and
`.mjs` sources, each rule's descriptors, the gaps inputs and the upstream license files. At that commit, Adamic's
repository keeps the rest: the port's history (`git log` there is its blame), its Go tests that hold it to
cohere's Go, the fixtures and recordings those tests read, and the records of its past runs.

## It sits here untouched until Adamic is ready

The port type-checks only against Adamic's prelude, and its tests run only through the Adamic compiler. cohere
neither pins Adamic nor runs it, so until Adamic is ready nothing here can judge the port whole, and cohere's
Cohere.jsonc leaves `adamic/` out of its checks with that reason. Adamic is ready when it lowers TypeScript's own
compiler natively and passes all of TypeScript's tests (#3xnakvg). Then cohere starts judging the port, its Go
tests come back from Adamic's history, and the work of making it byte for byte resumes.

## Why `.ts` is still here

Adamic's standard library doesn't exist yet. It comes after Adamic 1.0.0, when Adamic compiles TypeScript's own
compiler natively and passes TypeScript's tests. Until then a `.a` file can't read a file or start a process, so
the pieces that have to are `.ts`. Each becomes `.a` once the library can carry it.

## How it's judged

cohere's Go is the oracle. Every port answers byte for byte as the Go does: findings, fixes, suggestions and
formatting. Where they differ, the port is fixed, or the Go's owner is told the Go is wrong. The port is never
made to disagree with the Go on purpose. That holds from the day cohere starts judging it again.

## Where it's going

When the port does everything cohere's Go does, byte for byte, in `.a` alone, it moves into Adamic's repository as
`adamic cohere`, which judges TypeScript, `.a`, JSON, CSS, Markdown, YAML and GraphQL on the compiler's own type
graph. Today's Go cohere then stays frozen as the checker for Go and Swift.

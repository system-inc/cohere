A Go file only another build compiles (another `GOOS`, cgo, a build tag) is never read green over. A run
checks every build the project's files name beside the machine's and merges their findings, so only a file
no build compiles stays a gap, listed with its reason under `--verbose` and in `--json` as `gaps.unchecked`.
A run that checked more than one build says `N builds` in its footer, and `--verbose` and `--json` name
each. `--host-build-only` checks the machine's own build alone and names each file only another build
compiles as a gap, `⚠ 21 Go files not checked`, and the exit is unchanged; a Swift run, a TypeScript
project and a root with no Go project each refuse it.

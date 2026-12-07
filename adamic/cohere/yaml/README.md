# YAML formatting slice

Build and format a file to stdout:

```sh
# Runs in adamic at 7cd9a8fbe7.
source /workspace/adamic-tools/env.sh
go run ./cmd/adamic build adamic/cohere/yaml/YamlDriver.ts -o /tmp/adamic-yaml
/tmp/adamic-yaml input.yaml
```

For source Node, use `node --disable-warning=ExperimentalWarning oracle/node.mjs adamic/cohere/yaml/YamlDriver.ts input.yaml`.
The parser and printer use Go cohere's default file formatting options. See
[Gaps.md](Gaps.md) for exact coverage, proving programs, mutants and validation.

[PERFORMANCE.md](PERFORMANCE.md) records the original full formatter throughput.
[SPEED.md](SPEED.md) records profiles, optimizations and the final before/after comparison.

It mirrors Go cohere's `internal/format/yaml` with `yaml/cst`, `yaml/compose`, `yaml/unist`.

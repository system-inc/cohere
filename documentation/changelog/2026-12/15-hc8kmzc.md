`--cache-directory <absolute path>` keeps every cache of a run in that folder in place of `<root>/.cache/cohere`,
each project's below it as there and a nested repository's format record too, so nothing cohere keeps lands in the
tree it judges, and a judge step can run beside others. A relative path is refused. `--no-cache` still reads and
writes nothing, and every key is proven by content, so a folder shared across trees replays only what its keys
match (#hc8kmzc). A run of one project given the flag replays an unchanged tree from the run cache, as one
without it does, where before the flag kept it off the record and a warm run checked everything again, and a run the
run cache never records says under `--verbose` and in `--json` which argument keeps it off (#1rckjwz).

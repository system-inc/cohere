A run no longer ends green over a file that doesn't parse (#5cpafvg). Only the formatter reads a stylesheet, a YAML or
GraphQL file, or a JSON file or script outside your tsconfig, and a broken one was said only under `--verbose`. Every
run that formats now names each at the line where its parser stopped, as an error, and exits 1, and one the type check
already reports is said once. Expect new errors on files that aren't the language their name says: a Helm chart's
`templates/`, a scaffold's template sources, JSON with an object on each line. Name those in `ignorePatterns`, each with
its reason, and a file kept broken on purpose the same way. One limit: a script with an old octal number, `0755`, is
refused though Node runs it; write `0o755`.

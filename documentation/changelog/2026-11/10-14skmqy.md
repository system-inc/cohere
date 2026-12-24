A project below its repository's root is formatted by the repository's ignore files and index, as `git
check-ignore` decides from there: a `.gitignore` above the project applies, and a file git tracks under a pattern
that matches it is formatted. A walk that can't read the index, a split or sparse one, says why under `--verbose`
and in `--json`'s `gaps.indexFallback`, since a tracked file then reads ignored.

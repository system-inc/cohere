A run at a project's root now fixes and formats its submodules, every one they declare included, as it does the
project's own files; until now it only reported a submodule's drift, and a run inside each submodule had to write it.
A submodule that holds somebody else's code is named in the root's `ignorePatterns` with a reason, which keeps a
run from reading or writing it at any depth, and before taking this release, check that every such submodule is
named there. The root's `ignorePatterns` reach inside a submodule, and a dead suppression there is removed like any
other. `--no-fix` still writes nothing, and a run started inside a submodule still writes only that submodule and
what is below it (#s1jv8bs).

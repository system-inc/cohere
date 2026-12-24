A rule stopped on a file, since it asked TypeScript for more types than its checker works out, now fails the run, as a
crash does, and the run says which rule and which file without `--verbose` (#yrws4jw). Its verdict there is missing, so
a run that passed said more than it knew. No rule is stopped for how the run was shared out any more. Whether the
checker gives up on a type can rest on what it worked out before, so on several checkers a rule could be stopped for a
type that `tsc` works out on one. Where a rule is stopped, cohere now checks the project once more on one checker, file by
file in the program's order, and asks every rule again there. What still stops a rule stops it on any machine. That
second look costs about what `--single-threaded` does, `--verbose` says how long it took, and a run that stops no rule
pays nothing. An editor's save doesn't wait for it, and leaves out the fixes that rest on types.

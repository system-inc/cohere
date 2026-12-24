cohere's cache directory ignores itself. The run that creates `.cache/cohere` writes a `.gitignore` in it holding
`*`, so a run in a repository whose rules say nothing of `.cache/` leaves `git status` as it found it, where a cold
run left `.cache/` untracked. The driver, cohere-go's store and cohere-swift's scratch each write it,
whichever creates the directory first, and never over a file that is there. A `.cache/cohere` an older cohere made
is left as it was, and `--verbose` still says when the project's own `.gitignore` doesn't ignore it.

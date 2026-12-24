A profiled TypeScript run reads and records the project's findings and types as the same run without `--profile`
does (#nxxaehc), so a profile of a run after an edit shows the work that run does. It walked every file through
every rule before, and said nothing. It is still never replayed or recorded whole, and `--no-cache` beside the
flag profiles a cold run.

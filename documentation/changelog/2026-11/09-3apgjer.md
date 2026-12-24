`--timing` covers Go. A Go run under it prints what its CPU went to in the shape of TypeScript's table: each
rule's CPU from each analyzer's own thread clock, most expensive first with its share, the intermediate
representation's build and each dispatcher's walk as rows of their own, the load's list, parse, type-check and
export data, and what share of the process's CPU the rows cover, the rest named as what no row measures. `--json` writes it as a `timing` line, and the run cache never replays or
records a `--timing` run. A Swift run still refuses it.

A file the TypeScript program compiles under a `testdata` directory is format-checked (#rsq6txd). The format walk
still never enters testdata, and a fixture no program claims is never judged, but a file a project's program
compiles is in format scope wherever it sits, under the walk's other rules (git's ignore rules, `ignorePatterns`,
nested projects), and a run that names a directory keeps those files under it. The format scope line says how many
program files it found there and how many are not on record as formatted, as in
`· and 2 of 3 program files under testdata`, or with just the 3 when all are. `--json`'s summary carries
`formatJoinedFromTestdata`, the program files found under testdata whether or not they are on record, absent when
none.

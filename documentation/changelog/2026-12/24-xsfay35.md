An import that starts to match two modules is refused by the next run, as `go build` refuses it (#xsfay35). Say a
project imports `example.com/a/b/c` from the module `example.com/a`, and also builds against `example.com/a/b`, replaced
by a folder. A first Go file saved in that folder's `c` makes the import ambiguous, and every later run still said the
project was clean. Where go takes the import from the second module instead, the next run checks against that one.

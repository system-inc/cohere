`cohere --timing` says it uses no cache (#9dpjqwp). A run with it checks every file afresh and keeps none of its
findings, since a rule answered from the cache would seem to cost nothing. It never said so, and two such runs in a row,
each as slow as the other, looked like a cache that had failed. The table now says it under its first line, and a Go
run's `--timeline` says that no earlier run answers it.

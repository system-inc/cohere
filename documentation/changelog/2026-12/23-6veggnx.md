A suggestion from one of nexus's capability rules, such as `nexus/correctness-require-clock` or
`nexus/correctness-require-environment-variable`, holds its import and its call as two `edits`, each only what it
changes, where one edit ran from the import to the call with all the code between copied in. So several suggestions in
one file can be taken together, and an edit two of them hold, the import both need, is made once. Its words quote the
code it writes, such as `EnvironmentVariables.all()`, where they left the call out (#6veggnx).

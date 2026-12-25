Seven more lint rules no longer crash with "This is a bug in cohere, not in your code" (#yn60tdt). Two crashed on code
with nothing wrong in it:

- `nexus/correctness-require-environment-entered-first` where an import follows another statement on its line.
- `adamic/single-spread` where an overload takes apart a parameter that another one marks `ExactType`, and where a
  readonly field has a computed name.

The others did on code somebody is still writing, such as `return void ;` or a call with one argument too many:
`nexus/consistency-no-return-void`, `nexus/import-require-node-namespace`, `nexus/correctness-no-date`,
`nexus/correctness-require-schema-serialization` and `adamic/no-ambient-declarations`.

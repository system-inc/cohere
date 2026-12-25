Fifteen lint rules no longer crash with "This is a bug in cohere, not in your code" (#qh5atn1). Four crashed on code
with nothing wrong in it:

- `react/static-property-placement` where a component's variable is declared without a value, as in
  `for (const Row of rows) Row.propTypes = {}`.
- `react/no-unused-state` where `getDerivedStateFromProps` is set to a name or a call.
- `nexus/correctness-require-environment-entered-first` where an import follows another statement on its line.
- `adamic/single-spread` where an overload takes apart a parameter that another one marks `ExactType`, and where a
  readonly field has a computed name.

The others did on code that doesn't parse or type-check yet, such as a missing last brace, `if ( == 5)` or one argument
too many: `no-lonely-if`, `yoda`, `object-shorthand`, `react/forward-ref-uses-ref`,
`@typescript-eslint/no-empty-object-type`, `@typescript-eslint/no-unnecessary-template-expression`,
`adamic/no-ambient-declarations`, `nexus/import-require-node-namespace`, `nexus/consistency-no-return-void`,
`nexus/correctness-no-date` and `nexus/correctness-require-schema-serialization`.

Eight lint rules no longer crash with "This is a bug in cohere, not in your code" (#qh5atn1). Two crashed on code with
nothing wrong in it: `react/static-property-placement` where a component's variable is declared without a value, as in
`for (const Row of rows) Row.propTypes = {}`, and `react/no-unused-state` where `getDerivedStateFromProps` is set to a
name or a call. The other six did on code that doesn't parse yet, such as a missing last brace or `if ( == 5)`:
`no-lonely-if`, `yoda`, `object-shorthand`, `react/forward-ref-uses-ref`, `@typescript-eslint/no-empty-object-type` and
`@typescript-eslint/no-unnecessary-template-expression`.

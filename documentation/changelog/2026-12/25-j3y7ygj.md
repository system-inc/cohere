`react/forward-ref-uses-ref` no longer offers to take `forwardRef(...)` away where a member is read or set straight on
the call, as in `forwardRef((props) => null).displayName = 'Shelf'`. A plain function has no `displayName` for
TypeScript, so taking the suggestion left a type error. The finding stays, and so does the suggestion that adds a `ref`
parameter. (#j3y7ygj)

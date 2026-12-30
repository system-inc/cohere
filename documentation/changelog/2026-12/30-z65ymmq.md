cohere's TypeScript is Microsoft's main of December 23, 78 changes past the one it had, with our own fixes on top
(#z65ymmq). A project may see one of these:

- After `a ?? b` is found falsy, `a` may be `0`, `''` or `false`, and not only `null` or `undefined`. In
  `if(!(count ?? fallback))`, a `count` of type `number | undefined` was read as `undefined`, so code that dropped the
  number passed.
- A next line character or a zero width space between two pieces of code is a syntax error, as it is in JavaScript. In a
  string or a comment either still parses.
- A class field whose value comes from a generic class that points back at its own is typed, where it was refused as
  implicitly `any` (TS7022).
- A field that `declare` only gives a new type may be read by the fields after it, where it was refused as used before
  its initialization (TS2729).
- A generic type that refers back to itself through others, as a table does through its columns, is checked more truly,
  and its errors rarely depend on the order of files or declarations now. So an error may appear that was missed, or a
  wrong one go. For one, with `interface Cell<T> { value: T; row: Row<T> }` and
  `interface Row<T> { edit: (cell: Cell<T | null>) => void }`, a `Cell<string>` was refused as a `Cell<string | null>`.

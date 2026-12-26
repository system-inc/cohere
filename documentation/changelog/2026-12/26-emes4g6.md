`@typescript-eslint/no-unsafe-return` leaves a list alone that `Array.isArray` has checked, wherever it's returned as an
`unknown[]` (#emes4g6). It did in a plain function, and reported the same list from an `async` one, a getter, a
generator, an object's method or property, a function that may also return `null`, and an arrow handed to `then` that says
`: unknown[]` itself. An `any` returned where the place wants `unknown`, or a promise of it, is quiet too. An `any[]`
returned as a `string[]`, or from a function that says nothing of it, is still reported. So is one in a table under
`satisfies`, which checks the function and still gives its callers the `any[]`.

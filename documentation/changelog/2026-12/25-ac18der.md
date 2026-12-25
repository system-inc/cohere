Two kinds of whole JavaScript file are formatted that cohere refused (#ac18der). Since files that don't parse fail a
run, both ended it red, saying "a JavaScript file can't hold type annotations or other typed syntax".

- **Comparisons that look like type arguments,** as in `f(a < b, c > (d))`. They are read as the comparisons they are.
  In a file whose first comment says `@flow` or `@noflow` they are types, and it is refused as before.
- **A `.jsx` file with JSDoc types,** such as `/** @param {string} name */` or `@typedef`. A `.js` file with the same
  comments was always formatted.

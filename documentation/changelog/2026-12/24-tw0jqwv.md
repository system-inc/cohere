`no-implicit-globals` reports a `var` in a block or a loop's head, as in `if (ready) { var name; }` or
`for (var name of names) {}`, where a script makes it a global as much as one at the top (#tw0jqwv). It also reports a
function written straight after an `if` or a label, with no block of its own. ESLint reports all of these. A module's
declarations are its own, so nothing changes there.

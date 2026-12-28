`@typescript-eslint/await-thenable` leaves `Promise.all(items)` alone where the items may be promises (#vax5pgr). A list
of `Book | Promise<Book>` was reported as a list of no promises, and somebody who took the `Promise.all` out would have
been left with promises where books belong. The rule now reports a list only where an item is never a promise, as it
already did for an array written out: `number[]`, or a tuple with a member that never is one. A value that may be one of
two lists is reported only where both are such lists. ESLint still reports all of these.

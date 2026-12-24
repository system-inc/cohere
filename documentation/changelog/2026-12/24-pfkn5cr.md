`@typescript-eslint/no-misused-spread` no longer reports a copy that loses nothing its author missed, and says what to
do about the ones that do (#pfkn5cr). `{ ...element.dataset }`, `{ ...localStorage }`, a test's
`{ ...window.location, assign: stub }`, a `Partial<CSSStyleDeclaration>`, and an error whose `name` and `message` the
new object writes are quiet now. A copy of a `Request` is told to use `new Request(request, { ... })`, a `Headers` to
go through `new Headers(...)`, and other platform objects and errors which members to read by name, where each was
told only that it would lose its class prototype or become a list of indices. Nothing is reported that wasn't before.

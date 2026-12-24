`@typescript-eslint/no-unsafe-return` reports a promise of unchecked data in a function that isn't `async` too
(#yc7pnyb). `return response.json()` where a `Promise<Person>` is promised was reported only in an `async` function,
though whoever awaits it is told they have a `Person` either way, so the first wrong reply failed somewhere else. The
promise is the function's own return type, or the type wanted where the function is handed over. The message now says
what to do, in an `async` function as well: check the data, take a check from the caller where they choose the type, or
mend the handler that lost it. A promise of `any`, `unknown` or nothing stays quiet, and so does a function that
promises no type.

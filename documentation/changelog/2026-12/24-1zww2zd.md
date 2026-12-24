A promise nobody waits for has one finding, and it says what to do (#1zww2zd). `later(async () => { await save(); })`
was reported by `@typescript-eslint/no-misused-promises` and by `@typescript-eslint/strict-void-return`, on one line.
The second now leaves a place that the first really reports, where that one is on and as severe. It goes by that rule's
own options too, so under `checksVoidReturn: false` it speaks as before, and it still does of an item of a list, a list
of promises, `any` and `unknown`. A comment that turns `no-misused-promises` off for a line now silences both there. One
that turns `strict-void-return` off for such a promise has nothing left to silence, and `unused-disable` names it.

The finding says that nothing waits for the function when it runs. Where the type is a library's it says to catch a
failure inside the function, where it is your own it prints the type to change, and for `forEach` it names
`for ... of` and `Promise.all`. The rule also no longer crashes on an attribute whose braces are empty, `onClose={}`.

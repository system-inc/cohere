`no-unmodified-loop-condition` no longer says that a loop which steps a `Date` along never ends (#d9pafdf).
`while(day < end) { day.setDate(day.getDate() + 1); }` never assigns `day`, and its own method changes what `<`
compares. A loop is left alone when it changes the object its condition compares: it writes a field, or calls a method or
a function whose value nobody reads. One that forgot its step, with only `nights.push(formatDay(day))` left in it, is
still reported, and so is `printHours(day);` where the function is in the same file and changes nothing. So are a number,
which can't change that way, and `node !== last`, which asks which object it is. With Day.js, Luxon or date-fns, look
yourself for `day.add(1, 'day');`: it gives back a new day and changes nothing, and the rule takes it for a step, as it
is in Moment. It also takes `printHours(day);` for one when the function is imported.

That rule and `no-loop-func` now see a name written short in an object, as ESLint does. `({ page } = next(page));` steps
`while(page < last)`, which was reported. In a loop, a function that holds on to a changing `i` by `{ i }` is reported,
which was missed.

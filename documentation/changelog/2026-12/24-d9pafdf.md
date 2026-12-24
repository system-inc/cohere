`no-unmodified-loop-condition` no longer says that a loop which steps a `Date` along never ends (#d9pafdf).
`while(day < end) { day.setDate(day.getDate() + 1); }` never assigns `day`, and its own method changes what `<`
compares. A loop is left alone when it changes the object its condition compares: it writes a field, or calls a method or
a function whose value nobody reads. One that forgot its step, with only `nights.push(formatDay(day))` left in it, is
still reported, and so are a number, which can't change that way, and `node !== last`, which asks which object it is.
With Day.js, Luxon or date-fns, look yourself for `day.add(1, 'day');`: it gives back a new day and changes nothing, and
the rule takes it for a step, as it is in Moment.

The same rule no longer reports a loop that ends through a function it handed to an object (#d9pafdf). In
`deck.onFull(() => { isFull = true; }); while(!isFull) { deck.load(nextCard()); }` it's `load` that sets the flag. That
counts when the loop calls a method of the very object that was handed the function, so a flag that only a signal clears,
beside a loop that never waits, is still reported.

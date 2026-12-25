`nexus/correctness-no-caller-data-mutation` no longer reports a function that gives nothing back and only changes what
it was handed (#bq3y7td). `addItem(cart, item)` and `turn(game, heading)` can be there for nothing but the change. One
that also prints, sends, saves or gives an answer is still reported, one that asserts (`asserts member is AdultType`)
among them, and so is one handed on as a value, as in `members.forEach(strip)`.

The question moves to the caller. Where a function hands such a helper data its own caller passed in, the call is
reported: `toPublicProfile(member)` that calls `strip(member)` and gives `member` back has changed somebody else's
member. The finding names the helper (`callerDataHandedOn`).

A copy one level deep counts where the helper changes something inside it, and the finding names what the copy still
shares (`sharedInsideCopy`): `{ ...member }` still holds the caller's own `address`, and the copy of a list or a table
still holds the caller's own members, however it's made: by a spread, `Object.assign`, `slice` or `toSorted`. A copy
that's given its own object there is silent, whether the function that made it does that or the helper does.

React's state is nobody's caller's, so a helper that some call hands it to is still reported where it writes:
`setCart((current) => { addItem(current, item); return current; })` changes the cart React holds, and nothing redraws.

Such a helper no longer needs `MutatedType` on the parameter it changes. Where it's kept, the helper's calls stay silent
as well as its writes. A comment that silences a write which is quiet now does nothing, and `unused-disable` names it.

The rule also sees a recursion handed on as `{ visit }`, or exported as `export { visit }`. It leaves a visited set
alone while the walk that fills it owns it, which it does only when the file shows every caller. Written in those two
ways the function was taken for one nobody else could call.

The rule no longer crashes on a method whose name stands in brackets, `[Symbol.dispose](state: MutatedType<StateType>)`
or `['visit'](node, seen = new Set())`, where the write in it is one the rule leaves alone.

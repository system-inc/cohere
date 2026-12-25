`nexus/correctness-no-caller-data-mutation` follows what a pattern takes out of a caller's data (#fq1arv1).
`const { stops } = route; stops.pop();` changes the caller's list as surely as `route.stops.pop()` does, and nothing was
said of it. Now a name taken by a pattern is judged as its dotted form is, in a function's body, in the head of a loop,
and where a callback's own pattern hands a part to a helper, `members.forEach(({ address }) => moveOut(address))`.

What may be new stays quiet: a part with a default, the list or the object `...rest` makes, a part of a copy that has
its own, and a name that is written again. So does a host's part, `const { dataset } = element`.

Three false reports are gone. What `...rest` makes in a parameter's own pattern is new, so
`function deal([first, ...rest]: CardType[])` may turn `rest` around. What lies in it is still the caller's, and
`rest[0].isSeen = true` is reported as before. Handing a helper a host's part that a pattern took, `mark(dataset)`, is
quiet, and so is handing it the new element of a list that's written out, `const [first] = [made, route.tail];
strip(first);`.

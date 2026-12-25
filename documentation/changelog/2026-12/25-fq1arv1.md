`nexus/correctness-no-caller-data-mutation` follows what a pattern takes out of a caller's data (#fq1arv1).
`const { stops } = route; stops.pop();` changes the caller's list as surely as `route.stops.pop()` does, and nothing was
said of it. Now a name taken by a pattern is judged as its dotted form is, in a function's body, in the head of a loop,
and where a callback's own pattern hands a part to a helper, `members.forEach(({ address }) => moveOut(address))`.

What may be new stays quiet: a part with a default, the list or the object `...rest` makes, a part of a copy that has
its own, and a name that is written again. So does a host's part, `const { dataset } = element`.

Two false reports are gone. Handing a helper a host's part that a pattern took, `mark(dataset)`, is quiet, and so is
handing it the new element of a list that's written out, `const [first] = [made, route.tail]; strip(first);`.

`nexus/correctness-no-caller-data-mutation` sees more of the ways to change data a caller passed in, and reports fewer
helpers whose change nobody else can see (#8cmtt9d, #vaczdxd).

New findings: `Object.assign(member, patch)` changes `member` and gives it back, and is reported there. So are a swap in
a caller's list, `[cards[0], cards[1]] = [cards[1], cards[0]]`, any other target of a pattern or of a loop's head, and
`Object.defineProperty`, `Object.setPrototypeOf`, `Reflect.set` and their kin. A copy, `Object.assign({}, member, patch)`,
stays silent.

Fewer findings: a helper that changes what it's handed and gives an answer, prints or saves is quiet where nobody
outside it can see the change. `shuffle([...cards])` is, whatever else `shuffle` does with its copy, as long as the file
keeps `shuffle` to itself, every call hands it something new, and it lets nobody else have it. Where the list is read
again, `const dealt = shuffle(kept); compare(kept, dealt);`, or the helper keeps it or hands it to a function that can't
be read, the change is reported as before.

A comment that silences a write which is quiet now does nothing, and `unused-disable` names it. Where a helper means to
use up what it's handed and gives an answer as well, `takeLine(words)`, `MutatedType` on that parameter says so.

`nexus/correctness-no-caller-data-mutation` is quiet about a reducer with a name that only fills something new
(#fbnkqnm). `sales.reduce(addSale, {})` was reported at the write in `addSale`, though the table it fills is made in the
call and nobody else holds it. So was a helper that a reducer hands its running total to, as in
`sales.reduce((totals, sale) => book(totals, sale), {})`.

It's still reported where somebody else can see the change: the `reduce` starts from data the caller passed in or from
nothing, the reducer is exported or keeps the total, or it changes the sale and not the total. A comment that silences
one of the writes that are quiet now does nothing, and `unused-disable` names it.

One kind of change is reported that wasn't: a helper that is handed what may be `undefined`, `fill(found)`, and changes
its parameter's default in its place, where that default is a caller's or the module's.

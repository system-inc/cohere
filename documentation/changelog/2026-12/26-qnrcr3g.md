`adamic/invariant-mutable` and `adamic/no-indexed-access-write` cost far less where a type can be chained without end,
such as a query builder or a validator, whose methods each hand back the same kind of object (#qnrcr3g). To compare two
such types, both rules looked at what every method gives, then at what every method of that gives, up to four calls in a
row. They now look at one call and at the result of a second. In a made-up file with twelve queries, that is 6,545
comparisons instead of 89,321.

Some findings name a shorter way to the same mistake: `dogs.chunk().concat(other)` where it said
`dogs.chunk().chunk().chunk().concat(other)`. One kind of mistake is no longer reported: one that you can only reach
after two such calls, `steps.next().next().held`, because each call gives another type than the one before. A type you
nest yourself, `Shape<Shape<Shape<Dog[]>>>`, is still looked at all the way in.

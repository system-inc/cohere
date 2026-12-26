`adamic/invariant-mutable` and `adamic/no-indexed-access-write` cost far less on a chainable type, such as a query
builder or a validator whose methods hand back the same type around another one (#qnrcr3g). They followed each method as
far as eight steps go, and now stop at what a second such call gives. In a made-up file with twelve queries, that is
6,545 pairs of types compared instead of 89,321.

Some findings name a shorter way to the same mistake: `dogs.chunk().concat(other)` where it said
`dogs.chunk().chunk().chunk().concat(other)`. One kind of mistake is no longer reported: one that shows first in what a
second call gives, `steps.next().next().held`, where each call gives a type the one before it didn't. Types nested as
you write them, `Shape<Shape<Shape<Dog[]>>>`, are still followed.

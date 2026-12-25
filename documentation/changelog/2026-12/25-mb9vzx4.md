Every rule sees every comment of a file that parses (#mb9vzx4). In a `.ts` or `.js` file a comment between two tokens
where no part of the tree starts or ends went unseen by them all: `else if /* here */ (`, between the name and the `{`
of a `class Shelf<Book>`, after `new Shelf<Book>`, before a return type's colon, after `return`, `catch` or `default`.
So a rule that reads comments can report one in an ordinary file it was quiet about, and a fix that holds back for a
comment holds back there too. `prefer-function-type` dropped such a comment from an interface it rewrote, and keeps it.
A script whose first line names what runs it (`#!/usr/bin/env node`) keeps the comments above an opening
`'use strict'`: neither the formatter nor a rule of a `.tsx` file saw them. And `consistent-indexed-object-style` fixes
a type that holds a string with `//` in it, which it took for a comment.

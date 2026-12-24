An edit to a file that a `declare module` block's file imports checks only the files that can see it (#whk2bgh). A file
that adds to another module, such as `declare module './Products'`, put everything it imports into what cohere holds of
every file, so an edit to any of those checked the whole project again. The block is now something the files that see
that module see. In a Next.js project of 5,800 files with one such block beside many imports, adding a type to a file
behind it costs 204 billion instructions, from 390. A project with no block like that gains nothing: with the block
moved to a file of its own, the same edit costs what it did.

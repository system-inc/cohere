`structure/consistency-require-organized-imports` sorts the imports of a file that opens with a byte order mark
(#syjdn97). It reported such a file and never fixed it: the rule didn't see its own header right behind the mark, wrote
another each time round, and gave up. The mark stays, unless `unicode-bom` is on, whose own fix takes it out. A disable
comment behind another kind of blank, right above the first import, goes along with that import now.

A comment behind a zero width space, or behind the next line character, stays with the import it stands beside. `--fix`
put it above another import, since the rule didn't count those two as blanks and TypeScript does.

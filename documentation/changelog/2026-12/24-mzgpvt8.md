`structure/consistency-require-organized-imports` no longer moves an import out from under a comment that silences a check
(#mzgpvt8). `--fix` missed a disable that starts on its comment's second line, and a `@ts-ignore` or `@ts-expect-error`
right above the first import, and put another import under it. It reports such imports without a fix now, as it already
did for the shapes it knew. The same goes for a comment that silences one line from any place the fix can't keep, such as
a next-line disable that trails the import before. Under `'use client'`, a `/* @ts-ignore */` or a next-line disable in
a block comment now moves along with its import, and so does a plain block comment about any import but the first.

A comment TypeScript reads for the whole file holds the fix back when it stands among the imports: `@ts-nocheck`,
`@ts-check`, `/// <reference>`, `@jsx`, `@jsxFrag`, `@jsxImportSource` and `@jsxRuntime`. TypeScript reads one only above
the first statement. Sorting could take it from there, or lift one that did nothing up there, and a `@ts-nocheck` so
lifted turned off type checking for the file.

It also no longer turns a range around. Sorting could write an `eslint-enable` above its `eslint-disable`, which left
the rule off for the rest of the file. A range that opens or closes among the imports now holds the fix back. One that
opens above the imports and closes below them, or never, holds nothing back any more: `--fix` sorts the imports inside
it.

`structure/consistency-require-organized-imports` no longer moves an import out from under a comment that silences a check
(#mzgpvt8). `--fix` missed a disable that starts on its comment's second line, and a `@ts-ignore` or `@ts-expect-error`
right above the first import, and put another import under it. It reports such imports without a fix now, as it already
did for the shapes it knew.

It also no longer turns a range around. Sorting could write an `eslint-enable` above its `eslint-disable`, which left the
rule off for the rest of the file. A range that opens or closes among the imports now holds the fix back. One that opens
above the imports and closes below them, or never, holds nothing back any more: `--fix` sorts the imports inside it.

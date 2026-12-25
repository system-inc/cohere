`structure/consistency-require-organized-imports` no longer moves an import out from under a comment that silences a check
(#mzgpvt8). `--fix` missed a disable that starts on its comment's second line, and a `@ts-ignore` or `@ts-expect-error`
right above the first import, and put another import under it. It reports such imports without a fix now, as it already
did for the shapes it knew.

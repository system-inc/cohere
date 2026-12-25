Formatting a file never brings a `@ts-ignore` or a `@ts-expect-error` to code it doesn't reach (#p7p4dwt). TypeScript
looks past blank lines and `//` lines for one, and stops at a block comment, so `--fix` could take a needless
`/* cohere-format-ignore */` out from under a `@ts-ignore` and hide a real type error with nothing said. That comment
stays now, and its finding says why. Where formatting itself would do it, by writing a no-break space as a plain one or
joining two lines, the file is left as it is, with a finding at the directive that says what to do.

A comment behind a no-break space, or any other blank JavaScript or TypeScript reads as one, stays on its line, as it
does behind a plain space (#yshjwpg). Formatting used to move it up beside the code before it, as Prettier does, or
pull the code below up beside it, where a `cohere-disable-next-line` no longer covered its line.

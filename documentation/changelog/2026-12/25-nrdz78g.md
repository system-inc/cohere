`cohere --fix` no longer deletes a comment somebody wrote (#nrdz78g). 45 TypeScript rules could, wherever a comment stood
inside what their fix rewrites: `debugger /* why */;` became nothing, and an `import` turned into a namespace lost the
comments in its braces. Such a fix is now held. The finding stays, and its line ends:

```
 · not fixed: the fix would delete the comment `/* why */`
```

So a run that used to end green with the comment gone can now end red. Make the change by hand, or move the comment and
run it again.

- Held too is a fix that would pull code up behind a `//` comment. `@typescript-eslint/consistent-generic-constructors`
  could turn a type into part of the comment that way.
- `--json` says why in the finding's `fixHeld.reason`, and counts it in `repairsHeld`.
- A suggestion that deletes a comment is still offered. Its line ends "It also deletes a comment.", and `--json` has the
  comments' text in the suggestion's `deletes`.
- A suggestion that would put code behind a `//` comment is no longer offered, since the code would become part of the
  comment. `@typescript-eslint/prefer-nullish-coalescing` offered `// none yet book ??= second;` for an `if` with a
  comment between its condition and its assignment.
- An editor's save makes the file's other fixes and leaves this one, without a word.
- Five rules take a comment out because that is their work, and still do: `@typescript-eslint/ban-tslint-comment`,
  `nexus/consistency-no-long-line-comment`, `nexus/consistency-no-single-line-jsdoc`,
  `structure/consistency-require-organized-imports` for its own group headers, and the suggestion of
  `@typescript-eslint/ban-ts-comment`.

Go and Swift fixes go another way and aren't covered.

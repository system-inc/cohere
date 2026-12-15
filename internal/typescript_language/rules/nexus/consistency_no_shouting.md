# `nexus/consistency-no-shouting`

|                        |                                                                                                                                                                                      |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| **Recommendation**     | **Yes**, at error                                                                                                                                                                    |
| Findings in ahra       | 37 on the morning of 2026-10-01 (32 true, 5 acronyms misread); 7 after the site sweep and the safe-list additions, all true; 0 that evening, the last one a wrapped quote now masked |
| Plugin                 | Nexus house rule, ported from `nexus/code-quality/lint/rules/ConsistencyNoShoutingRule.ts` and `nexus/source/text/Shouting.ts`                                                       |
| Auto-fixable           | no, deliberately (the repair is a reason, which a rule cannot write)                                                                                                                 |
| Needs type information | no                                                                                                                                                                                   |

## What it checks

An uppercase token in a comment is shouting unless it is on the safe list (`policy/Shouting.json`'s
allowed groups: acronyms, file names and the `ISO` 4217 currency codes, the one list Swift's
`cohere-swift/consistency-no-shouting` reads too), carries a digit or an underscore, is a two-letter
abbreviation, or has no vowel. Code is masked first: fenced blocks, backticks, double-quoted strings, single-quoted
tokens and phrases, typographic quotes, `@example` blocks, and command lines. Then every parenthesized span on a
line is blanked, since an aside is never a raised voice: each `)` pairs with the nearest `(` before it on its line,
and one with no partner, a list marker's `1)`, blanks nothing. A single-quoted phrase opens only where no letter or
digit comes before the quote and closes only where none comes after, all on one line, so an apostrophe inside a
word never pairs with a later quote.

An acronym the text spells out once passes everywhere in it, before its definition or after: Retrieval Augmented
Generation (`RAG`). The acronym's letters must be the initials of the words just before the parenthesis, read back
to the sentence's last stop, colon or bracket, across line breaks and gutters. Small words (`of`, `and`, `the`,
`for`, `to`, `in`, `on`, `a`, `an`, `with`, `by`, `at`, `or`) may be skipped or may give a letter, and each part of a
hyphenated or slashed word counts, so ground-fault circuit interrupter (`GFCI`) defines `GFCI`. A definition inside
code or quotes defines nothing. This is Nexus's `findDefinedAcronyms` (Nexus 81002da), ported to
`internal/text_rules/shouting/definitions.go` and held by corpus cases `sh32` onward.

Tokens a hyphen or an ampersand joins are read whole first, as Nexus's `findUppercaseTokens` reads them (#1z7kbtz):
a run with a digit anywhere or a part one letter long is an identifier, and nothing in it is shouting, so a fact id
like `F-PROMISE-13` and a name like `AT&T` pass, while `WILL-NOT` has neither and each of its words is judged alone.
every language reads runs the same way (`uppercaseTokens` in `internal/text_rules/shouting/shouting.go`, and Swift's `words(in:)`),
held by corpus cases `sh29` to `sh31`.

A run of `//` comments on consecutive lines, with nothing but whitespace between them, is masked as
one text, as a block comment is, so a backtick pair or a fence wrapped across its lines masks what it
holds. A blank line, code between two comments, or a block comment ends the run. The generated-code
marker, `// Code generated ... DO NOT EDIT.` before the file's first token, is not read: its capitals
are fixed by go.dev/s/generatedcode, which tools match exactly. Each finding covers one shouted word,
each occurrence, and names it. The text rules corpus holds all three (`sh04`, `sh05`, `sh10`, and the
span cases), task #34fejeq.

A comment is read without its delimiters, as ESLint reads a comment's value: a `//` line loses its
slashes and the one space after them, as cohere-go and cohere-swift read one, and a block comment its
`/*` and `*/`. The command patterns anchor at a line's start, so read whole, a command on a `//` line
or in a one-line block comment opened on its slashes and its capitals were read as shouting (#xfa3q6w,
corpus cases `sh24` and `sh25`; `TestConsistencyNoShoutingReadsACommentWithoutItsDelimiters`).

The masks live in `internal/text_rules/shouting/shouting.go`, and the safe list in `policy/Shouting.json`, which
`internal/text_rules/shouting/vocabulary.go` reads. cohere-go's `cohere-go/consistency-no-shouting` reads both
too, and Swift compiles in the same list, so every language agrees on what an acronym is.

Kirk's ruling on the 2026-10-01 review: all caps belongs in backticks, single quotes or double quotes
unless it is on the safe list. The safe list is the authority for what an acronym is.

The rule takes no options. Kirk ruled on 2026-11-06 (#4b337jk, task #vrb5eqh) that there is no
per-project allow list: the shared safe list is the one mechanism, so an acronym a project needs earns
its place there with its reason, and a config that writes `allow` is refused by name
(`TestConsistencyNoShoutingTakesNoOptions` reads the registration, and
`TestTheShoutingRuleRefusesAnAllowList` writes the option through the config layer). The text rules
corpus cannot carry that row, since a case's outcome is its findings and its adapter stops at a refused
option. When the option went, no set and no consumer config wrote it, so no word moved to the safe list.

## The dictionary detection the review proposed, measured and declined

The review's option C was to replace the vowel test with "is this token, lowercased, an English
word", so that non-word acronyms (`TUI`, `ARP`, `CAF`, `CDATA`) would stop needing names. It was measured
against the tree before being built, and it fails the parity doctrine in two ways.

1. **It silences code constants that the gate reports and the ruling wants quoted.** A dictionary
   cannot tell an acronym from a literal constant: both are non-words. Across ahra's comments, 82
   distinct vowel-bearing all-caps tokens that are not on the safe list and not English words appear
   inside backticks, which is the writers' own verdict that they are code: `SIGTERM` (43),
   `PRAGMA` (31), `SIGKILL` (24), `ENOENT`, `ENXIO`, `STDOUT`, `STDERR`, `ROWID`, `AUTOINCREMENT`,
   `NULLIF`, `EPERM`, `ESRCH`, `EAGAIN` and more. Dictionary detection would accept every one of them
   bare, so cohere would stay silent where ESLint (running the TypeScript original) reports a true
   positive. That is worse than ESLint by construction.
2. **It does not fix the case it was meant to fix.** The best word list on the machine
   (`@cspell/dict-en_us` 4.4.35, 136,630 lowercase words with inflections) contains `tui`, a New
   Zealand bird, so `TUI` would still read as shouting. `/usr/share/dict/words` (Webster's 2nd) has no
   inflected forms (`yields` is absent) and also contains `tui`.

The vocabulary gap is irreducible: the rule has to be told which non-words are nouns a sentence names
and which are literals a reader matches, and that is what the safe list is, kept to the words every
reader knows without being told (#158ma2r, the bar Kirk set on #atmmw98). `TUI` and `FHIR` (the
health-records interoperability standard) are on it. `ARP`, `CAF` and `CDATA` were added after the
review and left again when the list was pruned to nexus's: a writer spells one out once, the address
resolution protocol (`ARP`), or backticks it, as `CDATA`, whose name no initials spell.

## The list

`policy/Shouting.json` is the one list: the 183 words nexus's own rule keeps (Nexus 81002da), plus the
84 `ISO` 4217 currency codes of nexus's currency table, which nexus's rule passes from the table itself.
Pruning it took out 180 words, 79 that pass by their shape anyway (`HTTP`, `SQL`, `DB`), the acronyms
nobody could explain, and domain words that read better spelled out once; `EKG` and `FFE` stayed as our
own vernacular, and the eight words nexus had taken that this file had not came in (`QUIC`, `ALPN`,
`NIOQUIC`, `MIDI`, `JAX`, `NIST`, `OAEP`, `WIPO`). How a run of capitals in a Go name splits into words
for `cohere-go/consistency-no-uppercase-initialism`'s rename is `policy/Initialisms.json`'s, a list of
its own, so the prune changes no rename.

## Deliberate divergences from the TypeScript original

- **A definition counts through the text the rule reads, and a run of `//` lines is one text.** ahra's
  ESLint twin reads each comment alone, so an acronym spelled out on one `//` line still shouts on the
  next. Here a run of `//` lines is one text, as it already is for a backtick pair or a fence wrapped
  across the lines, so the definition passes the acronym on every line of the run. A writer wraps a
  `//` paragraph the way a block comment wraps, and a definition one line up is one the reader has
  just read. The run is the same text cohere-go and cohere-swift read, so the corpus holds the three
  to one verdict (`sh41`). ahra's parity with this rule needs that difference stated.
- **A double-quoted phrase that wraps onto the next comment line is masked.** Kirk's ruling: a quoted
  all-caps phrase is a literal. The original's double-quote pattern stops at a newline, so a block
  comment that reflowed `"the caller's job and you must NOT"` across two lines read the `NOT` as
  shouting; the original's own source held such a comment. The backtick mask already spans a wrap.
  `maskWrappedDoubleQuotes` pairs only the quotes the one-line pass left over, one on each of two
  adjacent lines, so a stray inch mark cannot open a span that unmasks a later quote. Nexus's
  `Shouting.ts` took the same mask after its double-quote replace (Nexus 68fc7fb, #dhaawhz), so the
  linters agree on that site.
- **Command lines are matched after the JSDoc gutter is stripped**, so a command inside a block
  comment is masked. Recorded in `maskCommandLines`.
- **A sentence that wraps onto a command word is read** (#tp7ahz0). The original masks every line
  opening with `ahra`, `git`, `pnpm`, `npm`, `sqlite3` or `curl`, so a formatter's rewrap that put
  `git and go are stand-ins: it marks HOME` at the start of a line hid the shout. Cohere reads such a
  line only when it continues the line above (that line holds text not ending in `.`, `:`, `!`, `?`
  or `;`, was not masked, and sits no shallower) and the words after the starter are not shaped like
  arguments (a flag, path, placeholder, assignment, file name, word in capitals or the line's end,
  after at most two lowercase words). A command after `Usage:`, after a blank line, in a run of
  commands, or in a table set in under a sentence stays masked, and `$` and `s c` lines always are.
  A word in capitals that early counts as an argument, so `sqlite3 db SELECT` continuing a sentence
  stays masked; a shout that early goes unread, the side to err on. A line that opens a comment, with
  nothing but its `/*` before it, continues no sentence and wraps out of none, so the argument test
  alone decides it: `curl stood in, on PATH` opening a comment is read, as ESLint reads it behind a
  gutter, and `curl -X POST` opening one stays masked. The difference is in cohere's favour: only true
  shouts are added. Recorded in `commandWordReadsAsProse`; corpus cases `sh16` to `sh23`, `sh52` and
  `sh53`.

Fixtures: `TestConsistencyNoShoutingKnowsTheAcronymsTheReviewFound` (each acronym and each kind of true
positive the review found, in comments written fresh, both directions),
`TestConsistencyNoShoutingMasksASingleQuotedPhrase`,
`TestConsistencyNoShoutingMasksADoubleQuoteThatWraps`,
`TestConsistencyNoShoutingMasksARunOfLineCommentsAsOneText`,
`TestConsistencyNoShoutingSetsAsideTheGeneratedMarker` and
`TestConsistencyNoShoutingReportsEachWordAtTheWord`.

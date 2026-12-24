# `nexus/security-no-interpolated-shell-command`

|                        |                                                                                                                                                     |
| ---------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error`. The fix is `execFileSync` or `spawn` with an argument list                                                                     |
| Measured precision     | every finding read was true: a value the types do not prove literal reaches a shell parser. Some are bugs, and most are harmless as the code stands |
| Plugin                 | cohere-native, `nexus`                                                                                                                              |
| Auto-fixable           | no                                                                                                                                                  |
| Needs type information | yes, for the callee and for every value's literal-ness; without a checker the rule registers nothing                                                |

## What it checks

A shell command string built at the call (a template, a `+` concatenation, a conditional, or a `const`
holding one) and handed to `node:child_process`'s `exec`/`execSync`, or to `spawn`, `spawnSync`,
`execFile` or `execFileSync` with a `shell` option typed `true` or a non-empty string, where a value
spliced into it is not typed as a string literal, number, bigint, boolean, enum member, `null` or
`undefined`. The callee is resolved by the checker's signature, so a promisified `exec` is seen and a
local `exec` is not. Values in the body of a quoted heredoc (`<<'EOSQL'`) are data to the shell and are
skipped. The rule's doc comment carries the precise version.

## Where it came from

A search that builds `LIKE '%${word}%'` from the searched words and hands it to the shell as
`` `sqlite3 "${databasePath}" "${query}"` ``. An apostrophe in a name breaks the SQL and the catch
reports no matches, and `$(...)` in a name that arrived from outside runs. The tests model it as a
weather network's station search. Found by both research passes of `#tevhg3f`, built as `#ednac8q`.

## What it follows, and what it leaves

A command reaches the shell as a template at the call, through a `const` binding, or joined with `+`, and
the rule follows all three. It leaves a command held in a `let`, a command taken as a parameter, and one
whose only non-literal value is SQL in a quoted heredoc. A `const` string literal and a `number` are
silent, and so is a `shell: true` call with only literal arguments.

The shell expands nothing in a quoted heredoc's body, so the heredoc scan skips a value there. A value
that sits unquoted on the heredoc's opener line still reports.

## What the findings look like

**Bugs, real or latent**: a value from a person, an agent or a command line reaches the shell.

| Shape                                                         | Reading                                                   |
| ------------------------------------------------------------- | --------------------------------------------------------- |
| Search words in a quoted SQL string inside the command        | **Bug**: an apostrophe breaks the search, `$(...)` runs   |
| A file path from a caller or the command line, inside `"..."` | Latent: a path with `"`, `$` or a backtick breaks or runs |
| Command-line arguments unquoted on a heredoc's opener line    | Latent: the arguments are split and expanded by `bash`    |

**True but harmless**: the shell does parse a non-literal value, but where it comes from holds no shell
syntax, or it is escaped correctly.

| Shape                                                                     | Why it is harmless                                                                                |
| ------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------- |
| A script in `'...'` with every `'` escaped                                | Correct POSIX escaping; still a shell string                                                      |
| A database path found on disk, with integer keys, digits or fixed queries | Integer keys from SQLite output, `\D` stripped digits, or code-written queries with no `"` or `$` |
| A script path built from `randomUUID()`                                   | A UUID has no shell syntax                                                                        |
| `JSON.stringify` of a code-built path                                     | Code-built path; note `JSON.stringify` leaves `$` and backticks live                              |
| A value on a heredoc's opener line                                        | Every caller passes a constant; the SQL is in a quoted heredoc                                    |
| An authorization URL                                                      | The client id from a credentials file, the rest `encodeURIComponent`                              |

## Verification

- Fixtures both ways: the station search before (fires on the command, through two `const`
  bindings) and after (`execFileSync('sqlite3', [databasePath, query])`, silent); 25 firing shapes, 26
  silent shapes, the older `@types/node` module layout, and the no-checker decline.
- Mutation check, 25 mutants, each through `go test -overlay` and each killed: the module-name check,
  the module-block requirement, the `__promisify__` mapping, the shell gate, the shell option's type,
  the non-empty shell string, the built gate, the built gate through `const`, literal types as safe,
  the number flag, the type-parameter constraint, flattening through `const`, the single-literal
  splice, judging a conditional by branch, the literal-union heredoc decline, the conditional heredoc
  decline, the quoted-body skip, the heredoc closing line, `<<-` tab stripping, unquoted bodies staying
  judged, the unreadable-delimiter decline, the here-string skip, several openers in order, the
  argument list under a shell, and a delimiter holding a value.

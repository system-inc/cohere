# `nexus/security-no-interpolated-sql-string`

|                        |                                                                                                                                                                                                                            |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error`. The fix is a narrower type or a bound parameter at each site                                                                                                                                          |
| Measured precision     | every finding read was true: a `string`-typed value between the single quotes of a SQL string. Some are bugs, and most are harmless as the code stands, since the value cannot carry a quote though its type says it could |
| Plugin                 | cohere-native, `nexus`                                                                                                                                                                                                     |
| Auto-fixable           | no                                                                                                                                                                                                                         |
| Needs type information | yes, to tell a `string` from a number or a literal union; without a checker the rule registers nothing                                                                                                                     |

## What it checks

A template literal that reads as SQL, with an interpolation between the single quotes of one of its
strings, where the interpolated value's type can hold a quote. The rule's doc comment carries the
precise version: the two shapes that make a template SQL (a statement opening with an uppercase
keyword, or a fragment's `LIKE '...'`), the quote-state reading that gives up rather than guess, the
types that count as quote-capable, and the one escape it accepts.

## Where it came from

Two shapes in one tree. A search that splices each searched word into a `LIKE '%${word}%'` pattern, so
a name with an apostrophe returns nothing. And a count threshold that doubles quotes but not
backslashes, on MySQL, where a trailing `\` escapes the closing quote. The tests model them as a library
catalog's search and a weather archive's counter. Found by the new-rules sweep (`#tevhg3f`), built as
`#3nvwzjs`.

## How a template is read as SQL

A statement needs a second uppercase keyword, except that an uppercase `WHERE` or `HAVING` confirms
itself, so a `WHERE` comparison against a quoted interpolation reports with no other keyword beside it.

The rule reads the whole template as SQL from its first character. A looser test, a keyword anywhere and
a quote in the text on each side of the interpolation, would report `'a' = ${x} AND b = 'c'`, where
`${x}` is between two strings, not inside one. The rule does not.

## What the findings look like

**Bugs**

| Shape                                                                    | Reading                                                                                                   |
| ------------------------------------------------------------------------ | --------------------------------------------------------------------------------------------------------- |
| `LIKE '%${term}%'` on a person's search text                             | **Bug.** An apostrophe ends the string, the query fails inside a `try`, and the search finds nothing      |
| A value with quotes doubled but backslashes left alone, in a MySQL query | **Bug.** A trailing `\` escapes the closing quote; the values come from parameters or an operator's input |

**True but harmless**: the value is a `string` that cannot hold a quote as the code stands, and narrowing
its type (or binding it) silences the finding.

| Value                                                      | Why it cannot hold a quote                                                                       |
| ---------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| A phone number stripped to digits by a `replace`           | The `replace` leaves only digits (and `+`)                                                       |
| An id read back from the row a previous query found        | It came from the database                                                                        |
| Timestamps and dates the code computes                     | Computed, never read from input                                                                  |
| A table name, quotes doubled, on MySQL                     | The escape is incomplete, but the value is the operator's own flag                               |
| A date string in a query language that takes no parameters | A date; the fix is a date-shaped type                                                            |
| A value from a fixed set, declared `string`                | Every caller passes a constant, or the function returns one of a few; the fix is a literal union |

A range like `>= '${start}' AND ... <= '${end}'`, where both bounds are `new Date(...).toISOString()`, is
harmless in the same way. An enum value beside it in the same query is a literal type and stays silent,
which is the type gate working.

## Declined, by decision

- **Lowercase SQL.** A lowercase keyword before `'${` is nearly always English, in messages like
  `could not update '${name}'`.
- **Escaping functions by name.** `escapeSqlString(value)` is reported; only the visible
  backslash-and-quote `replace` chain is accepted. The doc comment gives the reasoning.
- **A fixer.** The fix is a bound parameter, which spans the query and the driver call.

## The bare-value branch (`interpolatedSqlValue`, #3ng4vkk)

A second shape, reported under its own id: in a confirmed statement, an unquoted interpolation right
after a comparison (`=`, `<>`, `!=`, `<`, `>`, `<=`, `>=`) whose type can hold any text. The value is
written straight into the SQL, so quoting or escaping can't make it safe; the fix is a bound parameter,
or, for a language with none such as GAQL, a type that holds only fixed text. A union of literals stays
silent, which is how GAQL writes an enum. Only comparisons count: after `(`, `,`, `AND`, `FROM` or
`ORDER BY`, an interpolation builds SQL from code, such as an `IN` list of placeholders, a condition, or
a table or column name.

It was built from two shapes:

- A GAQL id typed `string` from the command line. The fix types the id as a number at the entry point.
- A helper that doubles only the quote, in a query that runs on MySQL. That is the same bug class as the
  quote-doubling shape above, which the quoted branch can't see because the quotes are added inside the
  helper.

Verification: 5 firing and 8 silent fixture groups, plus 8 mutants, each confirmed to compile, all
killed. The mutants: any value token counted rather than only comparisons, the branch removed,
literals counted as text, template holes ignored, branded strings ignored, an open type parameter
treated as fixed, `any` and `unknown` treated as fixed, and the bare value reported under the quoted
id.

## Verification

- Fixtures both ways for the two shapes: the catalog search before (4 findings: the three search
  words and the book-number digits) and after (bound parameters, silent); the station counter with quotes
  doubled (2 findings) and with backslashes doubled as well (silent). Then 25 firing shapes and 36
  silent ones, and the no-checker decline.
- Mutation check, 31 mutants, each through `go test -overlay` against a mutated copy, each killed:
  the type gate; the statement gate; the second keyword; `WHERE`/`HAVING` confirming themselves; the
  value position; the string closing in the template; giving up on a backslash, on `#`, on a dollar
  quote and on `--` without a space; a doubled quote read as one; double quotes, backquotes, line and
  block comments read as such; uppercase-only matching (leading word and keyword count, separately);
  the tagged-template skip; the fragment's second keyword, even quote count, backslash and closing
  quote; string literals holding a quote; template literal holes; branded strings; type parameter
  constraints; `any` and `unknown`; and the escape (recognized at all, both characters required,
  `const` only, global regular expression only).

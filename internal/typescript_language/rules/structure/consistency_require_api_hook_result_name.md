# `structure/consistency-require-api-hook-result-name`

|                        |                                                                               |
| ---------------------- | ----------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at `error` in Structure's set and the library sets made from it      |
| Plugin                 | cohere-native, `structure`                                                    |
| Auto-fixable           | yes, every reference in the file, and held where the new name isn't free      |
| Needs type information | yes; without a checker the rule registers nothing                             |

## What it checks

In TypeScript, `.ts` and `.tsx` alike, a variable that holds what an Api hook returns is named for the function the hook
is given, so a reader sees at every use which function it is:

| The call                              | The name                 |
| ------------------------------------- | ------------------------ |
| `useApiRead(ShelfApi.Read)`           | `shelfApiRead`           |
| `useApiPage(ShelfApi.Labels.Read)`    | `shelfLabelsApiPage`     |
| `useApiRead(ShelfApi.Newest)`         | `shelfNewestApiRead`     |
| `useShelfApiWrite(ShelfApi.Print)`    | `shelfPrintApiWrite`     |
| `useSuspenseApiRead(ShelfApi.Read)`   | `shelfSuspenseApiRead`   |

- **The function is the path as written,** whose first name ends in `Api` with more before it. That `Api` is left out,
  and so is a last `Read` where the function is a read, since the hook's name already says it.
- **The ending is the hook's name from its `Api` on,** with `Suspense` before it where the hook says it.
- **It may begin with more,** `parentShelfApiRead`, with the rest in its capital. Two reads of one function in one scope
  tell themselves apart this way.
- **An initialism is one word,** as `nexus/consistency-no-uppercase-initialism` spells it: `SMSApi.Read` is
  `smsApiRead`.

## How it knows a hook

By declarations, with no list in anybody's settings. The hook is declared as `use<More>Api<Kind>`, whatever an import or
a re-export calls it, and what it is given is an `ApiReadFunction` or an `ApiWriteFunction` by its type: the class, one
that extends it, or an intersection with it. Both have to hold.

## What it lets by

- A destructured result, `useApiRead(ShelfApi.Read).value`, and a result assigned to a variable after its declaration.
- An argument with no path to read: a single name, a parameter, a call, `shelves.Read`, `ShelfApi['Read']`.
- A path whose first name is `Api` alone, `Api.Shelf.Read`.
- A function of Nexus's that streams, `ApiReadStreamFunction` or `ApiWriteStreamFunction`.
- An argument whose type is `any`, and so everything where Nexus's types don't resolve.

`structure/react-hook-require-result-naming` asks that every other hook's result be named for the hook, and leaves alone
each variable this rule judges.

## When the fix is held

The finding is reported and says the name, and nothing is written, where the file doesn't parse, where the new name is
declared or read anywhere the variable can be named or already means something there, where two variables would get one
name, where another file can name the variable, where a type or a second `var` shares its name, and where the file
renders it as a tag, since a tag that opens with a small letter is an element of the page.

It's held too where the variable is declared or named inside a namespace, a `declare module`, a `declare global` or an
enum. Another file may have a part of the same one that exports the new name, and the renamed use would read that.

A comment that says the old name keeps it.

## Known limits

Nexus's classes are known by name. A class called `ApiReadFunction` that the judged file declares itself is not taken
for Nexus's, and one that another file declares is.

The name is made of the function's own keys, so a key another rule refuses makes a name it refuses. For a package's
`DeskApi.Btn` this rule asks for `deskBtnApiRead`, and `nexus/consistency-no-abbreviated-identifier` for
`deskButtonApiRead`. Give the key a full name, or say why in a disable comment.

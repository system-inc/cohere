# `structure/localization-require-translations-reach`

|                        |                                                                                     |
| ---------------------- | ----------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `system-inc/structure` (#4n3x6jy)                              |
| Findings               | 0 in Structure (280 files read), 0 in www (59), 0 in ahra (none read) on 2026-12-17 |
| Plugin                 | cohere-native, `structure`                                                          |
| Auto-fixable           | no, deliberately (a rename reaches every read, and an alias's reads grow)           |
| Needs type information | yes, the hook is known by its symbol and a section by its type                      |

## What it checks

Structure has one spelling for reading words: `const translations = useTranslations(<translations>)`, then
`translations.<Section>.<key>` wherever a word is shown. A word read by reach says which section and key it comes
from on the line that shows it, and a search for the key finds every place it is shown. A section bound to a
shorter name, `tableTranslations = translations.Table`, loses that, and two spellings of the same read drift apart.

Reported:

- `translationsNotNamed`: a call to Structure's hook bound to a name other than `translations`.
- `translationsNotBound`: a call read without a name of its own, destructured or reached into inline.
- `translationsAliased`: a variable holding the result itself under another name.
- `sectionAliased`: a variable, or an element of a destructuring, holding a section: a value reached from the
  result whose type is an object rather than a word.

Left alone: a word bound to a name of its own, words destructured from a section, a section handed to a call, and
a parameter of any name.

## Decisions

**By symbol.** A call is Structure's hook when its callee resolves, through a renamed or namespace import, to a
function named `useTranslations` declared in the file the program's `paths` map
`@structure/source/localization/hooks/useTranslations` to. A look-alike declared anywhere else, and every file of a
project that doesn't map the module, is not judged. A read is of the result when its root identifier resolves to a
variable whose initializer is that call, so a parameter named `translations` is not the result. Pinned by the rows
`a look-alike hook of the same name, bound and aliased`, `a parameter named translations, holding a section`, `a
section of a local object, which is no result`, and the three gate rows.

**A section by its type.** A word is a string, or a string branded as a template, and neither is an object type; a
section is. So `const title = translations.Page.title` passes and `const columns = translations.Table.Columns`
does not, whatever the depth. Pinned by `a word bound to a name of its own` and `a nested section aliased`.

**Wrappers read through.** Parentheses, `as`, `satisfies` and `!` leave a value as it was, on the call's side and on
the alias's.

## Known limits

A file that never writes `useTranslations` is declined before a node is visited, since every route to the hook writes
the name; a module re-exporting it under another name is missed, and fails open. Only declarations are judged, so an
assignment to an existing `let` is not. Structure's server-side `getTranslations` is not judged: the ask named the
hook.

## Census

Structure was read as its own root with the structure set, since in ahra its files take its own settings, which hold
no set (`--directory libraries/structure --tsconfig TypeScript.jsonc`). A planted alias and a planted rename in a
copy of `Time.tsx` were each reported, so the 0 is a reading, not a silence. phi_api's eight section aliases moved in
wave 1.

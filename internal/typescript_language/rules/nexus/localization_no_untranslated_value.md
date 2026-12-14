# `nexus/localization-no-untranslated-value`

|                        |                                                                                |
| ---------------------- | ------------------------------------------------------------------------------ |
| Plugin                 | cohere-native, `nexus`, a port of ahra's `LocalizationNoUntranslatedValueRule` |
| Auto-fixable           | no: the repair is a translation                                                |
| Needs type information | no: the marker is found by its import's name and where the import resolves     |

## What it checks

A locale file in a `translations` or `_translations` folder, against its set's English table at the same
key: an empty value where English has content (`missingTranslation`), and a value identical to English
four characters or longer (`identicalToSource`). A missing or doubled English table is reported once at
the file's start.

## A value the same in English: `sameAsEnglish`

Many values are right as English's: Minimum in French, Parameter in German, Database in Indonesian. Structure's
localization and Nexus's each export an identity function, `sameAsEnglish<Value extends string>(value: Value): Value`, and a
translator writes `minimum: sameAsEnglish('Minimum')`. The rule accepts a value identical to English only
inside that call, so the decision is made per site and read at the site.

- The call is the marker when its name is a named import of `sameAsEnglish`, aliased or not, whose module
  resolves to a file under `libraries/structure/source/localization/` or `nexus/source/localization/`. A
  function of that name from anywhere else, or one the file declares, is a call like any other and holds no
  string to compare.
- Nexus is known by its folder's name, wherever a repository keeps it: `libraries/nexus/` vendored in
  Structure, `libraries/base/libraries/nexus/` under another library, or Nexus's own checkout in a folder named
  `nexus`. The whole name has to match, so a library whose name only ends in nexus is not read as Nexus. A
  Nexus checkout in a folder of another name is missed, which fails closed: the marker is not recognized and
  the copied value it wraps is still reported. A namespace
  import and a re-export from outside the folder are not read. No checker is asked: the values sit in an
  object literal at the top of the file, where nothing can shadow an import.
- A marker reports `staleSameAsEnglish` unless its one argument, read through `as`, `satisfies` and
  parentheses, is a string literal equal to English's value at the key. When English changes, the marker
  reports rather than hiding the translation the key now needs, the job the unused-disable check did for
  the disables the marker replaces. A marker below the length floor is checked the same way, since it
  claims English's value.
- A marker on a key English does not have is left alone, as every value on such a key is.

The import's resolution is `ReadsModuleResolution`, which the findings key covers, so the program
fingerprint is still only the English tables.

## Values read through type-only wrappers

A value is read through `as`, `satisfies` and parentheses on the locale side and the English side alike,
strings and nested objects both. Reading only a bare literal let `'Hello' as string` pass without a word, and
let a wrapped English value drop its key from the comparison.

## Divergence from the ESLint original

ahra's `LocalizationNoUntranslatedValueRule` reads a value only when it is a string literal or an object, with
parentheses invisible to it as they are to every ESTree rule, and knows no marker. This port differs in two
ways, both deliberate:

- It accepts a copied value inside Structure's or Nexus's `sameAsEnglish`, and reports a marker whose argument is not
  English's value. The original has no marker, so every correct cognate there needs a disable.
- It reads values through `as` and `satisfies`, where the original skips them silently. A wrapped copy that
  the original passes is reported here.

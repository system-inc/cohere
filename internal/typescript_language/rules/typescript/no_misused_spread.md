# `@typescript-eslint/no-misused-spread`

|                        |                                                                                                          |
| ---------------------- | -------------------------------------------------------------------------------------------------------- |
| **Recommendation**     | **Strong Yes**                                                                                           |
| Violations in ahra     | **2** (measured 2026-10-01, after dropping the string branch; the gate adds the four string sites below) |
| Plugin                 | `@typescript-eslint`                                                                                     |
| Auto-fixable           | no                                                                                                       |
| Needs type information | yes                                                                                                      |

## What it checks

Disallow using the spread operator when it might cause unexpected behavior

## Deliberate divergence: no string branch

Upstream also reports a string spread into an array or a call (`noStringSpread`) and asks for
`Intl.Segmenter`, because spread yields code points rather than the graphemes a reader sees. Cohere
drops that branch, by Kirk's ruling of 2026-10-01 (review option C). Whether a string should be
walked by code point or by grapheme is intent the rule cannot see; spread is the correct code-point
iteration, and upstream's only repair, `Array.from(text)`, is the same iteration under another name,
so every finding either launders or is wrong. The object cascade (Promise, function, Map, array,
iterable, class instance, class declaration), which catches silent data loss, is unchanged.

So cohere is silent where the gate reports, on the four string sites ahra had:

| site                                                                   | why the code wants code points              |
| ---------------------------------------------------------------------- | ------------------------------------------- |
| `libraries/structure/libraries/nexus/source/geography/Countries.ts:13` | `ISO` letters mapped to regional indicators |
| `modules/openai/PngTextMetadata.ts:64`                                 | a Latin-1 filter                            |
| `modules/pensieve/PensieveDailyQuotes.ts:163`                          | quote-mark scanning                         |
| `modules/pensieve/PensieveDailyQuotes.ts:201`                          | ignored characters filtered out             |

ESLint draws the same line through Nexus's `NexusTypeScriptEsLintPlugin`, whose wrapper of this rule
drops `noStringSpread` (Nexus 4e3395d), so the linters agree on all four (#cn8sthd). The fixture is
`TestNoMisusedSpreadLeavesStringSpreadAlone`: upstream invalid 0 through 13 verbatim, the four ahra
sites, the constructor shape, and a control proving the object cascade still reports in the same
harness. The `allow` option is kept for parity of the option surface; nothing in ahra sets it.

## Deliberate divergence: a class whose copy is complete

Upstream reports every spread of a class instance, because the copy drops the prototype. Cohere
reports one only when the prototype holds something to lose. By @system_cohere's ruling of
2026-10-03, from api's decorated GraphQL and Serializable data classes (#ynneze5), an instance is
exempt when its class and every base class in its chain:

- are declared only as classes in the program's own source: not ambient (`declare class`), not in a
  declaration file, not in a package, and not merged with an interface, which can describe methods a
  mixin installs;
- declare no instance method, get or set accessor, or auto-accessor (static members live on the
  constructor, which an instance never carried);
- declare no `#private` member, which a spread does not copy;
- carry only decorators (on the class, a member or a constructor parameter) that resolve to our own
  source.

A union is exempt only when every class instance in it is. The remaining trust is the last clause's:
one of our own decorators could install a prototype accessor at runtime, which no type shows, and
the copy would silently lack it. Base's and api's decorators register metadata only, and third-party
decorators such as MobX's `@observable` or Lit's `@property` stay outside the exemption.

So cohere is silent where ESLint reports on upstream's invalid 69 through 76 and 83, every one a
fields-only class, and on api's 24 spreads of its data classes. ahra and www have none, measured
before and after on 2026-10-03. The fixture is `TestNoMisusedSpreadExemptsAClassWhoseCopyIsComplete`:
the nine upstream cases verbatim, then each clause with the case it exempts and the case it must
still report.

## Deliberate divergence: a library's own objects

The default library declares `Request`, `URL` and most of the platform's objects as an interface beside a
`declare var` with a `new`, so this rule has always taken one for a class instance, by its declaration. That is
right for nearly all of them: `{ ...request }` is empty, and a request sent on from it goes out as a `GET`. Three
kinds of copy lose nothing their author missed, and upstream reports them all (#pfkn5cr):

| cohere is silent on                                                          | why                                                               |
| ---------------------------------------------------------------------------- | ----------------------------------------------------------------- |
| a `DOMStringMap`, a `Storage`, a `Location` or a `Window`                    | its members are its own, so the copy has them                     |
| a type whose iterator is optional, as `Partial<CSSStyleDeclaration>`         | it is a set of options, and spreading it is how it is used        |
| a library's error, in a literal that writes `name` and `message` too         | the author has copied by hand what a spread leaves out            |

- The four types are a list, each the library's own global and never a type that shares its name. No declaration
  tells them apart: a string index signature is on a form as well, whose copy holds none of its fields.
- The list was made by copying the platform's objects in Chrome 159, some 280 types of them, and checking the
  candidates in Firefox 149. A `CSSStyleDeclaration` and a form's `elements` keep their names in a copy in Chrome and
  lose them in Firefox, so both are reported.
- jsdom 31.3.0, where most tests that copy a `Location` or a `Window` run, keeps the members of all four.
- A `Storage` is reported when the literal writes a member of `Storage`'s own and leaves another out,
  `{ ...localStorage, setItem: refuse }`. A spread copies the stored items alone, so that stand-in has no `getItem`.
- An error's `name` is asked for with its `message`, since code tells failures apart by it: a copy with the message
  alone is never again an `AbortError`. An `AggregateError` is silent only when the literal writes `errors` as well,
  and a `SuppressedError` its `error` and `suppressed`, since their own types say those are there. One of either typed
  as a plain `Error` can't be told.
- A class of the program's that extends `Error` is judged as any class, since it may have methods of its own.

The message differs from upstream's too, under the same id. A library's global is named, with what to write instead.
A `Request` is told to go through `new Request(request, { ... })`, since one made of its members read by name throws in
Node when it has a body: `duplex` option is required. What `fetch` takes as headers is told to go through
`new Headers(...)`, where upstream says the copy will be a list of indices, which is true of only one of the forms it
may have. Two bugs of our own were that shape, a caller's `Headers` laid under or over a default, and each is a row.

The fixture is `TestNoMisusedSpreadOfALibrarysObject`.

## Known limits

- **A platform object behind another type.** A function that takes a `RequestInit` may be handed a whole `Request`,
  and `{ ...options }` then loses its method and body. The type says options, so nothing is reported.
- **A class behind an interface.** `{ ...client, get }` of a `Client` that is an `HttpClient` loses `post`.
- **A rest.** `const { headers, ...rest } = request` leaves `rest` empty. Only spreads are read, as upstream.
- **A platform type with no constructor in its declaration,** as `ExecutionContext` in `@cloudflare/workers-types`.
- **A whole object handed to a parameter of options.** `applyStyles(ghost, source.style)`, where the parameter is a
  `Partial<CSSStyleDeclaration>`, gives `{ ...styles }` an element's own style, whose copy is empty in Firefox. Any type
  with an optional iterator is taken for options.
- **A `Window`'s listeners.** A copy has no `addEventListener`, `removeEventListener` or `dispatchEvent`, and is silent.
- **A `Storage`'s copy used as one,** `const before = { ...localStorage }` and then `before.getItem('theme')`.
- **A stored item called `key`, `length` or `clear`.** `{ ...localStorage, key: 'abc' }` is taken for a stand-in for the
  storage itself, and reported.
- **A `Location` or a `Window` in happy-dom.** In 21.0.4 a copy of its `Location` has no `href`, and a copy of its
  `Window` has nearly nothing. The types are the browser's, so nothing tells the two apart.
- **A `DOMException`'s `code`,** when its name and message are copied by hand. It is a legacy field few people read,
  so asking for it by name would be one more report about nothing.
- **A merge of any two objects,** `{ ...current, ...value }` of two `object`s, one of them a `Date`.

## Why this recommendation

Catches a defect rather than a preference, and the cleanup is small enough to do in one pass.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, which is what makes the count in the table above the real cost.

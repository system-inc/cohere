# `@typescript-eslint/no-misused-spread`

|                        |                      |
| ---------------------- | -------------------- |
| **Recommendation**     | **Strong Yes**       |
| Plugin                 | `@typescript-eslint` |
| Auto-fixable           | no                   |
| Needs type information | yes                  |

## What it checks

Disallow using the spread operator when it might cause unexpected behavior

## Deliberate divergence: no string branch

Upstream also reports a string spread into an array or a call (`noStringSpread`) and asks for
`Intl.Segmenter`, because spread yields code points rather than the graphemes a reader sees. Cohere
drops that branch. Whether a string should be walked by code point or by grapheme is intent the rule
cannot see; spread is the correct code-point iteration, and upstream's only repair,
`Array.from(text)`, is the same iteration under another name, so every finding either launders or is
wrong. The object cascade (Promise, function, Map, array, iterable, class instance, class
declaration), which catches silent data loss, is unchanged.

So cohere is silent where upstream reports, and at each kind of site the code wants code points:
`ISO` letters mapped to regional indicators, a filter that keeps Latin-1 characters, a scan for
quotation marks, ignored characters filtered out.

Nexus's ESLint plugin wraps this rule to drop `noStringSpread`, so the linters agree (#cn8sthd). The
fixture is `TestNoMisusedSpreadLeavesStringSpreadAlone`: upstream invalid 0 through 13 verbatim,
four sites of the kinds above, the constructor shape, and a control proving the object cascade still
reports in the same harness. The `allow` option is kept for parity of the option surface.

## Deliberate divergence: a class whose copy is complete

Upstream reports every spread of a class instance, because the copy drops the prototype. Cohere
reports one only when the prototype holds something to lose. By @system_cohere's ruling of
2026-10-03 (#ynneze5), made for data classes whose decorators describe them, an instance is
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
the copy would silently lack it. Base's decorators register metadata only, and third-party
decorators such as MobX's `@observable` or Lit's `@property` stay outside the exemption.

So cohere is silent where ESLint reports on upstream's invalid 69 through 76 and 83, every one a
fields-only class. The fixture is `TestNoMisusedSpreadExemptsAClassWhoseCopyIsComplete`: the nine
upstream cases verbatim, then each clause with the case it exempts and the case it must still
report.

## Why this recommendation

Catches a defect rather than a preference, and the cleanup is small enough to do in one pass.

## What fixing looks like

Not auto-fixable. Each site needs a human decision, and that is the real cost of turning it on.

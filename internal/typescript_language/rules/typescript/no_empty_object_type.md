# `@typescript-eslint/no-empty-object-type`

|                        |                            |
| ---------------------- | -------------------------- |
| Violations in ahra     | none (measured 2026-12-10) |
| Plugin                 | `@typescript-eslint`       |
| Auto-fixable           | no, suggestions only       |
| Needs type information | no                         |

## What it checks

Disallow accidentally using the "empty object" type

## Deliberate divergence: `@augmentationTarget <why>`

Upstream reports every empty interface its options do not allow, and reads no doc tag. Cohere leaves
alone an empty interface whose own doc comment carries `@augmentationTarget` with a reason: the
interface a library declares so that projects add members to it by declaration merging. It must be an
interface, since a type alias cannot be merged into, and the library has nothing to put in it.
Structure's `ProductIdentifiersInterface` is the case, filled by each project's `declare module`
block:

```ts
/** @augmentationTarget each project adds its product identifiers by module augmentation */
export interface ProductIdentifiersInterface {}
```

The tag exempts the declaration that carries it, whether it extends nothing or one type. It is read
from a `/** */` doc comment only, the way nexus/correctness-no-caller-data-mutation reads
`@processState`, and both rules read it through the shared `ecmascript/doc_tags` shelf.

Still reported, as upstream reports them:

- the same interface with the tag in a `/* */` block or a `//` line comment;
- another declaration of the same name that does not carry the tag itself;
- a type alias of `{}`, tagged or not, since nothing can merge into an alias;
- an empty interface with a tag of any other name.

A bare `@augmentationTarget`, with no reason after it, is reported at the tag
(`augmentationTargetWithoutReason`) on any interface the rule reads, and exempts nothing, so its
empty interface reports as well. Under `allowInterfaces: 'always'` the rule reads no interface, and a
bare tag goes unreported there like everything else about interfaces.

ahra's ESLint twin runs upstream's rule, which does not read the tag, so the two linters differ on a
tagged interface; ahra's parity records why. The fixtures are
`TestNoEmptyObjectTypeLetsAnAugmentationTargetStayEmpty`,
`TestNoEmptyObjectTypeReportsABareAugmentationTarget` and
`TestNoEmptyObjectTypeReadsTheTagOnlyWhereItIsWritten` (#nk4afxg).

## Where the house sets differ from upstream's default

`cohere:system-inc/structure` and `cohere:system-inc/base` set `allowInterfaces:
'with-single-extends'`, upstream's own option, so an interface extending one type with no members of
its own passes there: nexus's `JsonArrayInterface extends Array<JsonType>` and its readonly twin
(#eg0ev5s).

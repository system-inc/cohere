# `@typescript-eslint/no-empty-object-type`

|                        |                                                                                                                                                                                              |
| ---------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Violations in ahra     | none (measured 2026-12-10)                                                                                                                                                                   |
| Plugin                 | `@typescript-eslint`                                                                                                                                                                         |
| Auto-fixable           | no, suggestions only                                                                                                                                                                         |
| Needs type information | yes, only to resolve an interface's one supertype to the `AugmentationTargetInterface` marker, and each marker's own declaration by its symbol; without a checker no marker exempts anything |

## What it checks

Disallow accidentally using the "empty object" type

## Deliberate divergence: `extends AugmentationTargetInterface`

Upstream reports every empty interface its options do not allow. Cohere leaves alone an empty interface
that extends `AugmentationTargetInterface`, the marker Nexus declares: the interface a library declares
so that projects add members to it by declaration merging. It must be an interface, since a type alias
cannot be merged into, and the library has nothing to put in it. Structure's
`ProductIdentifiersInterface` is the case, filled by each project's `declare module` block:

```ts
// Each project adds its product identifiers by module augmentation.
export interface ProductIdentifiersInterface extends AugmentationTargetInterface {}
```

The supertype is resolved through the checker, through a renamed or namespace import and a re-export,
to the marker's declaration, which is recognized by its name and shape, an exported interface named
`AugmentationTargetInterface` with no type parameters, no supertype and no members, never by the file
declaring it. The marker's own empty declaration is the one other empty interface it lets stand.

Still reported, as upstream reports them:

- an interface extending a same-named interface in any other shape: with a member, not exported, or
  generic;
- an interface extending one that extends the marker in turn, or an alias of the marker;
- an interface extending the marker where no checker is at hand, since the supertype can't be resolved.

The doc tag `@augmentationTarget <why>` says the same, and is still read beside the marker until each
house has moved to it (#6bjfem3). It exempts the declaration that carries it, whether it extends nothing
or one type. It is read from a `/** */` doc comment only, through the shared `ecmascript/doc_tags`
shelf. Still reported beside it: the tag in a `/* */` block or a `//` line comment, another declaration
of the same name that does not carry the tag itself, a type alias of `{}`, and an empty interface with a
tag of any other name. A bare `@augmentationTarget`, with no reason after it, is reported at the tag
(`augmentationTargetWithoutReason`) on any interface the rule reads, and exempts nothing, so its empty
interface reports as well. Under `allowInterfaces: 'always'` the rule reads no interface, and a bare tag
goes unreported there like everything else about interfaces.

ahra's ESLint twin runs upstream's rule, which reads neither, so the two linters differ on a marked or
tagged interface; ahra's parity records why. The fixtures are
`TestNoEmptyObjectTypeReadsTheAugmentationTargetMarker`,
`TestNoEmptyObjectTypeLetsTheAugmentationTargetMarkerStayEmpty`,
`TestNoEmptyObjectTypeCountsTheAugmentationTargetMarker`,
`TestNoEmptyObjectTypeLetsAnAugmentationTargetStayEmpty`,
`TestNoEmptyObjectTypeReportsABareAugmentationTarget` and
`TestNoEmptyObjectTypeReadsTheTagOnlyWhereItIsWritten` (#nk4afxg, #6bjfem3).

## The declaration marker's own declaration

Nexus also declares `export interface DeclarationInterface {}`, the marker a class implements so
`nexus/consistency-require-constant-casing` judges its instances as exported data, PascalCase. That
declaration is left alone by the same identity as `AugmentationTargetInterface`'s: every declaration of
its symbol has to be the empty exported interface, so one merged with a declaration that adds a member
reports. Only the marker itself: an empty interface extending `DeclarationInterface` exempts nothing and
reports as any empty interface with a supertype does, unless `allowInterfaces: 'with-single-extends'`
lets it stand. The fixture is `TestNoEmptyObjectTypeLetsTheDeclarationMarkerStayEmpty` (#9epwj86).

## Where the house sets differ from upstream's default

`cohere:system-inc/structure` and `cohere:system-inc/base` set `allowInterfaces:
'with-single-extends'`, upstream's own option, so an interface extending one type with no members of
its own passes there: nexus's `JsonArrayInterface extends Array<JsonType>` and its readonly twin
(#eg0ev5s).

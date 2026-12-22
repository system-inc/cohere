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

The contract was a doc tag first, `@augmentationTarget <why>`, which TypeScript can't see. It is read
nowhere now (#6bjfem3): a doc comment carrying it, on an interface or anywhere else in the file, is
reported at the tag (`contractTag`) under any options, with a message naming the marker, and it exempts
nothing, so its empty interface reports as any other does. Write `extends AugmentationTargetInterface`,
and keep the tag's reason as an ordinary comment beside the declaration. The tag in a `/* */` block, a
`//` line comment, backticks or a string is no tag, since the JSDoc parser reads none of them as one.

ahra's ESLint twin runs upstream's rule, which reads neither, so the two linters differ on a marked
interface and on the refused tag; ahra's parity records why. The fixtures are
`TestNoEmptyObjectTypeReadsTheAugmentationTargetMarker`,
`TestNoEmptyObjectTypeLetsTheAugmentationTargetMarkerStayEmpty`,
`TestNoEmptyObjectTypeCountsTheAugmentationTargetMarker` and
`TestNoEmptyObjectTypeRefusesTheAugmentationTargetTag` (#nk4afxg, #6bjfem3).

## The declaration marker's own declaration

Nexus also declares `export interface DeclarationInterface {}`, the marker a class implements so
`nexus/consistency-require-constant-casing` judges its instances as exported data, PascalCase. That
declaration is left alone by the same identity as `AugmentationTargetInterface`'s: every declaration of
its symbol has to be the empty exported interface, so one merged with a declaration that adds a member
reports. Only the marker itself: an empty interface extending `DeclarationInterface` exempts nothing and
reports as any empty interface with a supertype does, unless `allowInterfaces: 'with-single-extends'`
lets it stand. The fixture is `TestNoEmptyObjectTypeLetsTheDeclarationMarkerStayEmpty` (#9epwj86).

## The transport outcome marker's own declaration

Nexus's third empty marker is `export interface TransportOutcomeInterface {}`, carried by the type of what a
transport's request came back as, which `nexus/consistency-no-answer-in-outcome-name` reads. It holds no
member so that no value holds or sends anything for it. Its declaration is left alone by the same identity,
and an empty interface extending it reports. The fixture is
`TestNoEmptyObjectTypeLetsTheTransportOutcomeMarkerStayEmpty` (#yj78rfq).

## Where our sets differ from upstream's default

`cohere:system-inc/structure` and `cohere:system-inc/base` set `allowInterfaces:
'with-single-extends'`, upstream's own option, so an interface extending one type with no members of
its own passes there: nexus's `JsonArrayInterface extends Array<JsonType>` and its readonly twin
(#eg0ev5s).

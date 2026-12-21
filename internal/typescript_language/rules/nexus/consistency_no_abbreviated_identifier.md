# `nexus/consistency-no-abbreviated-identifier`

|                        |                                                  |
| ---------------------- | ------------------------------------------------ |
| Plugin                 | Our own Nexus rule, `nexus`                      |
| Auto-fixable           | no; the suggested name travels in the message    |
| Needs type information | yes, to decide which property spellings are ours |

## What it checks

An abbreviated name where it is declared: a binding, a function, a type, a label, and a member of an
interface, a type literal, a class or an object literal. `policy/Abbreviations.json` holds the
vocabulary. A name is judged once, at its declaration, and never at its reads. The rule's doc comment
in `consistency_no_abbreviated_identifier.go` carries the reasoning and every exemption.

## External types

A type alias or interface whose name ends in `ExternalType` or `ExternalInterface` declares an outside
contract: a shape whose spelling someone outside the project decides, a JSON API, a device's protocol, a
file format (#84dm6sr). Its members are not judged, at any depth of its declared shape: a member of a
type literal nested in another member's type, in an array or a union, or in a parameter of a method
the contract declares.

    interface YouTubeSearchParametersExternalInterface { maxResults: number; q: string }

The decision rests on where a member is declared, never on the name of the type it is read through,
so a type that extends, intersects or picks from an External type carries the members it took from
it. Restating one of them is quiet, and a member of its own is judged:

    // maxResults is the contract's and passes; pageMs is the project's and is reported
    interface NarrowSearch extends YouTubeSearchParametersExternalInterface { maxResults: number; pageMs: number }

A read through an External type and a literal typed by one need nothing of their own: the rule judges
no read, and a key a type declares is judged at that declaration.

A key an index signature gives has no declaration of its own, so a literal typed `Record<string, X>`
is judged where it is written, as the project's own names. A lookup table whose keys someone outside the
project chose, locale codes or HTML entity names, says so with an External alias, or with an index
signature an External interface declares, and its keys are the contract's (#8q4bfg9):

    type HtmlEntityTableExternalType = Record<string, string>;
    const namedHtmlEntities: HtmlEntityTableExternalType = { lt: '<', gt: '>' };

A key a mapped type makes from its key type is the key type's literal, so a literal typed by a `Record`
or any mapped type over an External alias, over a union of External aliases, or over `keyof` an
External interface or alias, holds the contract's keys too (#9qsswva). The checker finds the mapped type and its key type, never the key's text:

    type GraphQlTypeNameExternalType = 'Int' | 'ID';
    const scalars: Readonly<Record<GraphQlTypeNameExternalType, string>> = { Int: 'number', ID: 'string' };

A value under such a key is the project's again, and its own keys are judged.

What stays judged:

- The External type's own name, which is the project's: `type ctxExternalType` is reported.
- A nested type with a name of its own. `items: SearchItem[]` inside an External interface leaves
  `SearchItem` its own declaration, judged unless its name is External too.
- A type literal outside the contract's shape: a variable's annotation, a function's parameter, a
  type parameter's constraint.
- A look-alike name: `SearchExternalTypes`, `MyExternal`, `SearchExternalInterfaceShape`.

## Interfaces that merge into a library's

An interface that merges into one a library declares, lib's or an installed package's, at a script's
top level or inside `declare global`, carries the library's name, and renaming it ends the merge. Its
own name is not judged, as the members it adds already are not:

    // OpenNext declares the global CloudflareEnv; Structure's adds its bindings to it
    interface CloudflareEnv { ASSETS: Fetcher }

The checker decides the merge (`rule.MergesWithLibrary`), so a module's own `export interface
CloudflareEnv`, which merges with nothing, is judged, and so is a global no library declares, in a
source file or the program's own declaration file. Only an interface's name is the library's: a global
variable redeclaring one a package declares is judged.

## External schemas

A const whose name ends in `ExternalSchema` reads an outside contract as a schema, and its keys are
the contract's spelling, at any depth of its initializer (#y6z69s2). A key in `Schema.object({...})`
takes a record as its contextual type, so no External type can reach it, and the const's name says it
instead:

    const TurnExternalSchema = Schema.object({
        durationMs: Schema.number().optional(),
        repositories: Schema.array(Schema.object({ ref: Schema.string() })).nullable(),
    });

The walk climbs from the key through the expressions a schema is built from: object literals and their
property values, call arguments and callees, property accesses like `.nullable()`, and array literals.

What stays judged:

- The const's own name: `const ctxExternalSchema` is reported.
- A key in a function or arrow the initializer holds, or in a function it calls, which is the project's
  own code: `Schema.lazy(() => Schema.object({ pageMs }))` reports `pageMs`.
- A `let`, and a look-alike name: `SearchExternalSchemas`, `MyExternal`.
- A literal beside the schema in the same file.

## Schemas whose check is annotated to an interface

A key of a schema's object literal takes a record as its contextual type, so no declaration reaches it.
When the schema's check is annotated to an interface, and the interface declares the key, the name was
chosen at that declaration and is judged there, under its own directive, so the schema's copy is not
judged again (#502an5t):

    export interface JournalEntryInterface {
        // cohere-disable-next-line nexus/consistency-no-abbreviated-identifier -- drizzle-kit's key
        idx: number;
    }
    const journalEntrySchema = Schema.object({ idx: Schema.number() });
    export const isJournalEntry: GuardType<JournalEntryInterface> = journalEntrySchema.check;

The checker decides it, never a name: a guard is a value with one call signature narrowing its first
parameter, the key is found in the type the schema's check narrows to by the declaration the checker
carries over from the literal, and the interface's member is the property at the same place in the
annotated type, through unions, `undefined`, and an array's elements, so a nested
`Schema.array(Schema.object({ idx }))` mirrors `entries?: JournalEntryInterface[]`.

What stays judged:

- A schema with no annotated guard, or one annotated to its own output (`typeof schema.check`).
- A key the interface leaves out, at the top or in an array's elements.
- A literal beside the schema, and a second schema the guard does not cover.

External exempts the rules about names and two rules about values and shapes.
`nexus/consistency-require-identifier-casing` and `nexus/consistency-no-ambiguous-identifier` honor it
the same way, through the same helper, `rule.IsExternalContractMember`.
`nexus/consistency-require-pascal-case-string-literal` leaves a string literal type in an External type
alone, and `nexus/consistency-no-boolean-outcome` an outcome flag, each through
`rule.IsInExternalContractType`. Every other rule judges an External type or schema as any other.

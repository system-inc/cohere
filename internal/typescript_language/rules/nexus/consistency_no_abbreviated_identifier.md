# `nexus/consistency-no-abbreviated-identifier`

|                        |                                                  |
| ---------------------- | ------------------------------------------------ |
| Plugin                 | Nexus house rule, `nexus`                        |
| Auto-fixable           | no; the suggested name travels in the message    |
| Needs type information | yes, to decide which property spellings are ours |

## What it checks

An abbreviated name where it is declared: a binding, a function, a type, a label, and a member of an
interface, a type literal, a class or an object literal. `policy/Abbreviations.json` holds the
vocabulary. A name is judged once, at its declaration, and never at its reads. The rule's doc comment
in `consistency_no_abbreviated_identifier.go` carries the reasoning and every exemption.

## External types

A type alias or interface whose name ends in `ExternalType` or `ExternalInterface` declares an outside
contract: a shape whose spelling someone outside the house decides, a JSON API, a device's protocol, a
file format (#84dm6sr). Its members are not judged, at any depth of its declared shape: a member of a
type literal nested in another member's type, in an array or a union, or in a parameter of a method
the contract declares.

    interface YouTubeSearchParametersExternalInterface { maxResults: number; q: string }

The decision rests on where a member is declared, never on the name of the type it is read through,
so a type that extends, intersects or picks from an External type carries the members it took from
it. Restating one of them is quiet, and a member of its own is judged:

    // maxResults is the contract's and passes; pageMs is the house's and is reported
    interface NarrowSearch extends YouTubeSearchParametersExternalInterface { maxResults: number; pageMs: number }

A read through an External type and a literal typed by one need nothing of their own: the rule judges
no read, and a key a type declares is judged at that declaration.

What stays judged:

- The External type's own name, which is the house's: `type ctxExternalType` is reported.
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
- A key in a function or arrow the initializer holds, or in a function it calls, which is the house's
  own code: `Schema.lazy(() => Schema.object({ pageMs }))` reports `pageMs`.
- A `let`, and a look-alike name: `SearchExternalSchemas`, `MyExternal`.
- A literal beside the schema in the same file.

External exempts the rules about names and nothing else. `nexus/consistency-require-identifier-casing`
and `nexus/consistency-no-ambiguous-identifier` honor it the same way, through the same helper,
`rule.IsExternalContractMember`; every other rule judges an External type or schema as any other.

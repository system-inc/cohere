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

External exempts the rules about names and nothing else. `nexus/consistency-require-identifier-casing`
and `nexus/consistency-no-ambiguous-identifier` honor it the same way, through the same helper,
`rule.IsExternalContractMember`; every other rule judges an External type as any other.

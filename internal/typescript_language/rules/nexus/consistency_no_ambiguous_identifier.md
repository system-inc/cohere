# `nexus/consistency-no-ambiguous-identifier`

|                        |                                      |
| ---------------------- | ------------------------------------ |
| Plugin                 | Our own Nexus rule, `nexus`          |
| Auto-fixable           | no; the suggestion is in the message |
| Needs type information | no                                   |

## What it checks

A single lowercase letter where it is declared, with `e` told whether it reads as an error or an
event. `x`, `y`, `z` and the bare `_` pass, and so do names somebody else chose: property signatures,
object keys, property reads, imports. The rule's doc comment in `consistency_no_ambiguous_identifier.go`
carries the reasoning.

## External types

A type alias or interface whose name ends in `ExternalType` or `ExternalInterface` declares an outside
contract, a shape whose spelling someone outside the project decides (#84dm6sr). A member anywhere in its
declared shape is the contract's name and is not judged: `interface SearchExternalInterface { q(): string }`
passes.

A const whose name ends in `ExternalSchema` is an outside contract too (#y6z69s2): a method of an
object literal anywhere in its initializer is the contract's name, so
`const SearchExternalSchema = Schema.object({ q() {} })` passes. Its plain keys are object keys, which
the rule never judges.

The rule reads no types, so a class's members are the contract's only where the class names the
External type in its own `implements` clause, as written or as the last name of a qualified one:

    class Client implements SearchExternalInterface { q = '' }            // passes
    class Client implements Contracts.SearchExternalInterface { q = '' }  // passes

An External interface imported under another name, or reached through a type the class implements
that extends it, is not seen, and the member is reported:

    import type { SearchExternalInterface as Search } from './contract';
    class Client implements Search { q = '' }                             // reported

That fails closed. The finding is visible, and someone answers it by renaming the member or by naming
the type External where the class names it, which is better than a silence nobody chose. A static
member implements nothing and is judged, and so is a member of a class that extends rather than
implements. The fixtures in `TestConsistencyNoAmbiguousIdentifierLeavesExternalContractMembersAlone`
hold each of these.

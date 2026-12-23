# `nexus/consistency-no-interface-prefix`

|                        |                                                                                  |
| ---------------------- | -------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `cohere:style`, beside `nexus/consistency-require-type-suffix` |
| Plugin                 | cohere-native, `nexus`                                                           |
| Auto-fixable           | no, deliberately (a rename moves every use, across files the rule doesn't see)   |
| Needs type information | only to tell a name someone else gave                                            |

## What it checks

An interface, a type alias, a class or an enum, exported or not, whose name starts with an `I` that only says
interface: an `I`, then a capital, then two small letters. `IOrderInterface` is told `OrderInterface`. The suffix says
already what kind of type it is, and the letter in front comes before the word a reader looks for.

`interface IOrder` breaks this rule at one end and `nexus/consistency-require-type-suffix` at the other. Both report
it, and both messages name `OrderInterface`. One function, `withoutInterfacePrefix`, says which names have the prefix,
and both rules ask it, so neither suggests a name the other refuses.

## What it leaves

- `IdentifierType`, `IpAddressInterface` and `IDsType`, which the letters leave out.
- A name that starts with a brand `policy/Brands.json` lists, its small i written as a capital:
  `IMessageThreadInterface`, `IPhoneModelType`. `IPadding` is no iPad, so it is reported.
- A name that starts with `IFrame`, HTML's iframe: `IFrameProperties`. `IFramework` is reported.
- A name someone else gave: a declaration merging with a library's, one restating TypeScript's own `IArguments`, and
  an export of a module the program does not implement.

## What it misses

`IMessageInterface` may say iMessage, or may be a message with an `I` in front. The name alone can't tell, so the rule
says nothing. The same goes for a `Phone`, a `Pad`, a `Cloud` or a `Tunes` with an `I` in front.

## Swift

`internal/documentation_data/SwiftPortVerdicts.json` gives it the verdict `NotApplicable`, as it gives
`nexus/consistency-require-type-suffix`.

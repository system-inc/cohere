# `nexus/consistency-no-interface-prefix`

|                        |                                                                                     |
| ---------------------- | ----------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `cohere:style`, beside `nexus/consistency-require-type-suffix` |
| Plugin                 | cohere-native, `nexus`                                                              |
| Auto-fixable           | no, deliberately (a rename moves every use, across files the rule doesn't see)      |
| Needs type information | only to tell a name someone else gave, and a global's                               |

## What it checks

An interface, a type alias, a class or an enum, exported or not, whose name starts with an `I` that only says
interface. `IOrderInterface` is told `OrderInterface`. The suffix says already what kind of type it is, and the letter
in front comes before the word a reader looks for.

The `I` is read as that prefix in front of a word, a capital and two small letters, and in front of an initialism
`policy/Initialisms.json` lists: `IUiState`, `IDbConnection`, `IHTTPClient`.

An export that gives a type such a name is checked too, `export type { Account as IAccount }`.

`interface IOrder` breaks this rule at one end and `nexus/consistency-require-type-suffix` at the other. Both report
it, and both messages name `OrderInterface`. `nexus/consistency-no-uppercase-initialism` tells `IAPIResponse`
`ApiResponse`. One function, `withoutInterfacePrefix`, says which names have the prefix, and all three rules ask it, so
none suggests a name another refuses, with one exception under the known limits.

Where the file already has the name it would suggest, the message asks for one that says how the two differ. It does the
same where that name is a global's, from TypeScript's own libraries or an installed package: `class IMap` is not told
`Map`, which would hide the language's own.

A name held only by a type `nexus/consistency-require-type-suffix` tells to take another is suggested in two steps.
Beside `interface Order`, `class IOrder` is told to rename that to `OrderInterface` first, then to take `Order`. The
order matters: a class and an interface of one name merge into one type, and nothing reports it. Where `OrderInterface`
is in use too, there is no first step to give, so the message asks for a name that says how the two differ.

## When the I belongs to the word

Write it as one word. An index node is an `InodeInterface`, and the message offers that name.

## What it leaves

- `IdentifierType`, `IpAddressInterface`, `IDsType`, `IOStream` and `IDBStore`, which the letters leave out.
- A name whose own file shows the `I` is a letter of its own. `ITerm` beside `PTerm`: another type there has the same
  rest after another capital, or after II, III or IV, as `IChord` has beside `IIChord`, `IIIChord` or `IVChord`, or
  beside `IiChord`, as `nexus/consistency-no-uppercase-initialism` spells it. A `T` on a type alias, an `E` on an enum
  and a `C` or an `A` on a class don't count, since those letters say a kind as the `I` does. A name that goes on from
  one of these is left too, `IBeamConnection` where the file has `IBeam` and `HBeam`. And `IAgreeCheckboxProps` beside
  `IAgreeCheckbox`: the name without its `Props`, `Properties` or `Options` is a function or a constant the file
  declares or imports. Only the file itself is read, so an edit elsewhere can't change the answer.
- A name in screaming snake case, `IHTTP_STATUS`, with a type's suffix or without one. Such a spelling most often copies
  another system's.
- A name that starts with a brand `policy/Brands.json` lists, its small i written as a capital:
  `IMessageThreadInterface`, `IPhoneModelType`, `ICalEventInterface`. `IPadding` is no iPad, so it is reported.
- A name that starts with `IFrame`, HTML's iframe: `IFrameProperties`. `IFramework` is reported.
- A name someone else gave: a declaration merging with a library's, one restating TypeScript's own `IArguments`, and
  an export of a module the program does not implement.

## Known limits

It reports these, where the `I` is a word or a letter of its own and the rule finds no sign of it in the file. Spelled
as one word they pass:

- A product with a small i that `policy/Brands.json` doesn't hold: `IDealPayment`, `IHeartRadioStation`. There are two
  ways out: spell it as one word, `IdealPaymentInterface`, or add the brand to the list, which leaves every name that
  starts with it alone.
- `IGain` beside `ITerm` and `PTerm`. Only a type with the same rest shows the `I` is a letter, so `ITerm` is left and
  `IGain` is not.
- `INerveInterface` beside `VIINerveInterface`. Of the numerals longer than a letter only II, III and IV are read, since
  other capitals in front are more often an initialism: `IConfig` beside `CIConfig` has the prefix.
- `INode`, `IVec2`, `ISpyRound` and `IChingHexagram`, told `InodeInterface`, `Ivec2Interface`, `IspyRoundInterface` and
  `IchingHexagramInterface`.
- `ICSSOptions`, for an initialism of its own the list doesn't hold, whose rest is one it does.

It says nothing of these, where an `I` in front is likely the prefix:

- `IMessage`, `IPhoneNumber`, `ICloudProvider`, `ITunesList`, `IPadStart`, `IPodSpec`, `IRobotArm`, `IFrameRate`: a name
  that starts like a brand, or like an iframe. The name alone can't tell, and a miss costs less than a false report.
- `IOsProcess`, which is also how we spell iOS.
- `IWindow` beside `XWindow`, and `IAxis` beside `XAxis`: a type there has the same rest after another capital, though
  the X belongs to its word.
- `IXAxis` and `I2DSprite`: an `I` before a single letter or a digit.
- `_IOrder`, `I_Order` and `Iorder`, which spell the prefix another way.
- `ITvShow`, `IIpRange`, `IS3Config`: a short word or an initialism `policy/Initialisms.json` doesn't list.
- `export { Account as IAccount } from './Account'`, which doesn't say it is a type, and an import's local name.

A name that only an inner scope has, a function's type parameter or a type inside a namespace, is still suggested where
nothing in that scope uses the type: `interface IEntity` beside `function wrap<EntityInterface>()` is told
`EntityInterface`. The rename changes no meaning there, and `no-shadow` then reports the inner name. Where that scope
does use the type, the inner name would take its place, so the message says the file already has it.

And one name two rules disagree on: a type named only `I`. `nexus/consistency-require-type-suffix` tells it `IType` or
`IInterface`, and this rule reads that `I` as the prefix. Give it a name of more than a letter.

## Swift

`internal/documentation_data/SwiftPortVerdicts.json` gives it the verdict `NotApplicable`, as it gives
`nexus/consistency-require-type-suffix`.

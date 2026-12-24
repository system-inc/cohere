The casing rules take iPhone, iPad, iPod, iMac, iCloud, iTunes, iCal and iRobot at the start of a type's name, as they
take iMessage (#hg1x8sk). `iPhoneModel` passes, and `iPhonemodel` is told `iPhoneModel`. This holds for a type's name
in TypeScript and in Swift, and for an exported constant's and a file's in TypeScript. Each is spelled as its owner
spells it.

A new rule, `nexus/consistency-no-interface-prefix`, reports a type whose name starts with an `I` that only says
interface (#hg1x8sk): `IOrder` is told `OrderInterface`. It is on at error in `cohere:style` and in every set that
extends it, `cohere:typescript`, `cohere:react`, `cohere:next` and `cohere:tailwind` among them, so expect findings in a
project that names its types so. Where the `I` belongs to the word, as in `INode`, the message gives a name that keeps
it, `InodeInterface`. Where your file or a global already has the plain name, as `Map` is taken for `class IMap`, it
asks for a name that says how the two differ. To keep the prefix, set `'nexus/consistency-no-interface-prefix': 'off'`
under `rules` in your `Cohere.ts`.

`nexus/consistency-no-uppercase-initialism` suggests a type's name without an `I` that only says interface (#hg1x8sk).
`IAPIResponse` is told `ApiResponse`, where it was told `IapiResponse`. In TypeScript and in Go, a run of capitals now
splits at `DB`, `UI` and `IDB` too, so `UIURL` is told `UiUrl`.

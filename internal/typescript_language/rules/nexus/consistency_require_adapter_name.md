# `nexus/consistency-require-adapter-name`

|                        |                                                                                                  |
| ---------------------- | ------------------------------------------------------------------------------------------------ |
| **Recommendation**     | **Yes**, at `error` in the sets that judge Nexus, Base, Structure and the projects built on them |
| Plugin                 | cohere-native, `nexus`                                                                           |
| Auto-fixable           | no, deliberately (the variant is a person's choice)                                              |
| Needs type information | yes, to resolve the interface a clause or an annotation names through an import alias            |
| CPU                    | 8.7 ms on a project of 6,494 files (`--timing`, 2026-12-10)                                      |

## What it checks

Every capability in nexus has `<Capability>AdapterInterface`, what an adapter fills, and
`<Capability>Interface`, what code calls. A declaration declared as filling an adapter interface is
named `<Capability><Variant>Adapter`: `ClockNativeAdapter`, `FileSystemMemoryAdapter`,
`ImageStoreDiskAdapter`. The capability is read from the interface's own name, so a family outside
nexus follows the same shape with no list in cohere.

Judged: a concrete class that implements one, at any depth, and a module-level const or let whose
annotation is one or whose initializer `satisfies` one. Never judged: a parameter, a property, a local,
a destructured binding, an interface, a type alias, a cast, a union holding the interface, a value that
fills it by shape alone, `typeof` an adapter, and an interface named `AdapterInterface` alone.

The capability's first letter may be either case, since nexus exports its adapters PascalCase
(`export const ClockNativeAdapter`) and a file's own value is camelCase; casing is the casing rules'.

## Three decisions the task's first draft didn't make

**A type alias of another name is not followed.** Nexus's capability modules write
`export type PosixInterface = PosixAdapterInterface` and `export const Posix: PosixInterface`, where
callers get the very members the adapter fills. Followed to the interface, every one of those
capability objects read as a misnamed adapter, `Posix`, `Log`, `Dns` and their kind, and they were
most of the first census. The alias is a name of its own and names the capability, so the rule
resolves the written name through import and export aliases only. Pinned by
`the capability object typed by an alias of its adapter interface` and
`a class implementing a type alias of another name`.

**A function is not judged.** The task asked for factories, a module-level function whose return
type is the adapter interface. That shape is also every capability module's accessor,
`currentClock(): ClockAdapterInterface`, a function that unwraps an adapter, and a lookup by name.
The real factories already conform (`logRecordingAdapter`, `dnsBindingsAdapter`,
`httpBoundedAdapter`). A return type says what a function hands back, not that it makes one, so the
declaration can't tell the two apart. Pinned by `a function that returns one`.

**An abstract class is not judged, and an inherited `implements` counts.** An abstract class that
implements an adapter interface is a template its subclasses fill, not an adapter: Base's
`abstract class DrizzleAdapterBase implements OrmAdapterInterface`. Its concrete subclasses are the
adapters, and they say so only through `extends`, so a class is judged by the interfaces its own
`implements` names and by those of every class up its `extends` chain, read from their declarations
through the checker. Without that, the template's exemption would hide every adapter built on it. A
subclass of a concrete adapter is judged the same way, since it fills the same contract. Pinned by
`an abstract class that implements it`, `a concrete subclass of an abstract template` (both ways),
`a subclass two templates down`, `a subclass of an adapter` (both ways) and
`a subclass of an imported template under another name`.

## What it finds

- A test's stand-in defined at module level, `linuxPosix: PosixAdapterInterface`, which is
  `posixLinuxAdapter`.
- Adapters whose names leave out part of the capability, `ImageDiskAdapter` filling
  `ImageStoreAdapterInterface`. The repair is a rename of the interface or of the adapter, which is
  its owner's call.
- In Base, the concrete adapters built on `DrizzleAdapterBase` and `SqliteAdapter`, each filling
  `OrmAdapterInterface` through its chain. The two abstract templates pass.

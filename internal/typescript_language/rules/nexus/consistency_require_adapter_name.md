# `nexus/consistency-require-adapter-name`

|                        |                                                                                       |
| ---------------------- | ------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error in `system-inc/structure`; off in `system-inc/base` until #aavymc9  |
| Findings in ahra       | 4 on 2026-12-10: 1 in nexus (`Posix.test.ts`), 3 in `modules/ai`, each read and true  |
| Plugin                 | cohere-native, `nexus`                                                                |
| Auto-fixable           | no, deliberately (the variant is a person's choice)                                   |
| Needs type information | yes, to resolve the interface a clause or an annotation names through an import alias |
| CPU on ahra            | 8.7 ms over 6,494 files (`--timing`, 2026-12-10)                                      |

## What it checks

Every capability in nexus has `<Capability>AdapterInterface`, what an adapter fills, and
`<Capability>Interface`, what code calls. A declaration declared as filling an adapter interface is
named `<Capability><Variant>Adapter`: `ClockNativeAdapter`, `FileSystemMemoryAdapter`,
`MindRuntimeCodexAdapter`. The capability is read from the interface's own name, so a family outside
nexus follows the same shape with no list in cohere.

Judged: a concrete class that implements one, at any depth, and a module-level const or let whose
annotation is one or whose initializer `satisfies` one. Never judged: a parameter, a property, a local,
a destructured binding, an interface, a type alias, a cast, a union holding the interface, a value that
fills it by shape alone, `typeof` an adapter, and an interface named `AdapterInterface` alone.

The capability's first letter may be either case, since nexus exports its adapters PascalCase
(`export const ClockNativeAdapter`) and a file's own value is camelCase; casing is the casing rules'.

## Three decisions the task's first draft didn't make

**A type alias of another name is not followed.** Thirteen of nexus's capability modules write
`export type PosixInterface = PosixAdapterInterface` and `export const Posix: PosixInterface`, where
callers get the very members the adapter fills. Followed to the interface, every one of those
capability objects read as a misnamed adapter: the first census on ahra held 17 findings, 13 of them
`Posix`, `Log`, `Dns` and their kind. The alias is a name of its own and names the capability, so the
rule resolves the written name through import and export aliases only. Pinned by
`the capability object typed by an alias of its adapter interface` and
`a class implementing a type alias of another name`.

**A function is not judged.** The task asked for factories, a module-level function whose return type
is the adapter interface. A grep of today's trees found that shape on every capability module's
accessor, `currentClock(): ClockAdapterInterface` and eighteen more in nexus, on
`unscopedFileSystem(fileSystem)`, which unwraps an adapter, and on ahra's
`adapterForProviderName(providerName)`, a lookup. Every real factory there already conforms
(`logRecordingAdapter`, `dnsBindingsAdapter`, `httpBoundedAdapter`). A return type says what a function
hands back, not that it makes one, so the declaration can't tell the two apart. Pinned by
`a function that returns one`.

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

## The census, 2026-12-10

ahra (holds Structure and nexus), 4 findings, each read:

- `nexus/source/system/Posix.test.ts:17` `linuxPosix: PosixAdapterInterface`, a test's stand-in
  defined at module level. True: `posixLinuxAdapter`.
- `modules/ai/AiClaudeAdapter.ts:129`, `AiCodexAdapter.ts:298`, `AiGrokAdapter.ts:77`, each typed
  `AiProviderAdapterInterface`, so the capability is `AiProvider` and the names leave out `Provider`.
  True by the rule; the repair is a rename of the interface or of the three, which is ahra's call.

`phi/api-phi-health-cohere-zero` and `connected/www-connected-app-cohere-zero` could not be run: their
configs use spellings this cohere no longer reads (`"kind": "thirdParty"`, and a `CohereSettings.json`
not yet renamed `Cohere.jsonc`). A search of their source, submodules included, finds the adapters in
phi's `libraries/base`: the abstract templates `DrizzleAdapterBase` and `SqliteAdapter`, which pass,
and four concrete adapters the rule reports, each filling `OrmAdapterInterface` through its chain:
`DurableAdapter` (also `OrmDurableAdapterInterface`), `D1Adapter`, `BetterSqliteAdapter` and
`MySqlAdapter`. That is why the rule is off in `system-inc/base`. connected has no adapter interface.
The ahra count above was taken before inherited `implements` counted; a search of ahra finds no class
extending one of its adapters, so it should stand.

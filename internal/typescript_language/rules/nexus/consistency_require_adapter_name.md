# `nexus/consistency-require-adapter-name`

|                        |                                                                                       |
| ---------------------- | ------------------------------------------------------------------------------------- |
| **Recommendation**     | **Yes**, at error, in `system-inc/base` and `system-inc/structure` (#xj8b04y)         |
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

Judged: a class whose `implements` names one, at any depth, and a module-level const or let whose
annotation is one or whose initializer `satisfies` one. Never judged: a parameter, a property, a local,
a destructured binding, an interface, a type alias, a cast, a union holding the interface, a value that
fills it by shape alone, `typeof` an adapter, and an interface named `AdapterInterface` alone.

The capability's first letter may be either case, since nexus exports its adapters PascalCase
(`export const ClockNativeAdapter`) and a file's own value is camelCase; casing is the casing rules'.

## Two decisions the task's first draft didn't make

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

## The census, 2026-12-10

ahra (holds Structure and nexus), 4 findings, each read:

- `nexus/source/system/Posix.test.ts:17` `linuxPosix: PosixAdapterInterface`, a test's stand-in
  defined at module level. True: `posixLinuxAdapter`.
- `modules/ai/AiClaudeAdapter.ts:129`, `AiCodexAdapter.ts:298`, `AiGrokAdapter.ts:77`, each typed
  `AiProviderAdapterInterface`, so the capability is `AiProvider` and the names leave out `Provider`.
  True by the rule; the repair is a rename of the interface or of the three, which is ahra's call.

`phi/api-phi-health-cohere-zero` and `connected/www-connected-app-cohere-zero` could not be run: their
configs use spellings this cohere no longer reads (`"kind": "thirdParty"`, and a `CohereSettings.json`
not yet renamed `Cohere.jsonc`). A search of their source, submodules included, finds two declarations
the rule would judge, both in phi's `libraries/base`: `DrizzleAdapterBase` (abstract, implements
`OrmAdapterInterface`) and `DurableAdapter` (implements `OrmDurableAdapterInterface`). connected has
no adapter interface.

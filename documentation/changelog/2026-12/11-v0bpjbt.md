A project on Structure or nexus no longer names its sets. When its settings file leaves `extends` out, or it has none,
cohere looks through the `paths` of the project's own `tsconfig.json` for a module only one of our libraries
has: `@structure/source/services/network/NetworkService` exporting the class `NetworkService` gives `cohere:react`,
`cohere:next`, `cohere:tailwind` and `cohere:system-inc/structure`, and otherwise
`@nexus/source/capabilities/Capability` exporting the function `defineCapability` gives `cohere:system-inc/base`. The
sets apply as if written in `extends`, and `--verbose`'s `sets:` line, `--print-configuration`'s `extendsFrom` and `--explain`
name the library and the pattern that reached it. A written `extends`, an empty list included, turns this off, and a
project whose tsconfig reaches neither keeps the house stack. The caches key on which library was recognized and through
which module, never on that module's bytes, and editing the tsconfig paths judges every file again (#v0bpjbt).

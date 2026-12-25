Three more suggestions ask whether the name is in use (#txdrk8r). What is reported is the same, and only what to do
changes.

`nexus/consistency-require-type-suffix` told `MethodKindExternal` to become `MethodExternalKind` where the file or a
global had one already. `nexus/consistency-no-uppercase-initialism` told a kind's `UPS` to become `Ups` where the kind
had an `Ups` already, as a key or as a value. Both now say the name is there and ask for another.

The same rule told a class's `fetchURL` to become `fetchUrl` where the class it extends has a `fetchUrl`, which the
rename would silently override. It now names that class, in this file or another, and so for an interface extended or
implemented.

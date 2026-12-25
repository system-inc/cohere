Three rules no longer suggest a name that is already in use (#e78tkqe). What they report is the same, and only what they
say to do changes.

`nexus/consistency-require-type-suffix` told `const Mood = { Glad: 'Glad' } as const` to become `MoodKind`, paired with
a `MoodKindType`, where the file or a global had one of those already. It now says which one is there.
`nexus/consistency-no-uppercase-initialism` did the same with any name, `IPAddress` beside an `IpAddress` and a method
`fetchURL` beside a `fetchUrl`, and says so too. A type and a value of one name can stand together, so they don't count.

Those two and `nexus/consistency-no-interface-prefix` also see a name that only an inner scope has, where the thing to
rename is used in it. `interface IEntity` is not told `EntityInterface` where `function wrap<EntityInterface>` takes an
`IEntity`, since there the new name would mean the type parameter.

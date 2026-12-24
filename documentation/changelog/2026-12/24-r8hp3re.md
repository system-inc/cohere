`nexus/consistency-require-type-suffix` no longer suggests a name that is already in use (#r8hp3re).
`class MapImplementation` was told `Map` and `type Response` was told `ResponseType`, both names of globals, which a
type of that name hides from the file. The message now says a global has the name, and asks for one that says which map
or response it is. Where your file has the name, it says that instead. What the rule reports hasn't changed.

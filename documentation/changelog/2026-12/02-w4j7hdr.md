The settings file is `Cohere.jsonc`, and a Nexus tier's is `NexusCohere.jsonc`. Each may say why beside what it
sets: line and block comments and trailing commas are read as JSON with comments. `CohereSettings.json` and
`NexusCohereSettings.json` are no longer read, not even as a fallback, and a directory holding the old name
without the new one is refused by name ("CohereSettings.json is no longer read; rename it Cohere.jsonc"),
rather than run on the defaults (#w4j7hdr).

/*
 Generated from cohere's policy/ReplacedWords.json by `go run ./policy/tools/generate`. Do not edit it here:
 edit the file and run that again. While the two differ, a test in Go and one in Swift fail.
 */
enum PolicyReplacedWords {
    /* policy/ReplacedWords.json, byte for byte. */
    static let file = ##"""
        {
            "about": "The words we have replaced, read through internal/text_rules/replaced_words, and in Swift through its port, ReplacedWordVocabulary. An entry is a word, the message a finding carries, which says what we write instead, and its reason. Unlike an abbreviation, which is judged only as a whole camelCase word, a replaced word is read inside any word of a name, so the words built on it count too: `refetch`, `prefetched`, `fetcher` and `fetchable` all hold `fetch`. An entry with `wholeWord` set is read as an abbreviation is, only as a whole word of a name, since its letters sit inside ordinary words: orm is inside `format`, `platform` and `normalize`, so `OrmAdapter`, `userOrm` and `UserOrm.ts` say orm and those never do. An entry with `opensWord` set is read only where it opens a word of a name, whole or as the start of a longer word, since ordinary words end on its letters, as `indoor`, `outdoor` and `backdoor` end on door's; no entry sets it. An entry's `allowedSegments` are proper nouns holding its word, read as Abbreviations.json's allowedSegments are and closing a word too, against the name spelled as one identifier: a name holding one is not read for that entry, so with DoorDash listed under an entry of door, `DoorDashApi` would never say it and `DoorDashboard` still would; no entry lists one. A word of two or more capitals and nothing else is never read, since it spells another system's constant, as `GIT_NO_LAZY_FETCH` and `FETCH_HEAD` are git's, or an initialism. A word here is no entry of Abbreviations.json, so a name is never told two things about one word. An entry's `languages` are the languages whose rule reads it, `TypeScript`, `Go` and `Swift`, at least one and each once, since a word we replaced in one language's code can be an ordinary word in another's: fetch is the platform's function in TypeScript and git's verb in Go. nexus/consistency-no-replaced-word, cohere-go/consistency-no-replaced-word and cohere-swift/consistency-no-replaced-word each read the entries naming their language, and judge a name alike where they read the same one.",
            "replacedWords": [
                {
                    "word": "fetch",
                    "message": "Code asks through Http.request and its typed members; an adapter sends. fetch is the platform's name, said only where we hand a library the function it demands.",
                    "reason": "Kirk's word in a code review (#rdj544w): we moved away from fetch terminology. Nexus's Http capability asks with Http.request and its typed members, and an adapter's member is `send` (#m0k). The platform's own fetch keeps its name wherever it is called, since only a declaration is judged, and wherever a library's or the runtime's type names a key or member `fetch`, which the site declares by type, as `implements ExportedHandler` or `satisfies Fetcher` does. It is read in TypeScript alone, where the platform's fetch is: in Go and Swift fetch is an ordinary verb, as git's is.",
                    "languages": ["TypeScript"]
                },
                {
                    "word": "orm",
                    "message": "Say what it is: a database, its data or its storage, as WorkerDatabase, TableCheck and foundation/database do. We run no object-relational mapper, so the word names nothing of ours.",
                    "reason": "phi_api's ask (#dgpahfj, #7gse3k7): orm left our code on Dec 19, in api ffb304a67, Base bb65b4f43 and Nexus b6df2cf70. Base's foundation/orm and steward/orm became foundation/database and steward/database, a worker's orm block its databases, a module's its data, and OrmSchemaCheck became TableCheck. It is read only as a whole word, since its letters sit inside form, format, normal, platform, transform and performance. Migration history that still says it is the project's to mark, never a path cohere passes. It is read in TypeScript alone, the code it left.",
                    "wholeWord": true,
                    "languages": ["TypeScript"]
                },
                {
                    "word": "orms",
                    "message": "Say what it is: a database, its data or its storage, as WorkerDatabase, TableCheck and foundation/database do. We run no object-relational mapper, so the word names nothing of ours.",
                    "reason": "The plural of orm, an entry of its own as a plural is in Abbreviations.json, since a whole word read alone never holds its plural: `userOrms` and `OrmsTable` would bring the word back. It is read only as a whole word, as orm is, since its letters sit inside forms, platforms and transforms.",
                    "wholeWord": true,
                    "languages": ["TypeScript"]
                },
                {
                    "word": "drizzle",
                    "message": "Data runs through Nexus: its entities, its statement adapters and statement tag, and its migration differ. drizzle is a library we no longer run, its name said only where another system spells it.",
                    "reason": "phi_api's ask (#dgpahfj, #m1c): drizzle-orm and drizzle-kit left api and Base. Raw SQL is written with Nexus's statement tag, the databases run on Nexus's statement adapters, and a migration is generated with Nexus's differ. It is read inside any word, as fetch is, so `drizzled` counts. The package's own name, `drizzle-orm` in an import or a lockfile, is never judged, since only a declaration is, and the legacy ledger name `__drizzle_migrations` is a string value another system reads, which no rule here judges. It is read in TypeScript alone, the code it left.",
                    "languages": ["TypeScript"]
                }
            ]
        }

        """##
}

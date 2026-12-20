/*
 Generated from cohere's policy/NameWords.json by `go run ./policy/tools/generate`. Do not edit it here:
 edit the file and run that again. While the two differ, a test in Go and one in Swift fail.
 */
enum PolicyNameWords {
    /* policy/NameWords.json, byte for byte. */
    static let file = ##"""
        {
            "about": "The words a folder's or a file's name spells out and an identifier need not, beside policy/Abbreviations.json, which every name is judged by. A name on a path is read on every path and every import, and a word in it can be short for a word we spell out while the same letters inside an identifier are someone else's term: `docs` is documentation as a folder or a file name, and the plural of Prettier's doc in the formatter's `expressionDocs`. So these are judged in folder and file names alone, by the TypeScript and Go file-name rules and the folder check in discovery through internal/text_rules/file_name_words, and by the Swift engine compiled in as PolicyNameWords. Each entry has Abbreviations.json's shape and is read by its loader, with the forms judged on the name's words read as one camelCase identifier, so `docs_data.go` reads as `docsData`. A word in Abbreviations.json is judged in every file name already, so it joins here only to judge folders too, whose names are read by this list alone, and then with the same forms, expansions and advice, word for word, so the two readings cannot drift: `vars` (#1ykwdb9), `certs` and `cert` (#k1ngcz8), `temps` and `temp` (#zv6sc9v), `ints` and `int` (#hgf0d5c). allowedSegments are proper nouns whose letters hold a word here, read as Abbreviations.json reads its own, and across a folder and its parent, so google/docs is Google Docs.",
            "abbreviations": [
                {
                    "abbreviation": "docs",
                    "expansions": ["documentation"],
                    "reason": "Kirk's word on #zyq63kk: a folder called docs is documentation. Judged in names on a path only (#zyq63kk, @system_cohere's ruling): as an identifier, the census found 19 of cohere's 39 `docs` names were plurals of the formatter's doc IR and 2 of ahra's were Google Docs. Every form needs a word boundary after it, so `Docstring` never reads as it. `doc` is no entry: Prettier's printer calls its intermediate representation a doc, as cohere's internal/format/doc does, and elsewhere it means a document, so the name is someone else's term rather than this list's.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "segment": {}
                },
                {
                    "abbreviation": "vars",
                    "advice": "Use \"Variables\" for variables, or a name saying it means JavaScript's var keyword.",
                    "reason": "Abbreviations.json's entry, every form and the advice as written there, held here so a folder is judged on it, since a folder's name is read by this list alone (#zyq63kk): Kirk's ask (#1ykwdb9), Loom's wire/vars/ the case he saw. In a file name the shared vocabulary is asked first, so this entry speaks only for folders.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "certs",
                    "expansions": ["certificates"],
                    "reason": "Abbreviations.json's entry, every form as written there, held here so a folder is judged on it, since a folder's name is read by this list alone (#zyq63kk): Kirk's ask names folders (#k1ngcz8). It precedes `cert` as it does there, and in a file name the shared vocabulary is asked first, so this entry speaks only for folders.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "cert",
                    "expansions": ["certificate"],
                    "reason": "Abbreviations.json's entry, every form as written there, held here so a folder is judged on it, since a folder's name is read by this list alone (#zyq63kk): Kirk's ask names folders (#k1ngcz8), api's workers/apple/cert/ the case the census found. Every form needs a word boundary after it, so certificates/ and concert/ pass.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "temps",
                    "expansions": ["temporaries", "temperatures"],
                    "reason": "Abbreviations.json's entry, every form as written there, held here so a folder is judged on it, since a folder's name is read by this list alone (#zyq63kk): Kirk's ask names folders (#zv6sc9v). It precedes `temp` as it does there, and in a file name the shared vocabulary is asked first, so this entry speaks only for folders.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "temp",
                    "expansions": ["temporary", "temperature"],
                    "reason": "Abbreviations.json's entry, every form as written there, held here so a folder is judged on it, since a folder's name is read by this list alone (#zyq63kk): Kirk's ask names folders (#zv6sc9v). A folder named temp/ names both meanings and asks which, as an identifier does. Every form needs a word boundary after it, so templates/ and temporary/ pass.",
                    "whole": { "style": "orDescriptive" },
                    "prefix": { "phase": "late" },
                    "suffix": {},
                    "segment": {}
                },
                {
                    "abbreviation": "ints",
                    "advice": "Use \"Integers\" for integers, or a name saying it means interrupts.",
                    "reason": "Abbreviations.json's entry, every form and the advice as written there, held here so a folder is judged on it, since a folder's name is read by this list alone (#zyq63kk): Kirk's ask names folders (#hgf0d5c). It precedes `int` as it does there, and in a file name the shared vocabulary is asked first, so this entry speaks only for folders.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "suffix": { "advice": "Use \"Integers\" for integers, or a name saying it means interrupts." },
                    "segment": { "style": "advice" }
                },
                {
                    "abbreviation": "int",
                    "advice": "Use \"Integer\" for an integer, or a name saying it means an interrupt.",
                    "reason": "Abbreviations.json's entry, every form and the advice as written there, held here so a folder is judged on it, since a folder's name is read by this list alone (#zyq63kk): Kirk's ask names folders (#hgf0d5c). Every form needs a word boundary after it, so internal/, interfaces/ and intervals/ pass.",
                    "whole": { "style": "advice" },
                    "prefix": { "phase": "late", "style": "advice" },
                    "suffix": { "advice": "Use \"Integer\" for an integer, or a name saying it means an interrupt." },
                    "segment": { "style": "advice" }
                }
            ],
            "allowedSegments": [
                {
                    "segment": "GoogleDocs",
                    "reason": "Google's word processor, a proper noun (#zyq63kk). The `Docs` in it is the product's name, not documentation, and `GoogleDocumentation` names a different thing: GoogleDocsCommandLineInterface.ts, and a folder docs/ inside google/."
                },
                {
                    "segment": "googleDocs",
                    "reason": "`GoogleDocs` as a name's words read it, first word lowercased: GoogleDocsApi.ts is judged as `googleDocsApi`, and google/docs as `googleDocs`."
                },
                {
                    "segment": "BigInt",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "bigInt",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "Int8Array",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "Int16Array",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "Int32Array",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "ParseInt",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "parseInt",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "ToInt32",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                },
                {
                    "segment": "toInt32",
                    "reason": "Abbreviations.json's allowed segment, the platform's whole name, held here so a file or a folder whose name quotes it reads as an identifier does, since a name on a path that the shared vocabulary passes is asked of this list next (#hgf0d5c)."
                }
            ]
        }

        """##
}

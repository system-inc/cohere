import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 consistency-no-shouting past the corpus's cases (`TextRulesConformanceTests` holds those): the masks the shared Go
 package applies, each shown masking and, beside it, the near miss it must leave read; Swift's own notations; the
 strings the rule does not read; and the vocabulary's load and drift checks.
 */
struct ConsistencyNoShoutingTests {
    static func flagged(_ source: String) throws -> [String] {
        try findings(source).map { "\($0.line):\($0.word)" }
    }

    /* Each finding as `line:column:word`, for a case where the column is the claim. */
    static func located(_ source: String) throws -> [String] {
        try findings(source).map { "\($0.line):\($0.column):\($0.word)" }
    }

    /* Each finding's line and column, and the word its span covers in the source. */
    static func findings(_ source: String) throws -> [(line: Int, column: Int, word: String)] {
        let file = ParsedFile(
            url: URL(fileURLWithPath: "/fixture/Subject.swift"),
            targetName: "Fixture",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 0,
        )
        let bytes = Array(source.utf8)
        let starts = TextRulesConformanceTests.lineStarts(bytes)
        return try ConsistencyNoShouting(vocabulary: ShoutingVocabulary.compiledIn()).findings(in: file).map {
            finding in
            let range = TextRulesConformanceTests.byteRange(of: finding, starts: starts)
            let end = range.end ?? range.start
            return (finding.line, finding.column, String(decoding: bytes[range.start..<end], as: UTF8.self))
        }
    }

    @Test func eachShoutedWordIsOneFindingOverTheWord() throws {
        #expect(try Self.flagged("// This is REALLY important, REALLY.\nlet value = 1\n") == ["1:REALLY", "1:REALLY"])
        #expect(try Self.flagged("let value = 1 // NEVER cached\n") == ["1:NEVER"])
        #expect(try Self.flagged("/*\n The pool is\n EMPTY here.\n */\nlet value = 1\n") == ["3:EMPTY"])
        #expect(try Self.flagged("/// Returns NOTHING.\nfunc probe() {}\n") == ["1:NOTHING"])
    }

    /* The shape tests: an allowed word, a digit or an underscore, no vowel, and the named two-letter words. */
    @Test func acronymsAndIdentifiersAreNotShouting() throws {
        #expect(try Self.flagged("// The JSON body arrives over HTTP from the API in USD.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// Reads DATABASE_URL, then H264 and the CPU count.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// Read the README and the CHANGELOG.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// The XKCD comic and the IP range.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// Reachable once the LAN is up.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// It IS done, and US is allowed.\nlet value = 1\n") == ["1:IS"])
        /* A word glued to lowercase is a name, never a shout. */
        #expect(try Self.flagged("// NEVERmind the URLs.\nlet value = 1\n").isEmpty)
    }

    /*
     Words a hyphen or an ampersand joins are read whole first, as nexus reads them (#1z7kbtz): a digit anywhere or a
     one-letter part makes the run an identifier, and a run with neither is read a word at a time. The cases are
     nexus's own for the rule, with the shapes the task named beside them.
     */
    @Test func joinedRunsAreReadWholeAsNexusReadsThem() throws {
        for identifier in ["F-PROMISE-13", "F-RULES", "F-HW", "F-STORY-07", "BEN-UNG-00-001", "X-RAY", "A-TEAM"] {
            #expect(try Self.flagged("// This rests on \(identifier) and nothing else.\nlet value = 1\n").isEmpty)
        }
        #expect(try Self.flagged("// Cancel the AT&T lines, then file the R&D notes.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// The Q&A with P&G ran long.\nlet value = 1\n").isEmpty)

        #expect(try Self.flagged("// That is a LOAD-BEARING wall.\nlet value = 1\n") == ["1:LOAD", "1:BEARING"])
        #expect(try Self.flagged("// This one is MUST-HAVE for launch.\nlet value = 1\n") == ["1:MUST", "1:HAVE"])
        #expect(try Self.flagged("// We WILL-NOT ship it.\nlet value = 1\n") == ["1:WILL", "1:NOT"])
        #expect(try Self.flagged("// That was pure ROCK&ROLL tonight.\nlet value = 1\n") == ["1:ROCK", "1:ROLL"])
        #expect(
            try Self.located("// Per F-PROMISE-13 this is LOAD-BEARING.\nlet value = 1\n")
                == ["1:29:LOAD", "1:34:BEARING"]
        )
        /* A space beside the ampersand leaves no run, so the two-letter word stands alone. */
        #expect(try Self.flagged("// Cancel the AT &T lines.\nlet value = 1\n") == ["1:AT"])
        /* A part holding a lowercase letter ends the run before it. */
        #expect(try Self.flagged("// The F-Promise is NOT kept.\nlet value = 1\n") == ["1:NOT"])
    }

    @Test func codeIsMasked() throws {
        #expect(try Self.flagged("// the `NOT_FOUND` and `KEEP GOING` branches\nlet value = 1\n").isEmpty)
        #expect(
            try Self.flagged("// a \"STOP NOW\" value, then 'ON CONFLICT DO NOTHING' and 'NOOP'\nlet value = 1\n")
                .isEmpty
        )
        #expect(try Self.flagged("// it says \"the caller must\n// NEVER\" call it\nlet value = 1\n").isEmpty)
        /*
         A fence masks all it holds, a stray backtick included. Only the fence mask holds this: the backtick mask alone
         would pair the fence's third backtick with the stray one and read the word after it.
         */
        #expect(try Self.flagged("// ```\n// a ` b STOP\n// ```\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// Run:\n//\n//     MAKE BUILD\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// $ ECHO HELLO\n// git push ORIGIN\nlet value = 1\n").isEmpty)
        #expect(
            try Self.flagged("/**\n * @example\n * PRINT HELLO\n * @returns NOTHING\n */\nlet value = 1\n") == [
                "4:NOTHING"
            ]
        )
    }

    /*
     A block comment is read without its delimiters (#gzwa8xr), as the TypeScript rule reads one (#xfa3q6w). A command
     line's mask is anchored at a line's start, so read with its opening slash a one-line block comment holding a
     command was prose and its capitals shouted (the corpus's sh25). The located rows pin that a shout is still found
     at its exact line and column, in one-line, multi-line, doc and nested forms, now that the delimiters are cut.
     */
    @Test func aBlockCommentIsReadWithoutItsDelimiters() throws {
        #expect(try Self.flagged("/* git commit --amend NEVER */\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("/** git commit --amend NEVER */\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("let value = 1 /* git commit --amend NEVER */\n").isEmpty)
        #expect(try Self.flagged("/*\n * git commit --amend NEVER\n */\nlet value = 1\n").isEmpty)
        /* The opening line is blank once its delimiter is cut, so an indented line straight after it opens a code block. */
        #expect(try Self.flagged("/*\n     MAKE BUILD\n */\nlet value = 1\n").isEmpty)

        #expect(try Self.located("/* this is NEVER ok */\nlet value = 1\n") == ["1:12:NEVER"])
        #expect(try Self.located("/** this is NEVER ok */\nlet value = 1\n") == ["1:13:NEVER"])
        #expect(try Self.located("let value = 1 /* this is NEVER ok */\n") == ["1:26:NEVER"])
        /* Two spaces after the opening are one past the space a comment opens with, not an indented code block. */
        #expect(try Self.located("/*  this is NEVER ok */\nlet value = 1\n") == ["1:13:NEVER"])
        /* Only the outer pair is cut; a nested comment is read as it stands. */
        #expect(try Self.located("/* outer /* inner NEVER */ done */\nlet value = 1\n") == ["1:19:NEVER"])
        #expect(
            try Self.located("/* NEVER on the first line,\n and NOT on the second.\n */\nlet value = 1\n")
                == ["1:4:NEVER", "2:6:NOT"]
        )
        #expect(
            try Self.located("/**\n * Returns NOTHING.\n * git commit --amend NEVER\n */\nfunc probe() {}\n")
                == ["2:12:NOTHING"]
        )
        #expect(
            try Self.located("/** git commit --amend NEVER\n * and ALWAYS check.\n */\nfunc probe() {}\n")
                == ["2:8:ALWAYS"]
        )
    }

    /*
     A line opening with a command word is masked unless it continues a sentence, or opens the comment, and what follows
     the word is not shaped like arguments, the shared Go package's `commandWordReadsAsProse` (#qw4pmc0), with the Go
     package's own rows. Each masked row carries a shout inside the command, which is what would report if the mask let
     go; each read row is prose whose shout a whole-line mask hid (the corpus's sh20, sh21 and sh52).
     */
    static let commandLineCases: [(text: String, flagged: [String])] = [
        ("// Check the tree first\n//\n// git status --short NEVER\n", []),
        ("// Check the tree first:\n// git status NEVER\n", []),
        ("// the tree is read with\n// git status --porcelain NEVER\n", []),
        (
            "// Usage:\n// ahra os skills <username> --render <id>\n// ahra backup list NEVER\n// ahra run THE THING\n",
            [],
        ),
        ("// Read the rows\n//\n// sqlite3 db SELECT * FROM users\n", []),
        ("// read the rows with\n// sqlite3 db SELECT * FROM users\n", []),
        (
            "// Then land it\n//\n// git fetch origin +<sha>:refs/heads/main\n// git push --force-with-lease=main NEVER\n"
                + "// git merge-base --is-ancestor <tip> <sha> ALWAYS\n",
            [],
        ),
        ("// the skills render through\n// ahra os skills <username> NEVER\n", []),
        ("// it uploads with\n// pnpm tsx PhiSocialUpload.ts --dry-run NEVER\n", []),
        ("// the prose goes on\n// $ ahra run, which NEVER waits\n", []),
        ("// the prose goes on\n// s c, which NEVER waits\n", []),
        ("// the prose goes on\n// s   c --no-cache ALWAYS\n", []),
        (
            "/*\n *   Catalog family, read the catalog itself\n *     ahra os skills catalog   every skill and a CHECK\n */\n",
            [],
        ),
        (
            "// The catalog family reads the catalog itself\n//   ahra os skills catalog   every skill and a CHECK\n",
            [],
        ),
        ("/*\n * git status NEVER\n */\n", []),
        ("/**\n * curl -X POST NEVER\n */\n", []),
        ("/* curl -X POST NEVER\n * sends the recording.\n */\n", []),
        ("// curl -X POST NEVER\n", []),
        ("// $ npm ci\n// git and go are stand-ins: it marks HOME\n", []),
        ("// Check the tree first\n//\n// git and go are stand-ins: it marks HOME\n", []),
        ("/*\n * git and go are stand-ins: it marks HOME\n */\n", ["2:HOME"]),
        ("/**\n * curl stood in, on PATH ahead of the real one: it reads its arguments\n */\n", ["2:PATH"]),
        ("/* curl stood in, on PATH ahead of the real one */\n", ["1:PATH"]),
        ("// git and go are stand-ins: it marks HOME\n", ["1:HOME"]),
        ("// curl stood in, on PATH ahead of the real one\n", ["1:PATH"]),
        ("// the test runs\n// git and go are stand-ins: it marks HOME when it runs.\n", ["2:HOME"]),
        ("/*\n * the test runs\n * git and go are stand-ins: it marks HOME\n */\n", ["3:HOME"]),
        ("/* the test runs\n git and go are stand-ins: it marks HOME */\n", ["2:HOME"]),
        ("// a rule that only needs a count calls\n// ahra run, which NEVER waits\n", ["2:NEVER"]),
        ("// the toolchain is pinned, and\n// npm comes from the registry, ALWAYS held to it\n", ["2:ALWAYS"]),
    ]

    @Test(arguments: commandLineCases)
    func aSentenceWrappedOntoACommandWordIsRead(text: String, flagged: [String]) throws {
        #expect(try Self.flagged(text + "let value = 1\n") == flagged)
    }

    /* The near misses beside each mask: what looks like code and is not, which is read. */
    @Test func whatOnlyLooksLikeCodeIsRead() throws {
        /* An indented line straight after prose continues the paragraph. */
        #expect(try Self.flagged("// Run this:\n//     MAKE BUILD\nlet value = 1\n") == ["2:MAKE", "2:BUILD"])
        /* An apostrophe is not a quote, and a quote glued to a letter does not open a phrase. */
        #expect(try Self.flagged("// the users' data is GONE\nlet value = 1\n") == ["1:GONE"])
        #expect(try Self.flagged("// it was x'ONE TWO' here\nlet value = 1\n") == ["1:ONE", "1:TWO"])
        /* A lone backtick or an unclosed fence masks nothing. */
        #expect(try Self.flagged("// a ` then STOP\nlet value = 1\n") == ["1:STOP"])
        #expect(try Self.flagged("// ```\n// STOP\nlet value = 1\n") == ["2:STOP"])
        /* Two comments with a blank line between are two texts, so a backtick in each pairs with nothing. */
        #expect(try Self.flagged("// open ` KEEP\n\n// GOING ` close\nlet value = 1\n") == ["1:KEEP", "3:GOING"])
    }

    /*
     The parentheses and quote masks nexus's rework added (Nexus 81002da, #158ma2r), each after a positive baseline:
     the same capitals bare are reported, so the mask is what quiets them.
     */
    @Test func asidesAndQuotesOfAnyLengthAreMasked() throws {
        #expect(try Self.flagged("// The gas company, PACIFIC GAS today.\nlet value = 1\n") == ["1:PACIFIC", "1:GAS"])
        #expect(try Self.flagged("// The gas company (PACIFIC GAS AND ELECTRIC) today.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// Done (see the (FINAL) draft here.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// 1) We NEVER skip this.\nlet value = 1\n") == ["1:NEVER"])
        #expect(try Self.flagged("// We (NEVER skip\n// this) one.\nlet value = 1\n") == ["1:NEVER"])
        #expect(try Self.flagged("// The sign read \u{201C}DO NOT DISTURB\u{201D} all week.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// The sign read \u{2018}DO NOT disturb\u{2019} all week.\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// The sign read 'DO NOT disturb the WORKERS' all week.\nlet value = 1\n").isEmpty)
        #expect(
            try Self.flagged("// It's the caller's job and you must NEVER skip it'\nlet value = 1\n") == ["1:NEVER"]
        )
        #expect(
            try Self.flagged("// It\u{2019}s the job and you must NEVER skip it\u{2019}\nlet value = 1\n") == [
                "1:NEVER"
            ]
        )
        /* Letters are Unicode's, so a quote glued to an accented letter opens or closes nothing. */
        #expect(try Self.flagged("// The caf\u{E9}'NEVER skip' sign.\nlet value = 1\n") == ["1:NEVER"])
        #expect(try Self.flagged("// The 'NEVER skip'\u{E9} sign.\nlet value = 1\n") == ["1:NEVER"])
        #expect(try Self.flagged("// The ' NEVER skip' sign.\nlet value = 1\n") == ["1:NEVER"])
        #expect(try Self.flagged("// The 'NEVER skip ' sign.\nlet value = 1\n") == ["1:NEVER"])
    }

    /* nexus's `findDefinedAcronyms` tests, and the look-alikes that must define nothing. */
    static let definitionCases: [(text: String, defined: [String])] = [
        ("Retrieval Augmented Generation (RAG) is the method.", ["RAG"]),
        ("The Bureau of Labor Statistics (BLS) and a ground-fault circuit interrupter (GFCI).", ["BLS", "GFCI"]),
        ("the department of energy (DOE)", ["DOE"]),
        ("the input/output (IO) port", ["IO"]),
        ("Large Language Models (LLMs) answer.", ["LLM"]),
        (" * Retrieval Augmented\n * Generation (RAG) here", ["RAG"]),
        ("Retrieval Augmented Search (RAG) is the method.", []),
        ("Generation Augmented Retrieval (RAG) is the method.", []),
        ("Retrieval Fancy Augmented Generation (RAG).", []),
        ("Retrieval Augmented. Generation (RAG) is the method.", []),
        ("Retrieval (R) is the method.", []),
        ("Retrieval Augmented Generation (rag) is the method.", []),
    ]

    @Test(arguments: definitionCases)
    func definitionsAreReadAsNexusReadsThem(text: String, defined: [String]) {
        #expect(ShoutingDefinitions.definedAcronyms(in: Array(text.utf8)) == Set(defined))
    }

    /*
     Each answer of the spelling check is kept. Every letter here but the first can be read from many choices of the
     words, and the first from none, so without the kept answers some 10^16 choices are tried and the test never ends.
     */
    @Test func manySmallWordsBeforeALongAcronymAreReadOnce() {
        let text = String(repeating: "the ", count: 60) + "(X" + String(repeating: "T", count: 30) + ")"
        #expect(ShoutingDefinitions.definedAcronyms(in: Array(text.utf8)).isEmpty)
    }

    /* A defined acronym passes everywhere in its text, the run of `//` lines it is in, and nowhere else. */
    @Test func aDefinedAcronymPassesThroughItsText() throws {
        #expect(try Self.flagged("// RAG cites them.\nlet value = 1\n") == ["1:RAG"])
        #expect(
            try Self.flagged(
                "// RAG answers.\n// Retrieval Augmented Generation (RAG) is the method.\n// RAG cites them.\nlet value = 1\n"
            ).isEmpty
        )
        #expect(try Self.flagged("// Retrieval Augmented Generation (RAG). The RAG's answer.\nlet value = 1\n").isEmpty)
        #expect(
            try Self.flagged("// See `Retrieval Augmented Generation (RAG)`, then RAG.\nlet value = 1\n") == ["1:RAG"]
        )
        #expect(
            try Self.flagged("// Retrieval Augmented Generation (RAG).\n\n// RAG cites them.\nlet value = 1\n") == [
                "3:RAG"
            ]
        )
        #expect(
            try Self.flagged("// Retrieval Augmented Generation (RAG), and NEVER skip it.\nlet value = 1\n") == [
                "1:NEVER"
            ]
        )
    }

    /* Swift's own notations: Xcode's `MARK:` word, and the generated-code marker only where tools look for it. */
    @Test func swiftNotationsAreNotProse() throws {
        #expect(try Self.flagged("// MARK: - Layout\nlet value = 1\n").isEmpty)
        #expect(try Self.flagged("// MARK: the LOUD part\nlet value = 1\n") == ["1:LOUD"])
        #expect(try Self.flagged("// Code generated by probe. DO NOT EDIT.\nlet value = 1\n").isEmpty)
        #expect(
            try Self.flagged("let value = 1\n// Code generated by probe. DO NOT EDIT.\n")
                == ["2:DO", "2:NOT", "2:EDIT"]
        )
        #expect(try Self.flagged("// DO NOT EDIT.\nlet value = 1\n") == ["1:DO", "1:NOT", "1:EDIT"])
    }

    /* Comments only, as in TypeScript and Go: a string's capitals are often a value someone else spells. */
    @Test func stringsAreNotRead() throws {
        #expect(try Self.flagged("let method = \"POST\"\nlet query = \"SELECT NAME FROM ORDERS\"\n").isEmpty)
    }

    /* Each refusal is the Go loader's, so a file one loader refuses the other refuses too. */
    @Test(arguments: [
        #"[]"#,
        #"{"allowed": [], "shoutedTwoLetterWords": {"reason": "r", "words": ["IS"]}}"#,
        #"{"allowed": [{"reason": "r", "tokens": ["API"]}], "shoutedTwoLetterWords": {"reason": "r", "words": ["IS"]}, "extra": 1}"#,
        #"{"allowed": [{"reason": "r", "tokens": ["Api"]}], "shoutedTwoLetterWords": {"reason": "r", "words": ["IS"]}}"#,
        #"{"allowed": [{"reason": "", "tokens": ["API"]}], "shoutedTwoLetterWords": {"reason": "r", "words": ["IS"]}}"#,
        #"{"allowed": [{"reason": "r", "tokens": ["API"]}], "shoutedTwoLetterWords": {"reason": "r", "words": ["ISO"]}}"#,
        #"{"allowed": [{"reason": "r", "tokens": ["API"], "note": "x"}], "shoutedTwoLetterWords": {"reason": "r", "words": ["IS"]}}"#,
    ])
    func aMalformedFileIsRefused(file: String) {
        #expect(throws: (any Error).self) { try ShoutingVocabulary.load(data: Data(file.utf8)) }
    }

    /*
     The compiled-in words are cohere's `policy/Shouting.json`, byte for byte. A word added to the file and not
     regenerated (`go run ./policy/tools/generate`) fails here, so the two languages cannot drift.
     */
    @Test func theCompiledInVocabularyIsPolicysFile() throws {
        let policyFile = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("policy/Shouting.json")
        let onDisk = try Data(contentsOf: policyFile)
        #expect(!onDisk.isEmpty)
        #expect(Data(PolicyShouting.file.utf8) == onDisk, "run go run ./policy/tools/generate")
        let vocabulary = try ShoutingVocabulary.compiledIn()
        #expect(vocabulary.allowed.isSuperset(of: ["QUIC", "WHATWG", "API", "README", "KRW", "LAN"]))
        #expect(vocabulary.allowed.isDisjoint(with: ["SSA", "HTTP", "PATH"]))
        #expect(vocabulary.shoutedTwoLetterWords.contains("IS"))
    }
}

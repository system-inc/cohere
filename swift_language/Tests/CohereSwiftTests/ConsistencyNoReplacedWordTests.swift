import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 Both directions for `consistency-no-replaced-word`: `door` where it opens a word of a declared name or a file's name
 reports, with the entry's message, and a word ending on `door`'s letters, DoorDash's spellings, capitals, an override's
 name, a reference and a word only TypeScript replaced stay quiet. The reading is Go's `replaced_words`, so its
 cases are Go's `TestFindReadsAnOpeningEntryOnlyWhereItOpensAWord`, and the conformance family `replaced-word` holds
 the three engines to one verdict.
 */
struct ConsistencyNoReplacedWordTests {
    static func findings(
        _ source: String,
        path: String = "/project/Sources/App/Subject.swift",
    ) throws -> [FindingRecord] {
        let file = ParsedFile(
            url: URL(fileURLWithPath: path),
            targetName: "App",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 0,
        )
        return ConsistencyNoReplacedWord(vocabulary: try ReplacedWordVocabulary.compiledIn()).findings(in: file)
    }

    static func positions(_ source: String) throws -> [String] {
        try findings(source).map { "\($0.line):\($0.column)" }
    }

    @Test func theWordOpeningADeclaredNameReports() throws {
        let source = """
            struct DoorOpener {
                let doorCount: Int
                func openDoors(frontDoor: String) -> String {
                    let doorway = frontDoor
                    return doorway
                }
            }
            enum Entrance { case backDoorName }
            protocol Doorway {}
            """
        #expect(try Self.positions(source) == ["1:8", "2:9", "3:10", "3:20", "4:13", "8:22", "9:10"])
    }

    @Test func theMessageNamesTheWordAndWhatToWriteInstead() throws {
        let found = try Self.findings("let doorName = 1")
        #expect(found.count == 1)
        #expect(found.first?.rule == "cohere-swift/consistency-no-replaced-word")
        #expect(found.first?.messageId == "replacedWordInName")
        #expect(
            found.first?.message
                == #"Identifier "doorName" says "door", a word we have replaced. Say what it is: what callers call is a capability, as Clock or Http is, and what plugs into one is an adapter, as ClockNativeAdapter is. door is a metaphor we retired."#
        )
    }

    @Test func aWordEndingOnTheLettersStaysQuiet() throws {
        let source = """
            let indoor = 1
            let outdoors = 2
            var backdoor = 3
            struct Apeldoorn { let trapdoor: Int }
            """
        #expect(try Self.findings(source).isEmpty)
    }

    @Test func aBrandsSpellingsAreReadWhole() throws {
        let source = """
            struct DoorDashClient { let doorDashOrders: [String]; let doordashLink: String }
            func financeDoorDashByRestaurant() {}
            let doorDashboard = 1
            """
        #expect(try Self.positions(source) == ["3:5"])
    }

    @Test func capitalsAndOtherSystemsNamesStayQuiet() throws {
        let source = """
            let DOOR_SCAN = "door-scan 1 text"
            let scanCommand = "loom-door-scan"
            class Porch: Base {
                override func openDoor() {}
            }
            func ring() { openDoor(); _ = DoorKit.shared }
            """
        #expect(try Self.findings(source).isEmpty)
    }

    /* fetch, orm and drizzle are TypeScript's replaced words alone, so Swift reads `door` and nothing else. */
    @Test func onlyTheEntriesNamingSwiftAreRead() throws {
        #expect(try Self.findings("func fetchRemote(ormRows: Int, drizzled: Bool) {}").isEmpty)
        let vocabulary = try ReplacedWordVocabulary.compiledIn()
        #expect(vocabulary.entries.map(\.word) == ["door"])
    }

    @Test func aFileNamedOnTheWordReportsAtItsStart() throws {
        let found = try Self.findings("let rings = 1", path: "/project/Sources/App/DoorBell.swift")
        #expect(found.map { "\($0.line):\($0.column)" } == ["1:1"])
        #expect(found.first?.messageId == "replacedWordInFileName")
        #expect(found.first?.message.hasPrefix(#"File name "DoorBell.swift" says "door""#) == true)
        #expect(try Self.findings("", path: "/project/Sources/App/IndoorPlants.swift").isEmpty)
        #expect(try Self.findings("", path: "/project/Sources/App/DoorDashClient.swift").isEmpty)
        #expect(try Self.findings("", path: "/project/Sources/App/DoorTable.generated.swift").isEmpty)
    }

    /* `door` in a comment's prose is reported at the token holding it, through the comment reading the shouting rule reads. */
    @Test func theWordInACommentsProseReports() throws {
        let source = """
            // Opens the door adapter, then tries both doors,
            // front-door first, and a Doorway.
            /* Walks through doorName (the door stays shut). */
            let value = 1
            """
        #expect(try Self.positions(source) == ["1:14", "1:44", "2:10", "2:28", "3:18", "3:32"])
        let found = try Self.findings("// Opens the door.\nlet value = 1")
        #expect(found.first?.messageId == "replacedWordInComment")
        #expect(found.first?.message.hasPrefix(#"The comment's "door" says "door", a word we have replaced."#) == true)
    }

    /* Quoted grammar, code, notation and words only holding the letters stay quiet, and fetch is read in names alone. */
    @Test func quotedGrammarAndOrdinaryWordsInACommentStayQuiet() throws {
        let source = """
            // Runs Loom's `loom-door-scan` and reads "door-scan 1 text" with the 'door' key.
            // Indoor, outdoors, a backdoor, DoorDash's orders, the DoorDashClient, @ahra_doordash and DOOR_SCAN.
            // git commit -m door
            // Fetch the file, then the orm and drizzle docs.
            /*
             ```
             open(door)
             ```
             */
            let value = 1
            """
        #expect(try Self.findings(source).isEmpty)
        /* The generated-code marker is the convention's line, never prose. */
        #expect(try Self.findings("// Code generated by the doorkeeper tool. DO NOT EDIT.\nlet value = 1").isEmpty)
    }

    /*
     The compiled-in words are cohere's `policy/ReplacedWords.json`, byte for byte. A word added to the file and not
     regenerated (`go run ./policy/tools/generate`) fails here, so the engines cannot drift.
     */
    @Test func theCompiledInWordsArePolicysFile() throws {
        let policyFile = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("policy/ReplacedWords.json")
        let onDisk = try Data(contentsOf: policyFile)
        #expect(!onDisk.isEmpty)
        #expect(Data(PolicyReplacedWords.file.utf8) == onDisk, "run go run ./policy/tools/generate")
    }

    /* Each refusal Go's loader makes of an entry's languages, the loader's own, is made here too. */
    @Test func theLoaderRefusesAnEntryNoRuleWouldReadAsMeant() throws {
        for (file, want) in [
            (#"{"replacedWords": [{"word": "door", "message": "Say."}]}"#, "no languages"),
            (#"{"replacedWords": [{"word": "door", "message": "Say.", "languages": ["swift"]}]}"#, "is none of"),
            (#"{"replacedWords": [{"word": "door", "message": "Say.", "languages": ["Go", "Go"]}]}"#, "appears twice"),
            (
                #"{"replacedWords": [{"word": "door", "message": "Say.", "languages": ["Go"], "spelling": "x"}]}"#,
                "unknown field",
            ),
            (#"{"replacedWords": [{"word": "Door", "message": "Say.", "languages": ["Go"]}]}"#, "lowercase letters"),
        ] {
            do {
                _ = try ReplacedWordVocabulary.load(data: Data(file.utf8))
                Issue.record("\(file) loaded, want a refusal saying \(want)")
            }
            catch {
                #expect("\(error)".contains(want), "\(file): \(error)")
            }
        }
    }
}

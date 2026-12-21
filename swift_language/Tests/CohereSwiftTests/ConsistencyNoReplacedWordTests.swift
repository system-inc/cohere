import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 Both directions for `consistency-no-replaced-word`. No entry of `policy/ReplacedWords.json` names Swift, so with the
 compiled-in words door says nothing, in a declared name, a file's name or a comment, since door is an ordinary word of
 ours (#k5aqqjd). The reading itself is held on a fixture vocabulary of one opening entry, door with DoorDash's
 spellings: where it opens a word of a declared name or a file's name it reports, with the entry's message, and a word
 ending on its letters, DoorDash's spellings, capitals, an override's name, a reference and a word only TypeScript
 replaced stay quiet. The reading is Go's `replaced_words`, so its cases are Go's
 `TestFindReadsAnOpeningEntryOnlyWhereItOpensAWord`, and the conformance family `replaced-word` holds the three engines
 to one verdict.
 */
struct ConsistencyNoReplacedWordTests {
    /* One opening entry with allowed segments naming Swift, a shape no entry of the policy file takes. */
    static let openingWords = #"""
        {"replacedWords": [{"word": "door", "message": "Say what it is.", "reason": "r", "opensWord": true,
        "allowedSegments": [{"segment": "DoorDash", "reason": "r"}, {"segment": "doorDash", "reason": "r"},
        {"segment": "doordash", "reason": "r"}], "languages": ["Swift"]}]}
        """#

    static func findings(
        _ source: String,
        path: String = "/project/Sources/App/Subject.swift",
        vocabulary: ReplacedWordVocabulary? = nil,
    ) throws -> [FindingRecord] {
        let file = ParsedFile(
            url: URL(fileURLWithPath: path),
            targetName: "App",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 0,
        )
        let words = try vocabulary ?? ReplacedWordVocabulary.load(data: Data(openingWords.utf8))
        return ConsistencyNoReplacedWord(vocabulary: words).findings(in: file)
    }

    static func positions(_ source: String) throws -> [String] {
        try findings(source).map { "\($0.line):\($0.column)" }
    }

    @Test func doorSaysNothingWithTheCompiledInWords() throws {
        let words = try ReplacedWordVocabulary.compiledIn()
        let source = """
            // Opens the door adapter, then the doors.
            struct DoorOpener {
                /* Walks through doorName. */
                let doorName: String
            }
            protocol Doorway {}
            """
        #expect(try Self.findings(source, vocabulary: words).isEmpty)
        #expect(try Self.findings("", path: "/project/Sources/App/DoorBell.swift", vocabulary: words).isEmpty)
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
            found.first?.message == #"Identifier "doorName" says "door", a word we have replaced. Say what it is."#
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

    /* fetch, orm and drizzle are TypeScript's replaced words alone, so Swift reads no word of the file. */
    @Test func onlyTheEntriesNamingSwiftAreRead() throws {
        let vocabulary = try ReplacedWordVocabulary.compiledIn()
        #expect(try Self.findings("func fetchRemote(ormRows: Int, drizzled: Bool) {}", vocabulary: vocabulary).isEmpty)
        #expect(vocabulary.entries.map(\.word) == [])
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

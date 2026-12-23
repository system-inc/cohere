import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 Which files a type error keeps from the typed rules (`TypeErrorReach`), on parsed sources alone: `Broken.swift` is the
 file with the error, and each case says which others it reaches. Every case is a use the compiler stays silent about, or
 a neighbor that uses nothing broken and must stay judged.
 */
struct TypeErrorReachTests {
    static func file(_ name: String, _ source: String, script: Bool = false) -> ParsedFile {
        var file = ParsedFile(
            url: URL(fileURLWithPath: "/package/Sources/A/\(name).swift"),
            targetName: "A",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 1,
        )
        file.scriptPlatform = script ? .macOS : nil
        return file
    }

    /* The files reached beside `Broken.swift` itself, by name, sorted. */
    static func reached(_ sources: [String: String]) -> [String] {
        let files = sources.sorted { $0.key < $1.key }.map { file($0.key, $0.value) }
        let found = TypeErrorReach.files(broken: ["/package/Sources/A/Broken.swift"], among: files)
        return found.map { URL(fileURLWithPath: $0).deletingPathExtension().lastPathComponent }.sorted()
            .filter { $0 != "Broken" }
    }

    /* One case: what the broken file declares, what the other file holds, and whether it is reached. */
    struct Case: Sendable, CustomTestStringConvertible {
        var testDescription: String
        var broken: String
        var other: String
        var isReached = true
    }

    static let cases = [
        Case(
            testDescription: "a type",
            broken: "struct Shape { let side: Missing }",
            other: "func draw(_ shape: Shape) {}",
        ),
        Case(
            testDescription: "a member, on a value whose type is not spelled",
            broken: "struct Shape { let side: Missing }",
            other: "let width = shapes.map(\\.side)",
        ),
        Case(
            testDescription: "an enum case",
            broken: "enum Mode { case wide(Missing) }",
            other: "let mode = pick(.wide)",
        ),
        Case(
            testDescription: "a member an extension of somebody else's type adds",
            broken: "extension String { func shout() -> Missing { self } }",
            other: "let loud = name.shout()",
        ),
        Case(
            testDescription: "an initializer an extension adds, by the type's name",
            broken: "extension URL { init(_ item: Missing) {} }",
            other: "let place = URL(item)",
        ),
        Case(
            testDescription: "an initializer an extension adds, by the type's sugar",
            broken: "extension Array { init(_ item: Missing) {} }",
            other: "let list = [Int](item)",
        ),
        Case(
            testDescription: "an operator",
            broken: "infix operator <+>\nfunc <+> (left: Int, right: Missing) -> Int { left }",
            other: "let sum = 1 <+> 2",
        ),
        Case(
            testDescription: "a subscript an extension adds, on a type nobody spells",
            broken: "extension Collection { subscript(place: Missing) -> Int { 0 } }",
            other: "let one = values[place]",
        ),
        Case(
            testDescription: "what an extension adds to a string's interpolation",
            broken:
                "extension String.StringInterpolation { mutating func appendInterpolation(_ item: Missing) {} }",
            other: "let words = \"\\(item)\"",
        ),
        Case(
            testDescription: "a conformance given to somebody else's type",
            broken: "extension Array: Drawable where Element == Missing {}",
            other: "protocol Canvas { func add(_ item: any Drawable) }",
        ),
        Case(
            testDescription: "a property wrapper's projection",
            broken: "@propertyWrapper struct Flag {}\n@Flag var isWide: Missing",
            other: "let binding = $isWide",
        ),
        Case(
            testDescription: "a declaration in a branch the build may not compile",
            broken: "#if os(iOS)\nstruct Shape { let side: Missing }\n#endif",
            other: "func draw(_ shape: Shape) {}",
        ),
        Case(
            testDescription: "a name only a macro writes",
            broken: "@AddMock func load() -> Missing {}",
            other: "let data = mockLoad()",
        ),
        Case(
            testDescription: "a file the parser could not read whole",
            broken: "struct Shape { let side: }}}",
            other: "let nothing = 1",
        ),
        Case(
            testDescription: "nothing of the broken file's",
            broken: "struct Shape { let side: Missing }",
            other: "struct Tally { let total: Int }",
            isReached: false,
        ),
        Case(
            testDescription: "a name private to the broken file",
            broken: "private struct Shape { let side: Missing }\nfileprivate let wide = 1",
            other: "struct Shape { let wide: Int }",
            isReached: false,
        ),
        Case(
            testDescription: "a name inside the broken file's own function",
            broken: "func load() { let total: Missing = 1 }",
            other: "let total = 2",
            isReached: false,
        ),
        Case(
            testDescription: "a type of ours the broken file only uses",
            broken: "struct Shape { let tally: Tally; let side: Missing }",
            other: "struct Total { let count: Int }",
            isReached: false,
        ),
        Case(
            testDescription: "a preview, which declares nothing",
            broken: "struct Shape { let side: Missing }\n#Preview { Shape() }",
            other: "struct Total { let count: Int }",
            isReached: false,
        ),
    ]

    @Test(arguments: cases)
    func aFileIsReachedByWhatItUses(_ given: Case) {
        #expect(Self.reached(["Broken": given.broken, "Other": given.other]) == (given.isReached ? ["Other"] : []))
    }

    /* A wrapper of ours on a declaration outside any type is no macro, so a file that uses nothing broken stays judged. */
    @Test func anAttributeOfOursIsNoMacro() {
        let sources = [
            "Broken": "@Flag var isWide: Missing", "Flag": "@propertyWrapper struct Flag { var wrappedValue: Int }",
            "Other": "struct Total { let count: Int }",
        ]
        #expect(Self.reached(sources) == [])
    }

    /* Followed from file to file: Far spells only Middle's name, and Middle spells the broken one's. Beside is on no such way. */
    @Test func theReachIsFollowedThroughEveryFile() {
        let sources = [
            "Broken": "struct Shape { let side: Missing }", "Middle": "func made() -> [Shape] { [] }",
            "Far": "let first = made().first", "Farther": "func show() { print(first) }",
            "Beside": "struct Total { let count: Int }",
        ]
        #expect(Self.reached(sources) == ["Far", "Farther", "Middle"])
    }

    /* A script compiles alone: a broken one reaches nothing, and a broken file of a target reaches no script. */
    @Test func aScriptIsAModuleOfItsOwn() {
        let script = Self.file("Script", "let shape: Shape = 1", script: true)
        let target = Self.file("Target", "struct Shape { let side: Missing }")
        for broken in [script, target] {
            #expect(TypeErrorReach.files(broken: [broken.url.path], among: [script, target]) == [broken.url.path])
        }
    }
}

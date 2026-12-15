import Foundation
import SwiftParser
import SwiftSyntax
import Testing

/*
 Nothing in Sources writes through Foundation's staging or into Foundation's temporary directory (#mhb1zrj). Each
 refuses to work in a sandbox that lets a run write only in its own folder, handed to it as `TMPDIR` (ahra's commit
 verify): `FileManager.createFile(atPath:)`, an `.atomic` write and `write(atomically:)` stage the file in the user's
 `/var/folders/.../T/TemporaryItems`, and `FileManager.default.temporaryDirectory` is that `T` whatever `TMPDIR` says.
 `FileWrite` and `ProcessRunner.processTemporaryDirectory` are the ways in. The check reads tokens, so a comment or a
 string that names one of these, as a rule's documentation does, is not a use.
 */
struct SourcesWriteNoFoundationStagingTests {
    /* One use found: the file, its line, and what it used. */
    struct Use: CustomStringConvertible, Equatable {
        var file: String
        var line: Int
        var what: String

        var description: String { "\(file):\(line): \(what)" }
    }

    /* The one place Foundation's temporary directory is read, as the fallback when `TMPDIR` names none. */
    static let allowedTemporaryDirectoryReader = "CohereSwift/Project/ProcessRunner.swift"

    static let sources = URL(fileURLWithPath: #filePath)
        .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
        .appendingPathComponent("Sources", isDirectory: true)

    /* The words every use holds, so a file holding none is not parsed. */
    static let triggers = [
        "atomic", "createFile", "temporaryDirectory", "NSTemporaryDirectory", "itemReplacementDirectory",
    ]

    /* Every use in the text, the tokens read in order with string literals' contents left out. */
    static func uses(in text: String, file: String) -> [Use] {
        guard triggers.contains(where: { text.contains($0) }) else { return [] }
        let tree = Parser.parse(source: text)
        let converter = SourceLocationConverter(fileName: file, tree: tree)
        let tokens = tree.tokens(viewMode: .sourceAccurate).filter {
            if case .stringSegment = $0.tokenKind { return false }
            return true
        }
        var found: [Use] = []
        for (index, token) in tokens.enumerated() {
            func text(_ offset: Int) -> String {
                let at = index + offset
                return tokens.indices.contains(at) ? tokens[at].text : ""
            }
            let what: String?
            switch token.text {
                case "atomic" where text(-1) == ".":
                    what = ".atomic"
                case "atomically" where text(1) == ":":
                    what = "atomically:"
                case "createFile" where text(1) == "(" && text(2) == "atPath":
                    what = "createFile(atPath:)"
                case "temporaryDirectory" where text(-1) == "." && ["default", "URL"].contains(text(-2)):
                    what = "\(text(-2)).temporaryDirectory"
                case "NSTemporaryDirectory", "itemReplacementDirectory":
                    what = token.text
                default:
                    what = nil
            }
            if let what {
                found.append(Use(file: file, line: token.startLocation(converter: converter).line, what: what))
            }
        }
        return found
    }

    @Test func theCheckFindsEachUseAndSkipsCommentsAndStrings() {
        let text = """
            // FileManager.default.createFile(atPath: path, contents: nil) and .atomic in a comment
            let words = "write(atomically: true) in a string"
            try data.write(to: url, options: .atomic)
            try text.write(to: url, atomically: true, encoding: .utf8)
            FileManager.default.createFile(atPath: path, contents: nil)
            let folder = FileManager.default.temporaryDirectory
            let other = NSTemporaryDirectory()
            """
        let found = Self.uses(in: text, file: "Example.swift").map(\.description)
        #expect(
            found == [
                "Example.swift:3: .atomic", "Example.swift:4: atomically:", "Example.swift:5: createFile(atPath:)",
                "Example.swift:6: default.temporaryDirectory", "Example.swift:7: NSTemporaryDirectory",
            ]
        )
    }

    @Test func sourcesUseNoneOfFoundationsStagingOrTemporaryDirectory() throws {
        let enumerator = FileManager.default.enumerator(at: Self.sources, includingPropertiesForKeys: nil)
        var files: [URL] = []
        /*
         A `.generated.swift` file is string data cohere's Go generator writes from `policy/` (`go run
         ./policy/tools/generate`), never a write, and one of them is 2.7 MB a debug parse spends half a minute on.
         */
        while let next = enumerator?.nextObject() as? URL {
            if next.pathExtension == "swift", !next.lastPathComponent.hasSuffix(".generated.swift") {
                files.append(next)
            }
        }
        #expect(files.count > 100)
        var found: [Use] = []
        for url in files {
            let relative = String(url.path.dropFirst(Self.sources.path.count + 1))
            found += Self.uses(in: try String(contentsOf: url, encoding: .utf8), file: relative)
        }
        let unexpected = found.filter {
            !($0.file == Self.allowedTemporaryDirectoryReader && $0.what == "default.temporaryDirectory")
        }
        #expect(unexpected == [], "write through FileWrite and read ProcessRunner.processTemporaryDirectory")
        #expect(found.filter { $0.file == Self.allowedTemporaryDirectoryReader }.count == 1)
    }
}

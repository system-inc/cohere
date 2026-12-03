import Foundation
import Testing

@testable import CohereSwift

/*
 The settings file a root holds is `Cohere.jsonc`, JSON with comments, and `CohereSettings.json`, its old name, is never
 read (#w4j7hdr): a root holding only the old file is refused in the Go engine's words, and a root holding both reads
 `Cohere.jsonc` and says nothing of the old file, as the Go engine says nothing. Each test here asks only what `load`
 has always answered, so each runs against a tree that still read the old name, and fails there.
 */
struct RuleConfigurationFileTests {
    static let consistencyNoPrint = "cohere-swift/consistency-no-print"

    /* A fresh root holding `files`, by name, removed after `body`. */
    static func withRoot(_ files: [String: String], _ body: (URL) throws -> Void) throws {
        try XcodeTypesPhaseTests.withFolder { folder in
            for (name, text) in files {
                try text.write(to: folder.appendingPathComponent(name), atomically: true, encoding: .utf8)
            }
            try body(folder)
        }
    }

    /* Red under: a reader of plain JSON, which refuses the first comment, and a load that looks for the old name. */
    @Test func aCommentAndATrailingCommaAreRead() throws {
        let settings = """
            // The house rules, with one turned off.
            {
                /* print is how this tool talks. */
                "swift": {
                    "rules": {
                        "cohere-swift/consistency-no-print": "off", // for now
                    },
                },
            }

            """
        try Self.withRoot(["Cohere.jsonc": settings]) { root in
            let configuration = try RuleConfiguration.load(packageRoot: root, explicitPath: nil)
            #expect(configuration.severity(of: Self.consistencyNoPrint) == .off)
            #expect(configuration.note.isEmpty, "\(configuration.note)")
        }
    }

    /* A comment made spaces keeps every line where it was, so the decoder's error still names the line it is on. */
    @Test func anErrorAfterACommentNamesItsOwnLine() throws {
        let settings = "/* one\n two */\n{\n    \"swift\": nope\n}\n"
        try Self.withRoot(["Cohere.jsonc": settings]) { root in
            do {
                _ = try RuleConfiguration.load(packageRoot: root, explicitPath: nil)
                Issue.record("a file that is not JSON was read")
            }
            catch {
                #expect("\(error)".contains("line 4"), "\(error)")
            }
        }
    }

    /* Red under: a load that reads the old name. Without the refusal the run would go on under the defaults. */
    @Test func aLoneOldSettingsFileIsRefusedByName() throws {
        let old = #"{"swift":{"rules":{"cohere-swift/consistency-no-print":"off"}}}"#
        try Self.withRoot(["CohereSettings.json": old]) { root in
            let retired = root.appendingPathComponent("CohereSettings.json").path
            do {
                let configuration = try RuleConfiguration.load(packageRoot: root, explicitPath: nil)
                Issue.record("a root holding only CohereSettings.json ran, with note \"\(configuration.note)\"")
            }
            catch {
                #expect(
                    "\(error)" == "\(retired): CohereSettings.json is no longer read; rename it Cohere.jsonc"
                )
            }
        }
    }

    /* Red under: a load that reads the old name, which turns the rule off here, or one that refuses or notes it. */
    @Test func withBothTheNewOneIsReadAndTheOldOneIsNot() throws {
        try Self.withRoot([
            "Cohere.jsonc": #"{"swift":{"rules":{"cohere-swift/consistency-no-print":"warning"}}}"#,
            "CohereSettings.json": #"{"swift":{"rules":{"cohere-swift/consistency-no-print":"off"}}}"#,
        ]) { root in
            let configuration = try RuleConfiguration.load(packageRoot: root, explicitPath: nil)
            #expect(configuration.severity(of: Self.consistencyNoPrint) == .warning)
            #expect(configuration.note.isEmpty, "\(configuration.note)")
        }
    }

    /* A file named by flag is read wherever it sits and whatever lies beside the root. */
    @Test func aFileNamedByFlagIsReadWhateverLiesBesideTheRoot() throws {
        try Self.withRoot([
            "Elsewhere.jsonc": #"{"swift":{"rules":{"cohere-swift/consistency-no-print":"warning",}}}"#,
            "CohereSettings.json": "{}",
        ]) { root in
            let configuration = try RuleConfiguration.load(
                packageRoot: root,
                explicitPath: root.appendingPathComponent("Elsewhere.jsonc"),
            )
            #expect(configuration.severity(of: Self.consistencyNoPrint) == .warning)
            #expect(configuration.note.isEmpty, "\(configuration.note)")
        }
    }

    @Test func aRootWithNeitherRunsEveryRuleAndSaysWhereTheFileGoes() throws {
        try Self.withRoot([:]) { root in
            let configuration = try RuleConfiguration.load(packageRoot: root, explicitPath: nil)
            #expect(configuration.severity(of: Self.consistencyNoPrint) == .error)
            #expect(
                configuration.note.hasPrefix("config: no Cohere.jsonc beside Package.swift"),
                "\(configuration.note)",
            )
        }
    }
}

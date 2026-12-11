import Foundation
import Testing

@testable import CohereSwift

/*
 The settings the driver hands over: the JSON it read (`--settings-json`) is what runs, every refusal names the file it
 was read from (`--settings-source`), and a root without settings is told where the first name it may have
 (`--settings-candidate`) would go. The driver finds and parses the settings file, so nothing here asks which file a
 root holds or how one is written.
 */
struct RuleConfigurationFileTests {
    static let consistencyNoPrint = "cohere-swift/consistency-no-print"
    static let forceUnwrapping = "cohere-swift/force-unwrapping"

    /* A fresh folder holding `files`, by name, removed after `body`. */
    static func withFolder(_ files: [String: String], _ body: (URL) async throws -> Void) async throws {
        let folder = FileManager.default.temporaryDirectory.appendingPathComponent(
            "cohere-swift-settings-\(UUID().uuidString)",
            isDirectory: true,
        )
        .resolvingSymlinksInPath()
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        defer {
            do {
                try FileManager.default.removeItem(at: folder)
            }
            catch {
                /*
                 Ignored on purpose: a leftover fixture in the temporary directory costs nothing, and failing
                 a test that already answered would hide its answer.
                 */
            }
        }
        for (name, text) in files {
            try text.write(to: folder.appendingPathComponent(name), atomically: true, encoding: .utf8)
        }
        try await body(folder)
    }

    /* Red under: a run that reads no handed settings, which lists every rule at error. */
    @Test func aRunHandedARuleTurnedOffReportsItOff() async throws {
        let settings = #"{"swift":{"rules":{"cohere-swift/consistency-no-print":"off"}}}"#
        try await Self.withFolder(["Settings.json": settings]) { folder in
            let options = try CommandOptions.parse(
                [
                    "--contract", "\(ProgramVersion.contract)", "--rules",
                    "--settings-source", folder.appendingPathComponent("Cohere.ts").path,
                    "--settings-json", folder.appendingPathComponent("Settings.json").path,
                ],
                workingDirectory: folder,
            )
            var stream = Data()
            _ = try await Pipeline(
                options: options,
                writer: ContractWriter { stream.append($0) },
                workingDirectory: folder,
            )
            .run()
            var severities: [String: String] = [:]
            for line in stream.split(separator: UInt8(ascii: "\n")) {
                let record = try JSONSerialization.jsonObject(with: Data(line)) as? [String: Any]
                if record?["kind"] as? String == "rule", let name = record?["name"] as? String {
                    severities[name] = record?["severity"] as? String
                }
            }
            #expect(severities[Self.consistencyNoPrint] == "off")
            #expect(severities[Self.forceUnwrapping] == "error", "the control: a rule the settings leave out")
        }
    }

    /* The JSON is read wherever it sits, and the source never is. Red under: a load that reads the source. */
    @Test func theJsonIsReadAndTheSourceIsNot() async throws {
        try await Self.withFolder([
            "Cohere.ts": "export default { swift: { rules: {} } }\n",
            "Settings.json": #"{"swift":{"rules":{"cohere-swift/consistency-no-print":["warning"]}}}"#,
        ]) { folder in
            let configuration = try RuleConfiguration.load(
                source: folder.appendingPathComponent("Cohere.ts"),
                json: folder.appendingPathComponent("Settings.json"),
                candidates: [],
            )
            #expect(configuration.severity(of: Self.consistencyNoPrint) == .warning)
            #expect(configuration.note.isEmpty, "\(configuration.note)")
        }
    }

    /* Red under: a note that names a fixed file rather than the first candidate the driver handed over. */
    @Test func withNoSettingsTheNoteNamesTheFirstCandidate() async throws {
        try await Self.withFolder([:]) { folder in
            let first = folder.appendingPathComponent("Cohere.ts")
            let configuration = try RuleConfiguration.load(
                source: nil,
                json: nil,
                candidates: [first, folder.appendingPathComponent("Cohere.jsonc")],
            )
            #expect(configuration.severity(of: Self.consistencyNoPrint) == .error)
            #expect(
                configuration.note
                    == "config: no Cohere.ts beside Package.swift, so every house rule ran at error, "
                    + "put one at \(first.path) to change that"
            )
        }
    }

    /* A run handed neither settings nor a place for them still says every rule ran at error. */
    @Test func withNoCandidateTheNoteSaysNoSettingsWereHanded() throws {
        let configuration = try RuleConfiguration.load(source: nil, json: nil, candidates: [])
        #expect(configuration.severity(of: Self.consistencyNoPrint) == .error)
        #expect(
            configuration.note == "config: no settings were handed to cohere-swift, so every house rule ran at error"
        )
    }

    /* Red under: a refusal that names the JSON the driver wrote, a file the reader never made. */
    @Test func anUnknownKeyInTheSwiftBlockIsRefusedNamingTheSource() async throws {
        try await Self.withFolder(["Settings.json": #"{"swift":{"rules":{},"severity":"warning"}}"#]) { folder in
            let source = folder.appendingPathComponent("Cohere.ts")
            do {
                let configuration = try RuleConfiguration.load(
                    source: source,
                    json: folder.appendingPathComponent("Settings.json"),
                    candidates: [source],
                )
                Issue.record("an unknown key was read, with note \"\(configuration.note)\"")
            }
            catch let failure as RuleConfiguration.ReadFailure {
                #expect(
                    "\(failure)"
                        == "reading \(source.path): the swift block's \"severity\" is not read by cohere-swift, "
                        + "whose block holds only rules; remove it"
                )
            }
        }
    }

    /* Settings handed over in a file that is not there are refused by the source's name, never run on the defaults. */
    @Test func aJsonFileThatIsNotThereIsRefused() async throws {
        try await Self.withFolder([:]) { folder in
            let source = folder.appendingPathComponent("Cohere.ts")
            #expect(throws: RuleConfiguration.ReadFailure.self) {
                try RuleConfiguration.load(
                    source: source,
                    json: folder.appendingPathComponent("Missing.json"),
                    candidates: [],
                )
            }
        }
    }
}

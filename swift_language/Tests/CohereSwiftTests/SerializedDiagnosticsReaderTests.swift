import Foundation
import Testing

@testable import CohereSwift

/*
 The reader against a real `.dia` the toolchain's own compiler writes, so the declared libclang layouts
 are proven against the library rather than against each other. Both directions: a file with a warning
 and an error must come back with both, and a clean file must come back empty, or the reader could be
 returning nothing for every file and pass.
 */
struct SerializedDiagnosticsReaderTests {
    /* The record the frontend wrote for this source, in a fresh folder of its own, which the test removes. */
    static func serializedDiagnostics(for source: String) throws -> URL {
        let directory = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-dia-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let file = directory.appendingPathComponent("Subject.swift")
        try source.write(to: file, atomically: true, encoding: .utf8)
        let record = directory.appendingPathComponent("Subject.dia")
        /*
         The frontend rather than the `swiftc` driver: measured, the driver accepts `-serialize-diagnostics-path`
         with `-typecheck` and writes nothing, which would make every test here fail on a missing file instead
         of on the reader.
         */
        let sdk = try ProcessRunner().run("xcrun", ["--show-sdk-path"], in: directory)
        let sdkPath = String(decoding: sdk.standardOutput, as: UTF8.self).trimmingCharacters(
            in: .whitespacesAndNewlines
        )
        _ = try ProcessRunner().run(
            "xcrun",
            [
                "swift-frontend", "-typecheck", "-primary-file", file.path, "-swift-version", "6", "-sdk", sdkPath,
                "-serialize-diagnostics-path", record.path,
            ],
            in: directory,
        )
        let written = FileManager.default.fileExists(atPath: record.path)
        if !written {
            /* The test never learns the folder's path when this throws, so it goes here. */
            TemporaryFolder.remove(directory)
        }
        try #require(written, "the compiler wrote no serialized diagnostics, so this test would check nothing")
        return record
    }

    static func reader() throws -> SerializedDiagnosticsReader {
        try SerializedDiagnosticsReader(libraryPath: SerializedDiagnosticsReader.toolchainLibraryPath())
    }

    /*
     Line 3 drops a function's result, which Swift 6.3 and 6.4 both warn of in a group: `no-usage` as 6.3 spells it,
     `NoUsage` as 6.4 does. A variable never mutated is in a group on 6.4 alone.
     */
    static let warningSource = "func measured() -> Int { 3 }\nfunc subject() {\n    measured()\n}\n"

    @Test func aWarningCarriesItsGroupAndPosition() throws {
        let record = try Self.serializedDiagnostics(for: Self.warningSource)
        defer { TemporaryFolder.remove(record.deletingLastPathComponent()) }
        let diagnostics = try Self.reader().read(record).filter { $0.severity != nil }
        #expect(diagnostics.count == 1)
        #expect(diagnostics.first?.severity == .warning)
        #expect(diagnostics.first.map { TypesOracle.pascalCase($0.group) } == "NoUsage")
        #expect(diagnostics.first?.line == 3)
        #expect(diagnostics.first?.column == 5)
        #expect(diagnostics.first?.file.hasSuffix("Subject.swift") == true)
    }

    @Test func anErrorIsAnError() throws {
        let record = try Self.serializedDiagnostics(for: "let broken: Int = \"nope\"\n")
        defer { TemporaryFolder.remove(record.deletingLastPathComponent()) }
        let diagnostics = try Self.reader().read(record).filter { $0.severity != nil }
        #expect(diagnostics.map(\.severity) == [.error])
        #expect(diagnostics.first?.message.contains("cannot convert") == true)
    }

    @Test func aCleanFileIsEmpty() throws {
        let record = try Self.serializedDiagnostics(for: "let fine = 1\n")
        defer { TemporaryFolder.remove(record.deletingLastPathComponent()) }
        #expect(try !Self.reader().read(record).contains { $0.severity != nil })
    }

    /* A caller's `xcrun --find swift` answer is taken only when it names an executable file; anything else and cohere-swift asks. */
    @Test func aGivenSwiftIsTakenOnlyWhenItIsAnExecutable() throws {
        let variable = SerializedDiagnosticsReader.swiftExecutableVariable
        let asked = try ProcessRunner().run("xcrun", ["--find", "swift"], in: URL(fileURLWithPath: "/"))
        let printed = String(decoding: asked.standardOutput, as: UTF8.self)
        #expect(
            SerializedDiagnosticsReader.swiftExecutableGiven([variable: printed])
                == printed.trimmingCharacters(in: .whitespacesAndNewlines)
        )
        #expect(SerializedDiagnosticsReader.swiftExecutableGiven([:]) == nil)
        #expect(SerializedDiagnosticsReader.swiftExecutableGiven([variable: ""]) == nil)
        #expect(SerializedDiagnosticsReader.swiftExecutableGiven([variable: "swift"]) == nil)
        #expect(SerializedDiagnosticsReader.swiftExecutableGiven([variable: "/nowhere/bin/swift"]) == nil)
    }

    @Test func notesAreNotFindings() {
        #expect(SerializedDiagnosticsReader.severity(1) == nil)
        #expect(SerializedDiagnosticsReader.severity(2) == .warning)
        #expect(SerializedDiagnosticsReader.severity(3) == .error)
        #expect(SerializedDiagnosticsReader.severity(4) == .error)
    }
}

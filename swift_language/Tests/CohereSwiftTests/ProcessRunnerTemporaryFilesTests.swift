import Foundation
import Testing

@testable import CohereSwift

/*
 Where a run's files for a moment go, and how they are made (#mhb1zrj). A sandbox that lets a run write only in its
 own folder, handed to it as `TMPDIR`, refuses Foundation's temporary directory, which ignores `TMPDIR`, and refuses
 `FileManager.createFile` and every atomic write even inside its own folder, since Foundation stages those in the
 user's `/var/folders/.../T/TemporaryItems`. These tests run outside any sandbox, so they hold the rules that keep a
 run inside one working: the folder is `TMPDIR` when it names one, and an output file is written in place.
 */
struct ProcessRunnerTemporaryFilesTests {
    @Test func theTemporaryFolderIsTheOneTMPDIRNames() {
        let named = ProcessRunner.temporaryDirectory(environment: ["TMPDIR": "/private/tmp/cohere-swift-named"])
        #expect(named.path == "/private/tmp/cohere-swift-named")
    }

    @Test func withoutTMPDIRTheTemporaryFolderIsFoundations() {
        let foundations = FileManager.default.temporaryDirectory.path
        #expect(ProcessRunner.temporaryDirectory(environment: [:]).path == foundations)
        #expect(ProcessRunner.temporaryDirectory(environment: ["TMPDIR": ""]).path == foundations)
    }

    @Test func anEmptyFileIsWrittenInPlaceOverAnyFileThere() throws {
        let folder = TemporaryFolder.base.appendingPathComponent("cohere-swift-empty-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        defer { TemporaryFolder.remove(folder) }
        let file = folder.appendingPathComponent("output")
        try Data("left over".utf8).write(to: file)
        try ProcessRunner.createEmptyFile(file)
        #expect(try Data(contentsOf: file).isEmpty)
        let entries = try FileManager.default.contentsOfDirectory(atPath: folder.path)
        #expect(entries == ["output"])
    }

    @Test func aRunReadsItsOutputThroughTheHandedFolderAndLeavesNothingThere() throws {
        let folder = TemporaryFolder.base.appendingPathComponent("cohere-swift-handed-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        defer { TemporaryFolder.remove(folder) }
        let result = try ProcessRunner(temporaryDirectory: folder)
            .run("sh", ["-c", "echo said; echo complained >&2"], in: folder)
        #expect(result.succeeded)
        #expect(String(decoding: result.standardOutput, as: UTF8.self) == "said\n")
        #expect(result.standardError == "complained\n")
        let leftOver = try FileManager.default.contentsOfDirectory(atPath: folder.path)
        #expect(leftOver == [])
    }
}

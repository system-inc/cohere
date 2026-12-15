import Foundation
import Testing

@testable import CohereSwift

/*
 Where a run's files for a moment go (#mhb1zrj). A sandbox that lets a run write only in its own folder, handed to it
 as `TMPDIR`, refuses Foundation's temporary directory, which ignores `TMPDIR` on macOS, so the folder is `TMPDIR` when
 it names one. How each file is made, without Foundation's staging, is `FileWriteTests`'.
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

import Foundation
import Testing

@testable import CohereSwift

/*
 A file somebody saves while the fix phase works on it keeps what they saved (#8x4e32d). The phase reads every file
 before it fixes the first and writes each at the end, so a save made meanwhile was written over, and nothing said so.
 Serialized, as the pipeline's other runs are.
 */
@Suite(.serialized)
struct SavedDuringFixTests {
    static let original = "fileprivate  let limit = 3\n"
    static let fixed = "private let limit = 3\n"
    static let saved = "fileprivate  let limit = 3\n// mine\n"

    /* A folder holding one file of this text, removed by the caller's `defer`, and the file. */
    static func file(_ text: String) throws -> (folder: URL, file: URL) {
        let folder = try FileWriteTests.folder("saved")
        let file = folder.appendingPathComponent("Limit.swift")
        try Data(text.utf8).write(to: file)
        return (folder, file)
    }

    static func names(in folder: URL) throws -> [String] {
        try FileManager.default.contentsOfDirectory(atPath: folder.path)
    }

    @Test func aFileThatHoldsOtherTextIsNotWritten() throws {
        let (folder, file) = try Self.file(Self.saved)
        defer { TemporaryFolder.remove(folder) }
        #expect(throws: SourceWrite.ChangedFile(realPath: file.path)) {
            try SourceWrite.write(Self.fixed, over: Self.original, toRealPath: file.path)
        }
        #expect(try Data(contentsOf: file) == Data(Self.saved.utf8))
        #expect(try Self.names(in: folder) == ["Limit.swift"], "no temporary file is left beside it")
    }

    /* Two Swift strings are equal when only the composition of a letter differs, and a save that changes it is a save. */
    @Test func aSaveThatOnlyRecomposesALetterIsKept() throws {
        let (composed, decomposed) = ("// caf\u{E9}\n", "// cafe\u{301}\n")
        let (folder, file) = try Self.file(decomposed)
        defer { TemporaryFolder.remove(folder) }
        #expect(composed == decomposed, "the premise: Swift calls the two equal")
        #expect(throws: SourceWrite.ChangedFile.self) {
            try SourceWrite.write("//\n", over: composed, toRealPath: file.path)
        }
        #expect(try Data(contentsOf: file) == Data(decomposed.utf8))
    }

    @Test func aFileRemovedMeanwhileStaysRemoved() throws {
        let (folder, file) = try Self.file(Self.original)
        defer { TemporaryFolder.remove(folder) }
        try FileManager.default.removeItem(at: file)
        #expect(throws: SourceWrite.ChangedFile.self) {
            try SourceWrite.write(Self.fixed, over: Self.original, toRealPath: file.path)
        }
        #expect(try Self.names(in: folder) == [])
    }

    /* The second of two runs over one package finds the first's write where it was about to make its own: done. */
    @Test func aFileAnotherRunWroteTheSameIsDone() throws {
        let (folder, file) = try Self.file(Self.fixed)
        defer { TemporaryFolder.remove(folder) }
        try SourceWrite.write(Self.fixed, over: Self.original, toRealPath: file.path)
        #expect(try Data(contentsOf: file) == Data(Self.fixed.utf8))
        #expect(try Self.names(in: folder) == ["Limit.swift"])
    }

    /*
     The whole run. A linked file outside the root is never written, and the phase reports it as it reaches it, so the
     test saves the next file on that record: after every file was read and fixed, and before this one is written. The
     save is kept, the file is named by an error, which is what fails a run, nothing of the run's is counted in it, lint
     reads the text it holds now, and the file after it is fixed all the same. The run's exit is not asked here, since the
     linked file alone makes it 1.
     */
    @Test func aFileSavedDuringTheRunIsLeftAsSavedAndNamed() async throws {
        let outside = try LinkedFileWriteTests.outside(["Outside.swift": Self.original])
        defer { TemporaryFolder.remove(outside) }
        let package = try LintVerdictCacheTests.Package(files: [
            "Sources/Control/Middle.swift": Self.original,
            "Sources/Control/Zenith.swift": "fileprivate  let zenith = 3\n",
        ])
        defer { TemporaryFolder.remove(package.root) }
        try LinkedFileWriteTests.link(
            "Sources/Control/Above.swift",
            in: package.root,
            to: outside.appendingPathComponent("Outside.swift").path,
        )
        let middle = package.root.appendingPathComponent("Sources/Control/Middle.swift")
        var saves = 0
        let run = try await package.run(["--fix", "--lint"]) { record in
            guard record["kind"] as? String == "finding", record["source"] as? String == "format",
                (record["file"] as? String ?? "").hasSuffix("Above.swift")
            else { return }
            saves += 1
            do {
                try Data(Self.saved.utf8).write(to: middle)
            }
            catch {
                Issue.record("the save the test stands on failed: \(error)")
            }
        }

        #expect(saves == 1, "the premise: the save landed between the read and the write")
        #expect(try String(contentsOf: middle, encoding: .utf8) == Self.saved)
        #expect(LinkedFileWriteTests.changedFiles(run) == ["Sources/Control/Zenith.swift"])
        #expect(
            LinkedFileWriteTests.fixRecord(run)?["fixesApplied"] as? Int == 1,
            "only the fix that landed is counted",
        )
        #expect(LinkedFileWriteTests.fixRecord(run)?["filesReformatted"] as? Int == 1)
        let left = run.records.filter { $0["messageId"] as? String == "left-as-saved" }
        #expect(
            left.map { CheckFixture.relative($0["file"] as? String ?? "", to: run.root) }
                == ["Sources/Control/Middle.swift"]
        )
        #expect(
            run.findings(of: PrivateOverFileprivate().name).contains {
                $0.contains("Sources/Control/Middle.swift:1:1")
            },
            "lint reads the text the file holds, whose fix did not land",
        )
        #expect(left.map { $0["severity"] as? String } == ["error"])
    }

    /*
     A file the run fixed that no longer reads as text when it is parsed again leaves the run as a file nothing checked,
     where the contract places such a file, and lint says nothing of the text it no longer holds. The linked file outside
     the root comes after it, so its record is written between the write and the reading back. The file before both is
     fixed and read back, and lint finds nothing in it. Red with the unread file dropped in silence: no record names it,
     and lint reports the `fileprivate` the run had fixed.
     */
    @Test func aFileThatCannotBeReadBackIsNamedAndNotLinted() async throws {
        let outside = try LinkedFileWriteTests.outside(["Outside.swift": Self.original])
        defer { TemporaryFolder.remove(outside) }
        let package = try LintVerdictCacheTests.Package(files: [
            "Sources/Control/First.swift": "fileprivate  let first = 3\n",
            "Sources/Control/Middle.swift": Self.original,
        ])
        defer { TemporaryFolder.remove(package.root) }
        try LinkedFileWriteTests.link(
            "Sources/Control/Zenith.swift",
            in: package.root,
            to: outside.appendingPathComponent("Outside.swift").path,
        )
        let middle = package.root.appendingPathComponent("Sources/Control/Middle.swift")
        var written: [String] = []
        let run = try await package.run(["--fix", "--lint"]) { record in
            guard record["kind"] as? String == "finding", record["source"] as? String == "format",
                (record["file"] as? String ?? "").hasSuffix("Zenith.swift")
            else { return }
            do {
                written.append(try String(contentsOf: middle, encoding: .utf8))
                try (Data("// caf".utf8) + Data([0xE9, 0x0A])).write(to: middle)
            }
            catch {
                Issue.record("the save the test stands on failed: \(error)")
            }
        }

        #expect(written == [Self.fixed], "the premise: the bytes landed between the write and the reading back")
        let unreadable = run.records.filter { $0["kind"] as? String == "unreadable" }
        #expect(
            unreadable.map { CheckFixture.relative($0["file"] as? String ?? "", to: run.root) }
                == ["Sources/Control/Middle.swift"]
        )
        let kinds = run.records.compactMap { $0["kind"] as? String }
        let place = try #require(kinds.firstIndex(of: "unreadable"))
        #expect(kinds.firstIndex(of: "project").map { $0 < place } == true)
        #expect(kinds.firstIndex(of: "phase").map { place < $0 } == true, "the driver refuses one after a phase")
        let found = run.findings(of: PrivateOverFileprivate().name)
        #expect(!found.contains { $0.contains("Middle.swift") }, "lint judged text the file no longer holds: \(found)")
        #expect(!found.contains { $0.contains("First.swift") }, "the file read back holds its fix: \(found)")
        #expect(LinkedFileWriteTests.summary(run)?["complete"] as? Bool == false)
    }
}

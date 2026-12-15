import Foundation
import Testing

/*
 The guard on the suite's temporary folders: what the fixture helpers make, `TemporaryFolder.remove` takes away
 whole, read-only parts included, and a link inside is removed without its destination being touched. Each test
 names the folders it made, so tests running beside it in the same temporary folder cannot blur the answer.
 */
struct TemporaryFolderTests {
    /* A read-only checkout as a scratch can hold one: every folder and file without write permission, a link out. */
    @Test func aReadOnlyCheckoutIsRemovedWholeAndItsLinkIsNotFollowed() throws {
        let outside = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-guard-outside-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: outside, withIntermediateDirectories: true)
        defer { TemporaryFolder.remove(outside) }
        let kept = outside.appendingPathComponent("kept")
        try "kept\n".write(to: kept, atomically: true, encoding: .utf8)
        try FileManager.default.setAttributes([.posixPermissions: 0o444], ofItemAtPath: kept.path)

        let folder = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-guard-\(UUID().uuidString)",
            isDirectory: true,
        )
        let objects = folder.appendingPathComponent("checkouts/swift-example/.git/objects/pack", isDirectory: true)
        try FileManager.default.createDirectory(at: objects, withIntermediateDirectories: true)
        try "pack\n".write(to: objects.appendingPathComponent("pack-1.pack"), atomically: true, encoding: .utf8)
        try FileManager.default.createSymbolicLink(
            atPath: folder.appendingPathComponent("checkouts/swift-example/link").path,
            withDestinationPath: kept.path,
        )
        let walk = FileManager.default.enumerator(atPath: folder.path)?.allObjects as? [String] ?? []
        /* Deepest first, so a folder loses its write permission only after everything in it has. */
        for relative in walk.sorted(by: >) + [""] {
            let path = folder.appendingPathComponent(relative).path
            let type = try FileManager.default.attributesOfItem(atPath: path)[.type] as? FileAttributeType
            guard type != .typeSymbolicLink else { continue }
            try FileManager.default.setAttributes(
                [.posixPermissions: type == .typeDirectory ? 0o555 : 0o444],
                ofItemAtPath: path,
            )
        }
        #expect(throws: (any Error).self, "the control: a plain removal stops at the read-only checkout") {
            try FileManager.default.removeItem(at: folder)
        }

        TemporaryFolder.remove(folder)

        #expect(!FileManager.default.fileExists(atPath: folder.path), "the read-only checkout was left behind")
        #expect(try String(contentsOf: kept, encoding: .utf8) == "kept\n")
        let permissions = try FileManager.default.attributesOfItem(atPath: kept.path)[.posixPermissions] as? NSNumber
        #expect(permissions?.intValue == 0o444, "the link's destination was made writable through it")
    }

    /* The helpers that make the suite's fixtures, a read-only installed set among them: each folder goes whole. */
    @Test func theFixtureHelpersFoldersAreRemoved() throws {
        let makers: [() throws -> URL] = [
            { try CheckFixture.package(plants: [CheckFixture.cPlant]) },
            { try InstalledResolvedSetTests.installedSet() },
            { try IgnoreRulesTests.Fixture(files: ["Kept.swift": ""]).base },
            { try RunInputsTests.Project().base },
            { try FormatVerdictCacheTests.scratch() },
            { try CompileCommandsTests.explicitBuild().directory },
        ]
        for make in makers {
            let folder = try make()
            defer { TemporaryFolder.remove(folder) }
            #expect(FileManager.default.fileExists(atPath: folder.path), "the control: \(folder.path) was made")
            TemporaryFolder.remove(folder)
            #expect(!FileManager.default.fileExists(atPath: folder.path), "\(folder.path) was left behind")
        }
    }
}

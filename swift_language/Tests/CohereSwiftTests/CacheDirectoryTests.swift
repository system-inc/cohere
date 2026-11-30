import Foundation
import Testing

@testable import CohereSwift

/*
 cohere-swift's cache directory ignores itself (#6vhp0vd): the call that creates `.cache/cohere` writes its ignore file,
 the same bytes the front door's `cache_directory` writes, and a directory that was there already, as an older cohere
 made it, is left without one.
 */
struct CacheDirectoryTests {
    static func temporaryRoot() throws -> URL {
        let root = FileManager.default.temporaryDirectory.appendingPathComponent(
            "cohere-swift-cache-directory-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: root, withIntermediateDirectories: true)
        return root
    }

    static func remove(_ root: URL) {
        do {
            try FileManager.default.removeItem(at: root)
        }
        catch {
            /* Left in the temporary directory, which the system clears; the test's answer stands either way. */
        }
    }

    @Test func theCallThatCreatesTheDirectoryWritesItsIgnoreFile() throws {
        let root = try Self.temporaryRoot()
        defer { Self.remove(root) }
        let directory = CacheDirectory.of(root: root)
        try CacheDirectory.make(directory)
        let contents = try String(contentsOf: directory.appendingPathComponent(".gitignore"), encoding: .utf8)
        #expect(contents == CacheDirectory.ignoreFileContents)
        #expect(contents.hasSuffix("\n*\n"))
        #expect(Pipeline.scratchPath(for: root).deletingLastPathComponent().path == directory.path)
    }

    /*
     A run keeps one cache folder, at its run root (#f2dnhaz): the folder the front door handed is where the scratch
     goes, a run handed none keeps the package's own, and a relative one is refused, never read against the working
     directory.
     */
    @Test func theScratchIsInTheFolderTheFrontDoorHanded() {
        let root = URL(fileURLWithPath: "/work/repository/swift_language", isDirectory: true)
        let handed = "/work/repository/.cache/cohere/projects/swift_language"
        #expect(
            Pipeline.scratchPath(for: root, environment: [CacheDirectory.variable: handed]).path == handed + "/swift"
        )
        #expect(CacheDirectory.refusal(environment: [CacheDirectory.variable: handed]) == nil)
        #expect(Pipeline.scratchPath(for: root, environment: [:]).path == root.path + "/.cache/cohere/swift")
        #expect(CacheDirectory.refusal(environment: [:]) == nil)
        let relative = [CacheDirectory.variable: ".cache/cohere"]
        #expect(CacheDirectory.refusal(environment: relative)?.contains("relative") == true)
        #expect(CacheDirectory.of(root: root, environment: relative).path == root.path + "/.cache/cohere")
    }

    @Test func aDirectoryThatWasThereGetsNoIgnoreFile() throws {
        let root = try Self.temporaryRoot()
        defer { Self.remove(root) }
        let directory = CacheDirectory.of(root: root)
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        try CacheDirectory.make(directory)
        #expect(!FileManager.default.fileExists(atPath: directory.appendingPathComponent(".gitignore").path))
    }
}

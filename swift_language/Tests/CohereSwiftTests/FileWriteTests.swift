import Foundation
import Testing

@testable import CohereSwift

/*
 How cohere-swift writes a file (`FileWrite`, #mhb1zrj): atomically through a temporary file beside the target, which
 is gone whether the write succeeds or fails, and an output file in place. The last test runs the real `FileWrite`
 source under a sandbox that lets a process write only in one folder, as ahra's commit verify does, where Foundation's
 atomic write fails because it stages in `/var/folders/.../T/TemporaryItems`.
 */
struct FileWriteTests {
    /* A fresh folder the test owns, removed by the caller's `defer`. */
    static func folder(_ name: String) throws -> URL {
        let folder = TemporaryFolder.base.appendingPathComponent("cohere-swift-\(name)-\(UUID().uuidString)")
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        return folder
    }

    @Test func anAtomicWriteReplacesTheTargetAndLeavesNothingBeside() throws {
        let folder = try Self.folder("atomic")
        defer { TemporaryFolder.remove(folder) }
        let target = folder.appendingPathComponent("store.json")
        try FileWrite.atomically(Data("first".utf8), to: target)
        try FileWrite.atomically(Data("second".utf8), to: target)
        #expect(try Data(contentsOf: target) == Data("second".utf8))
        let entries = try FileManager.default.contentsOfDirectory(atPath: folder.path)
        #expect(entries == ["store.json"])
    }

    @Test func anAtomicWriteGivesTheFileThePermissionsAsked() throws {
        let folder = try Self.folder("permissions")
        defer { TemporaryFolder.remove(folder) }
        let target = folder.appendingPathComponent("script.swift")
        try FileWrite.atomically(Data("let x = 1\n".utf8), to: target, permissions: 0o750)
        let permissions = try FileManager.default.attributesOfItem(atPath: target.path)[.posixPermissions] as? Int
        #expect(permissions == 0o750)
    }

    @Test func aFailedAtomicWriteLeavesNothingBeside() throws {
        let folder = try Self.folder("refused")
        defer { TemporaryFolder.remove(folder) }
        /* A folder at the target's name, holding a file, which no rename of a file can replace. */
        let target = folder.appendingPathComponent("taken")
        try FileManager.default.createDirectory(at: target, withIntermediateDirectories: true)
        try Data().write(to: target.appendingPathComponent("inside"))
        #expect(throws: POSIXError.self) { try FileWrite.atomically(Data("text".utf8), to: target) }
        let entries = try FileManager.default.contentsOfDirectory(atPath: folder.path)
        #expect(entries == ["taken"])
    }

    @Test func anAtomicWriteIntoAMissingFolderFailsAndMakesNothing() throws {
        let folder = try Self.folder("missing")
        defer { TemporaryFolder.remove(folder) }
        let target = folder.appendingPathComponent("absent/store.json")
        #expect(throws: POSIXError.self) { try FileWrite.atomically(Data("text".utf8), to: target) }
        let entries = try FileManager.default.contentsOfDirectory(atPath: folder.path)
        #expect(entries == [])
    }

    @Test func anEmptyFileIsMadeInPlaceOverAnyFileThere() throws {
        let folder = try Self.folder("empty")
        defer { TemporaryFolder.remove(folder) }
        let file = folder.appendingPathComponent("output")
        try FileWrite.empty(at: file)
        #expect(try Data(contentsOf: file).isEmpty)
        try Data("left over".utf8).write(to: file)
        try FileWrite.empty(at: file)
        #expect(try Data(contentsOf: file).isEmpty)
        let entries = try FileManager.default.contentsOfDirectory(atPath: folder.path)
        #expect(entries == ["output"])
    }

    /*
     Whether `sandbox-exec` can apply a profile here. A process already in a sandbox, as ahra's commit verify runs this
     suite, may not start another, so the sandboxed test runs wherever the suite itself is not sandboxed.
     */
    static let sandboxAvailable: Bool = {
        do {
            let result = try ProcessRunner()
                .run(
                    "sandbox-exec",
                    ["-p", "(version 1)(allow default)", "/usr/bin/true"],
                    in: URL(fileURLWithPath: "/"),
                )
            return result.succeeded
        }
        catch {
            return false
        }
    }()

    /*
     The real `FileWrite` source compiled into a small program that writes with it and, as a control, with
     Foundation's atomic write, then run under a profile that lets it write only in its own folder. `FileWrite`'s writes
     land and Foundation's is refused, so the profile is the one that bites, and `FileWrite` never writes outside the
     target's folder.
     */
    @Test(.enabled(if: sandboxAvailable, "sandbox-exec cannot start a sandbox inside this one"))
    func underAWriteSandboxFileWriteWritesWhereFoundationsAtomicWriteIsRefused() throws {
        let folder = try Self.folder("sandboxed")
        defer { TemporaryFolder.remove(folder) }
        let source = URL(fileURLWithPath: #filePath)
            .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()
            .appendingPathComponent("Sources/CohereSwift/Project/FileWrite.swift")
        let program = folder.appendingPathComponent("main.swift")
        try Data(
            """
            import Foundation
            let folder = URL(fileURLWithPath: CommandLine.arguments[1])
            var said: [String] = []
            do {
                try FileWrite.atomically(Data("x".utf8), to: folder.appendingPathComponent("atomic"))
                said.append("atomic=written")
            }
            catch {
                said.append("atomic=refused")
            }
            do {
                try FileWrite.empty(at: folder.appendingPathComponent("empty"))
                said.append("empty=written")
            }
            catch {
                said.append("empty=refused")
            }
            do {
                try Data("x".utf8).write(to: folder.appendingPathComponent("foundation"), options: .atomic)
                said.append("foundation=written")
            }
            catch {
                said.append("foundation=refused")
            }
            print(said.joined(separator: " "))

            """.utf8
        )
        .write(to: program)
        let built = folder.appendingPathComponent("probe")
        let compiled = try ProcessRunner()
            .run(
                try FrontendCheck.toolchainExecutable(named: "swiftc"),
                ["-module-name", "Probe", source.path, program.path, "-o", built.path],
                in: folder,
            )
        #expect(compiled.succeeded, "\(compiled.standardError)")
        let made = folder.appendingPathComponent("writes", isDirectory: true)
        try FileManager.default.createDirectory(at: made, withIntermediateDirectories: true)
        /* The real path, `/private` and all, since a profile's `subpath` matches what the kernel resolves to. */
        let writes = URL(fileURLWithPath: try #require(SourceWrite.realPath(of: made)), isDirectory: true)
        let profile = """
            (version 1)
            (allow default)
            (deny file-write*)
            (allow file-write* (subpath "\(writes.path)"))
            (allow file-write* (literal "/dev/null"))
            """
        let ran = try ProcessRunner()
            .run("sandbox-exec", ["-p", profile, built.path, writes.path], in: folder)
        #expect(ran.succeeded, "\(ran.standardError)")
        #expect(
            String(decoding: ran.standardOutput, as: UTF8.self)
                == "atomic=written empty=written foundation=refused\n"
        )
        let entries = try FileManager.default.contentsOfDirectory(atPath: writes.path).sorted()
        #expect(entries == ["atomic", "empty"])
    }
}

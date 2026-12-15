import Foundation
import Testing

@testable import CohereSwift

/*
 A project whose folder moves on disk, its `.cache` inside it. clang records the module cache's absolute path in
 every `.pcm` it writes and refuses one read from another path, so a scratch built at the old path read "missing
 required module 'SwiftShims'" at the new one, a type error the code does not have. The moved package's second run
 must read no error and its types record must say the scratch was started clean; an unmoved package's second run
 still reads its last check's records.
 */
@Suite
struct ScratchRelocationTests {
    /* A fresh folder for one test's package, by a name of its own, which the test removes. */
    static func makeBase() throws -> URL {
        let base = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-moved-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: base, withIntermediateDirectories: true)
        return base
    }

    /* The control package at `root`: one target, one clean file. */
    static func writePackage(at root: URL) throws {
        let sources = root.appendingPathComponent("Sources/Control", isDirectory: true)
        try FileManager.default.createDirectory(at: sources, withIntermediateDirectories: true)
        try PipelineControlTests.manifest.write(
            to: root.appendingPathComponent("Package.swift"),
            atomically: true,
            encoding: .utf8,
        )
        try PipelineControlTests.cleanSource.write(
            to: sources.appendingPathComponent("Control.swift"),
            atomically: true,
            encoding: .utf8,
        )
    }

    /* What one `--no-fix` run said: the types record's words, every error it found, and the files it left unvouched for. */
    struct Ran {
        var build = ""
        var errors: [String] = []
        var filesWithoutRecord: [String] = []
    }

    static func run(_ root: URL) async throws -> Ran {
        let options = try CommandOptions.parse(
            ["--contract", "\(ProgramVersion.contract)", "--root", root.path, "--no-fix"],
            workingDirectory: root,
        )
        var lines = Data()
        let writer = ContractWriter { lines.append($0) }
        _ = try await Pipeline(options: options, writer: writer, workingDirectory: root).run()
        var ran = Ran()
        for line in lines.split(separator: UInt8(ascii: "\n")) {
            let record = try #require(try JSONSerialization.jsonObject(with: Data(line)) as? [String: Any])
            if record["kind"] as? String == "types" {
                ran.build = record["build"] as? String ?? ""
                ran.filesWithoutRecord = record["filesWithoutRecord"] as? [String] ?? []
            }
            if record["kind"] as? String == "finding", record["severity"] as? String == "error" {
                ran.errors.append("\(record["file"] as? String ?? ""): \(record["message"] as? String ?? "")")
            }
        }
        return ran
    }

    /*
     The package checked, its whole folder moved with its `.cache` inside, and checked again: no error, every file
     vouched for, and the record names the clean start. Red under: the stamp compared as always equal, which read
     "missing required module 'SwiftShims'" after the move.
     */
    @Test func aMovedPackageStartsItsScratchCleanAndReadsNoFalseError() async throws {
        let base = try Self.makeBase()
        defer { TemporaryFolder.remove(base) }
        let before = base.appendingPathComponent("before", isDirectory: true)
        try Self.writePackage(at: before)
        let first = try await Self.run(before)
        #expect(first.errors.isEmpty, "the control: the package is clean where it was built: \(first.errors)")
        #expect(
            !first.build.contains(ScratchRelocation.startedCleanWords),
            "a first run has nothing to start clean: \(first.build)",
        )

        let after = base.appendingPathComponent("after", isDirectory: true)
        try FileManager.default.moveItem(at: before, to: after)
        let moved = try await Self.run(after)
        #expect(moved.errors.isEmpty, "the moved package read errors it does not have: \(moved.errors)")
        #expect(moved.filesWithoutRecord.isEmpty, "\(moved.filesWithoutRecord)")
        #expect(
            moved.build.contains(ScratchRelocation.startedCleanWords),
            "the record does not say why it checked cold: \(moved.build)",
        )
    }

    /* An unmoved package's second run keeps its scratch, and reads its last check's records. */
    @Test func anUnmovedPackageKeepsItsScratch() async throws {
        let root = try Self.makeBase().appendingPathComponent("package", isDirectory: true)
        defer { TemporaryFolder.remove(root.deletingLastPathComponent()) }
        try Self.writePackage(at: root)
        let first = try await Self.run(root)
        #expect(first.errors.isEmpty, "\(first.errors)")
        let second = try await Self.run(root)
        #expect(second.build.contains(TypesPhase.reusedWords), "the second run checked again: \(second.build)")
        #expect(!second.build.contains(ScratchRelocation.startedCleanWords), "\(second.build)")
    }

    /*
     What a reset takes and what it keeps, on a made scratch stamped for another path: everything listed that records
     absolute paths goes, in the root's scratch and a local package's, and the clones, the verdicts and the snapshots
     stay. The stamp then names this path, and a second claim resets nothing.
     */
    @Test func aResetTakesWhatRecordsAbsolutePathsAndKeepsTheRest() throws {
        let scratch = try Self.makeBase().appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        let reset = [
            "out/ModuleCache.noindex/SwiftShims.pcm", "check/Control.build/Control.dia", "index-store/v5/units/unit",
            "plugins/cache/Tool", "check-commands.json", "scripts/check-commands.json",
            "xcode-build/ModuleCache.noindex/Darwin.pcm", "local/Gauge/out/ModuleCache.noindex/SwiftShims.pcm",
            "local/Gauge/check/Gauge.build/Gauge.dia",
        ]
        let kept = [
            "checkouts/swift-syntax/Package.swift", "repositories/swift-syntax/HEAD", "workspace-state.json",
            "lint-verdicts.json", "format-verdicts.json", "build-inputs.json", "package-description.json",
            "local/Gauge/checkouts/swift-numerics/Package.swift", "local/Gauge/check-session.json",
        ]
        for path in reset + kept {
            let file = scratch.appendingPathComponent(path)
            try FileManager.default.createDirectory(
                at: file.deletingLastPathComponent(),
                withIntermediateDirectories: true,
            )
            try Data(path.utf8).write(to: file)
        }
        try Data("/somewhere/else/.cache/cohere/swift".utf8).write(
            to: scratch.appendingPathComponent(ScratchRelocation.stampName)
        )

        let claim = try #require(ScratchRelocation(scratchPath: scratch))
        let words = try #require(claim.recordWords, "a scratch built for another path must start clean")
        #expect(words.contains("it was built for /somewhere/else/.cache/cohere/swift and is now at \(scratch.path)"))
        for path in reset {
            #expect(!FileManager.default.fileExists(atPath: scratch.appendingPathComponent(path).path), "\(path)")
        }
        for path in kept {
            #expect(FileManager.default.fileExists(atPath: scratch.appendingPathComponent(path).path), "\(path)")
        }
        let left = try FileManager.default.contentsOfDirectory(atPath: scratch.path)
        #expect(!left.contains { $0.hasPrefix(ScratchRelocation.asidePrefix) }, "what was moved aside is removed")
        #expect(ScratchRelocation.stamp(in: scratch) == scratch.path)
        withExtendedLifetime(claim) {}

        #expect(ScratchRelocation(scratchPath: scratch)?.recordWords == nil, "a scratch built here is kept")
    }

    /* A scratch with no stamp starts clean only when it holds something to reset: a new one is only stamped. */
    @Test func anUnstampedScratchStartsCleanOnlyWhenItHoldsABuild() throws {
        let fresh = try Self.makeBase().appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(fresh.deletingLastPathComponent()) }
        try FileManager.default.createDirectory(at: fresh, withIntermediateDirectories: true)
        try Data("{}".utf8).write(to: fresh.appendingPathComponent("lint-verdicts.json"))
        #expect(ScratchRelocation(scratchPath: fresh)?.recordWords == nil)
        #expect(ScratchRelocation.stamp(in: fresh) == fresh.path)

        let built = try Self.makeBase().appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(built.deletingLastPathComponent()) }
        let module = built.appendingPathComponent("out/ModuleCache.noindex/SwiftShims.pcm")
        try FileManager.default.createDirectory(
            at: module.deletingLastPathComponent(),
            withIntermediateDirectories: true,
        )
        try Data("pcm".utf8).write(to: module)
        let words = try #require(ScratchRelocation(scratchPath: built)?.recordWords)
        #expect(words.contains("it named no path it was built for: removed out"), "\(words)")
        #expect(!FileManager.default.fileExists(atPath: module.path))
    }
    /* A made scratch holding a module cache and a check's records, stamped for a path elsewhere. */
    static func scratchBuiltElsewhere() throws -> (scratch: URL, module: URL, record: URL) {
        let scratch = try makeBase().appendingPathComponent("swift", isDirectory: true)
        let module = scratch.appendingPathComponent("out/ModuleCache.noindex/SwiftShims.pcm")
        let record = scratch.appendingPathComponent("check/Control.build/Control.dia")
        for file in [module, record] {
            try FileManager.default.createDirectory(
                at: file.deletingLastPathComponent(),
                withIntermediateDirectories: true,
            )
            try Data(file.lastPathComponent.utf8).write(to: file)
        }
        try Data(elsewhere.utf8).write(to: scratch.appendingPathComponent(ScratchRelocation.stampName))
        return (scratch, module, record)
    }

    static let elsewhere = "/somewhere/else/.cache/cohere/swift"

    /*
     A reset that could not move an entry aside leaves the stamp as it found it, so the next run resets again: a stamp
     written over a module cache that stayed would vouch for it to every later run. The record names what stayed. Red
     under: the stamp written whatever stayed, when the next claim found the scratch built here and kept the stale
     module cache.
     */
    @Test func aResetThatLeavesAnEntryWritesNoStampAndTheNextRunResets() throws {
        let (scratch, module, record) = try Self.scratchBuiltElsewhere()
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        do {
            let claim = try #require(
                ScratchRelocation(
                    scratchPath: scratch,
                    move: { from, to in
                        guard from.lastPathComponent != "out" else {
                            throw CocoaError(.fileWriteNoPermission, userInfo: [NSFilePathErrorKey: from.path])
                        }
                        try FileManager.default.moveItem(at: from, to: to)
                    },
                )
            )
            let words = try #require(claim.recordWords, "a reset that left an entry must say so")
            #expect(words.hasPrefix("\(ScratchRelocation.notResetWords) built for \(Self.elsewhere): "), "\(words)")
            #expect(words.contains("could not move aside out ("), "\(words)")
            #expect(words.contains("; removed check"), "\(words)")
            #expect(ScratchRelocation.stamp(in: scratch) == Self.elsewhere, "a partial reset must not stamp")
            #expect(FileManager.default.fileExists(atPath: module.path), "the entry that could not move stays")
            #expect(!FileManager.default.fileExists(atPath: record.path))
        }

        let next = try #require(ScratchRelocation(scratchPath: scratch))
        let words = try #require(next.recordWords, "the next run must reset what the last one left")
        #expect(words.hasPrefix("\(ScratchRelocation.startedCleanWords), since it was built for \(Self.elsewhere)"))
        #expect(!FileManager.default.fileExists(atPath: module.path))
        #expect(ScratchRelocation.stamp(in: scratch) == scratch.path)
    }

    /*
     A lock that cannot be taken exclusive leaves the scratch as it was, and the record says the run built on a scratch
     built for another path, so a false error that follows can be traced. A scratch holding nothing to reset says
     nothing.
     */
    @Test func aLockThatCannotBeTakenExclusiveIsSaid() throws {
        let (scratch, module, record) = try Self.scratchBuiltElsewhere()
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        let claim = try #require(ScratchRelocation(scratchPath: scratch, lockExclusive: { _ in "Resource busy" }))
        #expect(
            claim.recordWords
                == "\(ScratchRelocation.notResetWords) built for \(Self.elsewhere): the lock \(ScratchRelocation.lockName) could not be taken exclusive: Resource busy"
        )
        #expect(ScratchRelocation.stamp(in: scratch) == Self.elsewhere)
        #expect(FileManager.default.fileExists(atPath: module.path))
        #expect(FileManager.default.fileExists(atPath: record.path))

        let empty = try Self.makeBase().appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(empty.deletingLastPathComponent()) }
        #expect(ScratchRelocation(scratchPath: empty, lockExclusive: { _ in "Resource busy" })?.recordWords == nil)
    }

    /*
     One tree reached by two spellings of its path, the folder and a link to it, one run through each: each switch
     resets, and each run reads no error. The scratch is stamped with the path the run hands the compilers, never the
     resolved one, which pins that choice rather than a failure: red under the stamp resolved, when the run through the
     link kept the scratch, and that run read no error either, since clang takes a module cache reached through a link
     to the folder it was built in.
     */
    @Test func aTreeReachedThroughALinkIsResetOnEachSwitch() async throws {
        let base = try Self.makeBase()
        defer { TemporaryFolder.remove(base) }
        let folder = base.appendingPathComponent("folder", isDirectory: true)
        let link = base.appendingPathComponent("link", isDirectory: true)
        try Self.writePackage(at: folder)
        try FileManager.default.createSymbolicLink(at: link, withDestinationURL: folder)
        let scratch = { (root: URL) in root.appendingPathComponent(".cache/cohere/swift").path }

        let first = try await Self.run(folder)
        #expect(first.errors.isEmpty, "\(first.errors)")
        #expect(!first.build.contains(ScratchRelocation.startedCleanWords), "\(first.build)")
        for (from, to) in [(folder, link), (link, folder)] {
            let switched = try await Self.run(to)
            #expect(switched.errors.isEmpty, "the run through \(to.lastPathComponent) read errors: \(switched.errors)")
            #expect(
                switched.build.contains(
                    "\(ScratchRelocation.startedCleanWords), since it was built for \(scratch(from)) and is now at \(scratch(to))"
                ),
                "\(switched.build)",
            )
        }
    }
}

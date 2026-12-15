import Foundation
import Testing

@testable import CohereSwift

/*
 Reusing the last check's compiler records, on one real package across several runs, so the cache is warm the
 way a developer's is. The tests and their names still say build where the check now stands in for one: every
 change a build would see must end a reuse just the same.

 A reuse is proven by the types record's own words, and every change a build would see must end it: a planted
 type error after a warm run must be found (the failure a cache that never invalidates would hide), and a
 record removed from the scratch must mean building, never a run that comes back incomplete.

 Not serialized: each test writes its own UUID-named package, the build cache is keyed by the package's path,
 and the process-wide state is two Mutex-guarded singletons that parallel callers queue on. In series this
 suite took 57s; in parallel, 7s, green in every round measured (#7r8mct7).
 */
@Suite
struct BuildInputSnapshotTests {
    static let reusedWords = TypesPhase.reusedWords

    final class Package {
        let root: URL
        let sources: URL

        init(manifest: String = PipelineControlTests.manifest) throws {
            root = TemporaryFolder.base.appendingPathComponent(
                "cohere-swift-build-\(UUID().uuidString)",
                isDirectory: true,
            )
            sources = root.appendingPathComponent("Sources/Control", isDirectory: true)
            try FileManager.default.createDirectory(at: sources, withIntermediateDirectories: true)
            try manifest.write(
                to: root.appendingPathComponent("Package.swift"),
                atomically: true,
                encoding: .utf8,
            )
            try write(PipelineControlTests.cleanSource)
        }

        func write(_ source: String) throws {
            try source.write(to: sources.appendingPathComponent("Control.swift"), atomically: true, encoding: .utf8)
        }

        /* Any other file of the package, by its path below the root. */
        func write(_ text: String, at path: String) throws {
            let url = root.appendingPathComponent(path)
            try FileManager.default.createDirectory(
                at: url.deletingLastPathComponent(),
                withIntermediateDirectories: true,
            )
            try text.write(to: url, atomically: true, encoding: .utf8)
        }

        /* One run, `--no-fix` unless other arguments are given: the types record's `build` words, and the compiler findings. */
        func run(_ arguments: [String] = ["--no-fix"]) async throws -> (build: String, compilerFindings: [String]) {
            let options = try CommandOptions.parse(
                ["--contract", "\(ProgramVersion.contract)", "--root", root.path] + arguments,
                workingDirectory: root,
            )
            var lines = Data()
            let writer = ContractWriter { lines.append($0) }
            _ = try await Pipeline(options: options, writer: writer, workingDirectory: root).run()
            var build = ""
            var compiler: [String] = []
            for line in lines.split(separator: UInt8(ascii: "\n")) {
                let record = try #require(try JSONSerialization.jsonObject(with: Data(line)) as? [String: Any])
                if record["kind"] as? String == "types" {
                    build = record["build"] as? String ?? ""
                }
                if record["kind"] as? String == "finding", record["source"] as? String == "compiler" {
                    compiler.append("\(record["line"] as? Int ?? 0): \(record["message"] as? String ?? "")")
                }
            }
            return (build, compiler)
        }
    }

    @Test func aRunWithNothingChangedReadsTheLastBuildWithoutBuilding() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        let first = try await package.run()
        #expect(!first.build.contains(Self.reusedWords), "a first run has nothing to reuse")
        let second = try await package.run()
        #expect(second.build.contains(Self.reusedWords), "the second run built again: \(second.build)")
        #expect(second.compilerFindings == first.compilerFindings)
    }

    /*
     A bare run after a `--no-fix` one reads its records, and a `--no-fix` run after a bare one reads those: whether a
     check may resolve is not what it reads (`TypesPhase.arguments(for:)`). Measured Dec 2 on ahraos-macos: a bare run
     after a gate's `--no-fix --json` checked all 616 files again with nothing changed, 12.4s (#se9msvb). Red under:
     the snapshot keyed on `--disable-automatic-resolution`.
     */
    @Test func aRunThatMayResolveReadsARunThatMayNot() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        let held = try await package.run()
        #expect(!held.build.contains(Self.reusedWords), "a first run has nothing to reuse")
        let bare = try await package.run([])
        #expect(bare.build.contains(Self.reusedWords), "the bare run checked again: \(bare.build)")
        #expect(bare.compilerFindings == held.compilerFindings)
        let heldAgain = try await package.run()
        #expect(heldAgain.build.contains(Self.reusedWords), "the `--no-fix` run checked again: \(heldAgain.build)")
    }

    /*
     The other side of leaving resolution out of the key (#se9msvb): what a check resolves from is still in it. A
     dependency added after a bare run is never answered from that run's records: the `--no-fix` run checks, and what
     the dependency means is that check's to say. Red under: the snapshot's walk without Package.swift.
     */
    @Test func aDependencyAddedAfterABareRunIsCheckedUnderNoFix() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        let bare = try await package.run([])
        #expect(bare.compilerFindings.isEmpty, "the control: the bare run is clean: \(bare.compilerFindings)")
        try PipelineControlTests.unresolvableManifest.write(
            to: package.root.appendingPathComponent("Package.swift"),
            atomically: true,
            encoding: .utf8,
        )
        let held = try await package.run()
        #expect(
            !held.build.contains(Self.reusedWords),
            "the bare run's records answered a new dependency: \(held.build)",
        )
    }

    /*
     The pins are keyed by their bytes, not their size and time: a Package.resolved rewritten after a bare run to other
     bytes of the same size, its time put back, is never answered from that run's records under `--no-fix`. Red under:
     the snapshot without the pins' content.
     */
    @Test func pinsRewrittenAfterABareRunAreCheckedUnderNoFix() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        let resolved = package.root.appendingPathComponent("Package.resolved")
        /* A whole second, which a stat gives back exactly, so only the bytes tell the two files apart. */
        let modified = Date(timeIntervalSinceReferenceDate: Date().timeIntervalSinceReferenceDate.rounded(.down) - 60)
        try Data(#"{"pins":[], "version":2}"#.utf8).write(to: resolved)
        try FileManager.default.setAttributes([.modificationDate: modified], ofItemAtPath: resolved.path)
        let bare = try await package.run([])
        #expect(bare.compilerFindings.isEmpty, "the control: the bare run is clean: \(bare.compilerFindings)")
        try Data(#"{"pins": [],"version":2}"#.utf8).write(to: resolved)
        try FileManager.default.setAttributes([.modificationDate: modified], ofItemAtPath: resolved.path)
        let held = try await package.run()
        #expect(!held.build.contains(Self.reusedWords), "the bare run's records answered other pins: \(held.build)")
    }

    /* The test that matters: after a warm run, a planted type error must be found. */
    @Test func aChangeAfterAWarmRunIsFound() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        _ = try await package.run()
        _ = try await package.run()
        try package.write(
            PipelineControlTests.cleanSource.replacingOccurrences(
                of: "        value * 2",
                with: "        let text: Int = \"two\"\n        return value * text",
            )
        )
        let changed = try await package.run()
        #expect(!changed.build.contains(Self.reusedWords))
        #expect(
            changed.compilerFindings.contains { $0.hasPrefix("5: cannot convert") },
            "the planted error was not found: \(changed.compilerFindings)",
        )
    }

    /* A failed build is never the one reused: fixing the error after it must build again and come back clean. */
    @Test func aFailedBuildIsNeverReused() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        try package.write(
            PipelineControlTests.cleanSource.replacingOccurrences(
                of: "        value * 2",
                with: "        let text: Int = \"two\"\n        return value * text",
            )
        )
        _ = try await package.run()
        let again = try await package.run()
        #expect(!again.build.contains(Self.reusedWords), "a failed build's records were reused")
        #expect(!again.compilerFindings.isEmpty)
    }

    @Test func aManifestEditBuilds() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        _ = try await package.run()
        try (PipelineControlTests.manifest + "// edited\n").write(
            to: package.root.appendingPathComponent("Package.swift"),
            atomically: true,
            encoding: .utf8,
        )
        #expect(!(try await package.run().build.contains(Self.reusedWords)))
    }

    /* A record gone from the scratch means building, not a run that reports a file without a record. */
    @Test func aMissingRecordBuildsInsteadOfComingBackIncomplete() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        _ = try await package.run()
        let scratch = Pipeline.scratchPath(for: package.root)
        let records =
            FileManager.default.enumerator(at: scratch, includingPropertiesForKeys: nil)?
            .compactMap { $0 as? URL }
            .filter { $0.pathExtension == "dia" && $0.lastPathComponent.hasPrefix("Control") } ?? []
        #expect(!records.isEmpty, "found no record to remove, so this test would prove nothing")
        for record in records {
            try FileManager.default.removeItem(at: record)
        }
        let after = try await package.run()
        #expect(!after.build.contains(Self.reusedWords))
    }

    /* A record libclang cannot read must not end the run; it is dropped, and the build that follows writes a good one. */
    @Test func anUnreadableRecordIsRebuiltNotFatal() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        let first = try await package.run()
        let scratch = Pipeline.scratchPath(for: package.root)
        let records =
            FileManager.default.enumerator(at: scratch, includingPropertiesForKeys: nil)?
            .compactMap { $0 as? URL }
            .filter { $0.pathExtension == "dia" && $0.lastPathComponent.hasPrefix("Control") } ?? []
        #expect(!records.isEmpty, "found no record to corrupt, so this test would prove nothing")
        for record in records {
            try Data("not a serialized diagnostics file".utf8).write(to: record)
        }
        let after = try await package.run()
        #expect(!after.build.contains(Self.reusedWords), "a corrupt record was reused")
        #expect(after.compilerFindings == first.compilerFindings)
    }

    @Test func theSnapshotSeesSizeAndTime() throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        let take = {
            BuildInputSnapshot.take(
                roots: [package.root],
                resolved: package.root.appendingPathComponent("Package.resolved"),
                toolchain: "t",
                arguments: ["a"],
            )
        }
        let first = take()
        #expect(take() == first, "two snapshots of an unchanged tree differ")
        try package.write(PipelineControlTests.cleanSource + "// longer\n")
        #expect(take() != first)
        #expect(
            BuildInputSnapshot.take(
                roots: [package.root],
                resolved: package.root.appendingPathComponent("Package.resolved"),
                toolchain: "u",
                arguments: ["a"],
            ) != take()
        )
    }

    /* Bytes, not time, decide a restored file: the same bytes rewritten are restored, different bytes are edited. */
    @Test func aFileRewrittenWithTheSameBytesIsRestored() throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        let control = package.sources.appendingPathComponent("Control.swift").resolvingSymlinksInPath()
        let take = {
            BuildInputSnapshot.take(
                roots: [package.root],
                resolved: package.root.appendingPathComponent("Package.resolved"),
                toolchain: "t",
                arguments: ["a"],
            )
        }
        var built = take()
        built.contents = [control.path: PackageDescriptionCache.fingerprint(of: control)]
        let builtModified = try #require(
            try control.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate
        )
        try FileManager.default.setAttributes(
            [.modificationDate: Date(timeIntervalSinceNow: 60)],
            ofItemAtPath: control.path,
        )
        let rewritten = try #require(take().changes(since: built))
        #expect(rewritten.edited.isEmpty, "\(rewritten.edited)")
        #expect(rewritten.restored.keys.sorted() == [control.path])
        #expect(
            abs((rewritten.restored[control.path] ?? .distantPast).timeIntervalSince(builtModified)) < 0.001,
            "a restored file is not judged by the time the build saw",
        )
        try package.write(PipelineControlTests.cleanSource.replacingOccurrences(of: "* 2", with: "* 3"))
        let edited = try #require(take().changes(since: built))
        #expect(edited.edited.count == 1)
        #expect(edited.restored.isEmpty)
    }

    static let plantedError = PipelineControlTests.cleanSource.replacingOccurrences(
        of: "        value * 2",
        with: "        let text: Int = \"two\"\n        return value * text",
    )

    static let replayedWords = "answered by an earlier run's check of the same text"

    /*
     An edit inside a function body is checked by sourcekitd in this process, never built, and its error is
     found. It stays found on the run after, answered by that check since the text did not change (the stored
     snapshot is still the last build's, so the edit is never read from a record that predates it), and fixing
     it inside the body is asked about again and comes back clean.
     */
    @Test func aBodyOnlyEditIsCheckedInProcessAndFound() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        _ = try await package.run()
        try package.write(Self.plantedError)
        let planted = try await package.run()
        #expect(
            planted.build.contains(TypesPhase.checkedInProcessWords),
            "a body-only edit was built: \(planted.build)",
        )
        #expect(!planted.build.contains(Self.replayedWords), "a first check replayed an answer: \(planted.build)")
        #expect(
            planted.compilerFindings.contains { $0.hasPrefix("5: cannot convert") },
            "the planted error was not found: \(planted.compilerFindings)",
        )
        let again = try await package.run()
        #expect(again.build.contains(Self.replayedWords), "an unchanged edit was asked about again: \(again.build)")
        #expect(again.compilerFindings == planted.compilerFindings)
        try package.write(PipelineControlTests.cleanSource + "\n")
        let fixed = try await package.run()
        #expect(fixed.build.contains(TypesPhase.checkedInProcessWords))
        #expect(!fixed.build.contains(Self.replayedWords), "a changed text replayed its old answer: \(fixed.build)")
        #expect(fixed.compilerFindings.isEmpty, "the fix was not seen: \(fixed.compilerFindings)")
    }

    /* A body that keeps a `var` it never mutates, so the build records a warning against this file. */
    static let warnedSource = PipelineControlTests.cleanSource.replacingOccurrences(
        of: "        value * 2",
        with: "        var twice = value * 2\n        return twice",
    )

    /*
     An edit undone, the file's bytes again the ones the last build compiled though its time moved, is
     unchanged: the build's records are read again, its warning about this very file among them, judged
     against the time the build saw the file at. Before, the time alone decided, so every run after the revert
     checked the file in sourcekitd until the next build.
     */
    @Test func anEditUndoneReadsTheBuildsRecordsAgain() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        try package.write(Self.warnedSource)
        let built = try await package.run()
        #expect(
            built.compilerFindings.contains { $0.contains("never mutated") },
            "the build recorded no warning, so this test would prove nothing: \(built.compilerFindings)",
        )
        try package.write(Self.plantedError)
        let planted = try await package.run()
        #expect(planted.build.contains(TypesPhase.checkedInProcessWords))
        #expect(planted.compilerFindings.contains { $0.hasPrefix("5: cannot convert") })
        try package.write(Self.warnedSource)
        let undone = try await package.run()
        #expect(undone.build.contains(Self.reusedWords), "an undone edit was not read from the build: \(undone.build)")
        #expect(undone.build.contains(TypesPhase.restoredWords), "\(undone.build)")
        #expect(undone.compilerFindings == built.compilerFindings)
    }

    /*
     A check keeps the build server's arguments for each module, so the in-process checks above are asked with what
     the check ran: the module named, its file listed, and prepare's own flags and the index unit taken off.
     */
    @Test func theCheckKeepsTheArgumentsItCheckedWith() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        _ = try await package.run()
        let commands = try CompileCommands.read(layout: .check(scratchPath: Pipeline.scratchPath(for: package.root)))
        let source = package.sources.appendingPathComponent("Control.swift")
        let command = try #require(commands.command(for: source))
        #expect(command.moduleName == "Control")
        #expect(command.files == [source.resolvingSymlinksInPath().path])
        #expect(!command.arguments.contains("-experimental-allow-module-with-compiler-errors"), "\(command.arguments)")
        #expect(!command.arguments.contains("-index-unit-output-path"))
    }

    /* An edit another file could see, a signature here, is never checked alone: it builds. */
    @Test func anInterfaceEditBuilds() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        _ = try await package.run()
        try package.write(
            PipelineControlTests.cleanSource.replacingOccurrences(
                of: "func doubled() -> Int {\n        value * 2",
                with: "func doubled() -> Double {\n        Double(value) * 2",
            )
        )
        let edited = try await package.run()
        #expect(
            !edited.build.contains(TypesPhase.checkedInProcessWords),
            "an interface edit was checked in process: \(edited.build)",
        )
        #expect(!edited.build.contains(Self.reusedWords))
        #expect(edited.compilerFindings.isEmpty)
    }

    /*
     A busy folder beside the target that no build reads: data a running app rewrites, ignored by git, and another
     language's files. Its moving leaves the last check standing (#5ssmnpm): on ahraos-presence, `Local/` rewrote files
     every few minutes, so every run checked all 1,379 files again, 24s of a 74s run with no Swift file changed. A
     target's own file moving still checks.
     */
    @Test func aBusyFolderNoTargetReadsLeavesTheLastCheckStanding() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        try package.write("Local/\n", at: ".gitignore")
        try package.write("model 1\n", at: "Local/Assets/Body.vrm")
        try package.write("export const assets = 1\n", at: "Tools/Presence/Assets.js")
        _ = try await package.run()
        try package.write("model 2, longer\n", at: "Local/Assets/Body.vrm")
        try package.write("model\n", at: "Local/Assets/Added.vrm")
        try package.write("export const assets = 2\n", at: "Tools/Presence/Assets.js")
        let busy = try await package.run()
        #expect(
            busy.build.contains(Self.reusedWords),
            "a folder no target reads made the run check again: \(busy.build)",
        )
        try package.write(Self.plantedError)
        let edited = try await package.run()
        #expect(!edited.build.contains(Self.reusedWords), "a target's edit was not checked: \(edited.build)")
        #expect(
            edited.compilerFindings.contains { $0.hasPrefix("5: cannot convert") },
            "the planted error was not found: \(edited.compilerFindings)",
        )
    }

    /* The control manifest with the target copying a folder of its own as a resource. */
    static let resourceManifest = PipelineControlTests.manifest.replacingOccurrences(
        of: "name: \"Control\",\n            swiftSettings:",
        with: "name: \"Control\",\n            resources: [.copy(\"Models\")],\n            swiftSettings:",
    )

    /* A target's resource folder is read by its build whatever git says, so an edit there, ignored or not, checks. */
    @Test func anEditInATargetsIgnoredResourceFolderChecks() async throws {
        #expect(
            Self.resourceManifest.contains(".copy(\"Models\")"),
            "the manifest names no resource, so this test would prove nothing",
        )
        let package = try Package(manifest: Self.resourceManifest)
        defer { TemporaryFolder.remove(package.root) }
        try package.write("Sources/Control/Models/\n", at: ".gitignore")
        try package.write("weights 1\n", at: "Sources/Control/Models/weights.bin")
        _ = try await package.run()
        let again = try await package.run()
        #expect(
            again.build.contains(Self.reusedWords),
            "an unchanged run checked again, so this test would prove nothing: \(again.build)",
        )
        try package.write("weights 2, longer\n", at: "Sources/Control/Models/weights.bin")
        let edited = try await package.run()
        #expect(
            !edited.build.contains(Self.reusedWords),
            "an edit in a resource folder was not checked: \(edited.build)",
        )
    }

    /* The control package with a target importing a local package's library, as cohere-swift imports swift-syntax. */
    static let dependentManifest = """
        // swift-tools-version:6.2
        import PackageDescription

        let package = Package(
            name: "Control",
            platforms: [.macOS(.v15)],
            dependencies: [.package(path: "Dependency")],
            targets: [
                .target(name: "Control", dependencies: [.product(name: "Shapes", package: "Dependency")])
            ]
        )

        """

    static let dependencyManifest = """
        // swift-tools-version:6.2
        import PackageDescription

        let package = Package(
            name: "Dependency",
            platforms: [.macOS(.v15)],
            products: [.library(name: "Shapes", targets: ["Shapes"])],
            targets: [.target(name: "Shapes")]
        )

        """

    static let squareSource = """
        public struct Square {
            public var side: Int

            public init(side: Int) {
                self.side = side
            }

            public func area() -> Int {
                side * side
            }
        }

        """

    static let dependentSource = """
        import Shapes

        struct Control {
            let side: Int

            func area() -> Int {
                Square(side: side).area()
            }
        }

        """

    /*
     A dependency's built module gone from the scratch while the snapshot and every newer file stayed, as a cache
     trimmed file by file, oldest first, leaves it (Shackler's J-pa2bx1n): the next run checks with a full prepare,
     which builds it again, and says why. With nothing edited the records alone would have been read and the module
     left gone; with an edit inside a body, sourcekitd asked with the kept arguments said `no such module 'Shapes'` of
     code that compiles. Red under: `BuildInputSnapshot.goneRead()` always nil.
     */
    @Test(arguments: [false, true])
    func aModuleTheLastCheckReadThatIsGoneIsBuiltAgain(editingABody: Bool) async throws {
        let package = try Package(manifest: Self.dependentManifest)
        defer { TemporaryFolder.remove(package.root) }
        try package.write(Self.dependencyManifest, at: "Dependency/Package.swift")
        try package.write(Self.squareSource, at: "Dependency/Sources/Shapes/Square.swift")
        try package.write(Self.dependentSource)
        let first = try await package.run()
        #expect(first.compilerFindings.isEmpty, "the control: the first run is clean: \(first.compilerFindings)")
        let untouched = try await package.run()
        #expect(untouched.build.contains(Self.reusedWords), "an untouched run checked again: \(untouched.build)")
        #expect(!untouched.build.contains(TypesPhase.goneWords), "\(untouched.build)")

        let products = Pipeline.scratchPath(for: package.root).appendingPathComponent("out", isDirectory: true)
        let built =
            FileManager.default.enumerator(at: products, includingPropertiesForKeys: [.isRegularFileKey])?
            .compactMap { $0 as? URL }
            .filter { file in
                file.path.contains("Shapes")
                    && (["swiftmodule", "swiftdoc", "swiftsourceinfo"].contains(file.pathExtension)
                        || file.lastPathComponent.hasSuffix(".abi.json"))
                    && (try? file.resourceValues(forKeys: [.isRegularFileKey]).isRegularFile) == true
            } ?? []
        #expect(
            built.contains { $0.lastPathComponent.hasSuffix(".swiftmodule") },
            "found no built Shapes module to remove, so this test would prove nothing: \(built)",
        )
        for file in built {
            try FileManager.default.removeItem(at: file)
        }
        if editingABody {
            try package.write(Self.dependentSource.replacingOccurrences(of: "side: side)", with: "side: side + 0)"))
        }
        let trimmed = try await package.run()
        #expect(trimmed.build.contains(TypesPhase.goneWords), "a gone module was not built again: \(trimmed.build)")
        #expect(trimmed.compilerFindings.isEmpty, "a gone module gave false errors: \(trimmed.compilerFindings)")
        let after = try await package.run()
        #expect(after.build.contains(Self.reusedWords), "the run after the rebuild checked again: \(after.build)")
        #expect(!after.build.contains(TypesPhase.goneWords), "\(after.build)")
    }

    /* A file added is a new file list, which only a build knows how to compile. */
    @Test func aNewFileBuilds() async throws {
        let package = try Package()
        defer { TemporaryFolder.remove(package.root) }
        _ = try await package.run()
        try "struct Added {}\n".write(
            to: package.sources.appendingPathComponent("Added.swift"),
            atomically: true,
            encoding: .utf8,
        )
        let added = try await package.run()
        #expect(!added.build.contains(TypesPhase.checkedInProcessWords))
        #expect(!added.build.contains(Self.reusedWords))
    }
}

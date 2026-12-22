import Foundation
import Synchronization
import Testing

@testable import CohereSwift

/*
 The installed resolved set `COHERE_SWIFT_RESOLVED` names (#je1r32a), as both of cohere-swift's SwiftPM calls take it:
 the describe and dump-package `PackageModel` runs, and the build server `BuildServerClient` starts. Each test makes
 its own set, root and scratch in folders of its own, and hands its own environment, so none reads the process's.
 */
@Suite
struct InstalledResolvedSetTests {
    static let resolved = #"{ "originHash" : "installed", "pins" : [ ], "version" : 3 }"#

    /*
     A folder of this test's own, resolved, so the paths compared are the ones the code is handed. The test removes it
     with `TemporaryFolder.remove`, which reaches the read-only parts too.
     */
    static func folder(_ name: String) throws -> URL {
        let folder = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-installed-set-\(name)-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        return folder.resolvingSymlinksInPath()
    }

    static func write(_ text: String, _ relativePath: String, under folder: URL) throws {
        let file = folder.appendingPathComponent(relativePath)
        try FileManager.default.createDirectory(
            at: file.deletingLastPathComponent(),
            withIntermediateDirectories: true,
        )
        try text.write(to: file, atomically: true, encoding: .utf8)
    }

    /*
     A set installed as Shackler installs one: its Package.resolved, and a scratch with two checkouts, each with its
     manifest and git's `HEAD` as SwiftPM's are (one also holding a symbolic link, as some packages do), a repository and
     a state, every file and folder of the scratch without write permission, since the set is read-only.
     */
    static func installedSet() throws -> URL {
        let set = try folder("set")
        try write(resolved, "Package.resolved", under: set)
        try write("installed\n", "scratch/checkouts/swift-example/marker", under: set)
        try FileManager.default.createSymbolicLink(
            atPath: set.appendingPathComponent("scratch/checkouts/swift-example/link").path,
            withDestinationPath: "marker",
        )
        try write("installed\n", "scratch/checkouts/swift-other/marker", under: set)
        for package in ["swift-example", "swift-other"] {
            try write("// swift-tools-version: 6.2\n", "scratch/checkouts/\(package)/Package.swift", under: set)
            try write("ref: refs/heads/main\n", "scratch/checkouts/\(package)/.git/HEAD", under: set)
        }
        try write("ref: refs/heads/main\n", "scratch/repositories/swift-example-1a2b3c4d/HEAD", under: set)
        try write(#"{ "version" : 7, "installed" : true }"#, "scratch/workspace-state.json", under: set)
        let scratch = set.appendingPathComponent("scratch", isDirectory: true)
        let walk = FileManager.default.enumerator(atPath: scratch.path)?.allObjects as? [String] ?? []
        /* Deepest first, so a folder loses its write permission only after everything in it has. */
        for relative in walk.sorted(by: >) + [""] {
            let path = scratch.appendingPathComponent(relative).path
            let isFolder =
                (try FileManager.default.attributesOfItem(atPath: path)[.type] as? FileAttributeType) == .typeDirectory
            try FileManager.default.setAttributes([.posixPermissions: isFolder ? 0o555 : 0o444], ofItemAtPath: path)
        }
        return set
    }

    /* A package root, holding `resolved` as its Package.resolved, or none when nil. */
    static func root(resolved: String?) throws -> URL {
        let root = try folder("root")
        try write("// swift-tools-version: 6.2\n", "Package.swift", under: root)
        if let resolved {
            try write(resolved, "Package.resolved", under: root)
        }
        return root
    }

    static func environment(naming set: URL) -> [String: String] {
        ["PATH": "/usr/bin", InstalledResolvedSet.variable: set.path]
    }

    /* Every entry under `root` by its path beneath it: a file's text, a link's destination, or that it is a folder. */
    static func tree(_ root: URL) throws -> [String: String] {
        var entries: [String: String] = [:]
        for relative in FileManager.default.enumerator(atPath: root.path)?.allObjects as? [String] ?? [] {
            let path = root.appendingPathComponent(relative).path
            switch try FileManager.default.attributesOfItem(atPath: path)[.type] as? FileAttributeType {
                case .typeDirectory?:
                    entries[relative] = "folder"
                case .typeSymbolicLink?:
                    entries[relative] = "link to \(try FileManager.default.destinationOfSymbolicLink(atPath: path))"
                default:
                    entries[relative] =
                        "file \(String(decoding: FileManager.default.contents(atPath: path) ?? Data(), as: UTF8.self))"
            }
        }
        return entries
    }

    /* The sources a test's `cloning` was handed, by their last path component, in the order it was handed them. */
    final class Clones: Sendable {
        let sources = Mutex<[String]>([])

        func record(_ source: URL) {
            sources.withLock { $0.append(source.lastPathComponent) }
        }
    }

    /*
     What a refused clone may leave at its target: part of the tree, a folder holding one partial file or the start of
     a file, read-only as the set is.
     */
    static func leavePartial(cloning source: URL, at target: URL) throws {
        guard (try source.resourceValues(forKeys: [.isDirectoryKey])).isDirectory == true else {
            try "par".write(to: target, atomically: false, encoding: .utf8)
            try FileManager.default.setAttributes([.posixPermissions: 0o444], ofItemAtPath: target.path)
            return
        }
        try FileManager.default.createDirectory(at: target, withIntermediateDirectories: false)
        try "par".write(to: target.appendingPathComponent("partial"), atomically: false, encoding: .utf8)
        try FileManager.default.setAttributes(
            [.posixPermissions: 0o444],
            ofItemAtPath: target.appendingPathComponent("partial").path,
        )
        try FileManager.default.setAttributes([.posixPermissions: 0o555], ofItemAtPath: target.path)
    }

    static func describeArguments(
        root: URL,
        scratch: URL,
        _ installedResolvedSet: InstalledResolvedSet,
    ) throws -> [String] {
        try PackageModel.packageCommandArguments(
            ["describe", "--type", "json"],
            root: root,
            scratchPath: scratch,
            installedResolvedSet: installedResolvedSet,
        )
    }

    static func serverArguments(
        root: URL,
        scratch: URL,
        _ installedResolvedSet: InstalledResolvedSet,
    ) throws -> [String] {
        try BuildServerClient.launchArguments(
            .init(
                packageRoot: root,
                scratchPath: scratch,
                resolutionAllowed: false,
                installedResolvedSet: installedResolvedSet,
            )
        )
    }

    /* Unset, or set to nothing, every call is the one it was before the set existed, and nothing is written. */
    @Test func unsetLeavesBothCallsAsTheyWere() throws {
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        for environment in [["PATH": "/usr/bin"], [InstalledResolvedSet.variable: ""]] {
            let installedResolvedSet = InstalledResolvedSet(environment: environment)
            #expect(
                try Self.describeArguments(root: root, scratch: scratch, installedResolvedSet) == [
                    "package", "--scratch-path", scratch.path, "describe", "--type", "json",
                ]
            )
            #expect(
                try PackageModel.packageCommandArguments(
                    ["dump-package"],
                    root: root,
                    scratchPath: scratch,
                    installedResolvedSet: installedResolvedSet,
                ) == ["package", "--scratch-path", scratch.path, "dump-package"]
            )
            #expect(
                try Self.serverArguments(root: root, scratch: scratch, installedResolvedSet) == [
                    "swift", "package", "--package-path", root.path, "--scratch-path", scratch.path,
                    "--build-system", "swiftbuild",
                    "--disable-automatic-resolution", "experimental-build-server",
                ]
            )
        }
        #expect(!FileManager.default.fileExists(atPath: scratch.path))
    }

    /*
     Set, both calls start SwiftPM with its own sandbox off, a global option before the subcommand, whatever the root
     pins. A root pinning other versions, or none, takes nothing else: no `--skip-update` and nothing seeded.
     */
    @Test func setButNotMatchingDisablesTheSandboxAndSeedsNothing() throws {
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: set))
        for rootResolved in [#"{ "originHash" : "other", "pins" : [ ], "version" : 3 }"#, nil] {
            let root = try Self.root(resolved: rootResolved)
            defer { TemporaryFolder.remove(root) }
            let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
            defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
            #expect(
                try Self.describeArguments(root: root, scratch: scratch, installedResolvedSet) == [
                    "package", "--scratch-path", scratch.path, "--disable-sandbox", "describe", "--type", "json",
                ]
            )
            #expect(
                try Self.serverArguments(root: root, scratch: scratch, installedResolvedSet) == [
                    "swift", "package", "--package-path", root.path, "--scratch-path", scratch.path,
                    "--build-system", "swiftbuild",
                    "--disable-automatic-resolution", "--disable-sandbox", "experimental-build-server",
                ]
            )
            #expect(!FileManager.default.fileExists(atPath: scratch.appendingPathComponent("checkouts").path))
        }
    }

    /*
     Set, and the root pins exactly the set's bytes: both calls skip updating as well, and the first clones the set's
     scratch in, its checkouts and the state beside them, replacing a state an earlier run left. The second finds the
     checkouts and seeds nothing again, so what SwiftPM wrote since stays.
     */
    @Test func setAndMatchingSeedsTheScratchOnceAndSkipsUpdating() throws {
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: set))
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        try Self.write(#"{ "version" : 7, "earlier" : true }"#, "workspace-state.json", under: scratch)

        #expect(
            try Self.describeArguments(root: root, scratch: scratch, installedResolvedSet) == [
                "package", "--scratch-path", scratch.path, "--disable-sandbox", "--skip-update",
                "describe", "--type", "json",
            ]
        )
        let marker = scratch.appendingPathComponent("checkouts/swift-example/marker")
        #expect(try String(contentsOf: marker, encoding: .utf8) == "installed\n")
        #expect(
            try String(contentsOf: scratch.appendingPathComponent("workspace-state.json"), encoding: .utf8)
                == #"{ "version" : 7, "installed" : true }"#
        )
        #expect(
            FileManager.default.fileExists(
                atPath: scratch.appendingPathComponent("repositories/swift-example-1a2b3c4d/HEAD").path
            )
        )
        /* The set's modes say read-only; SwiftPM writes its state and its checkouts, so the clone is writable. */
        for written in ["workspace-state.json", "checkouts", "checkouts/swift-example", "repositories"] {
            #expect(FileManager.default.isWritableFile(atPath: scratch.appendingPathComponent(written).path))
        }

        try Self.write("written by SwiftPM since\n", "checkouts/swift-example/marker", under: scratch)
        #expect(
            try Self.serverArguments(root: root, scratch: scratch, installedResolvedSet) == [
                "swift", "package", "--package-path", root.path, "--scratch-path", scratch.path,
                "--build-system", "swiftbuild",
                "--disable-automatic-resolution", "--disable-sandbox", "--skip-update", "experimental-build-server",
            ]
        )
        #expect(try String(contentsOf: marker, encoding: .utf8) == "written by SwiftPM since\n")
        #expect(
            try String(
                contentsOf: set.appendingPathComponent("scratch/checkouts/swift-example/marker"),
                encoding: .utf8,
            )
                == "installed\n"
        )
    }

    /*
     A checkout gone from a seeded scratch whose `checkouts/` stayed, as a cache trimmed oldest first left
     swift-format's (J-kkjp3js): the next call empties the scratch whole and seeds it again, the gone package back
     beside the kept one, and what no set holds gone too, the build's `out` and `manifest.pif` a trim left half there
     (J-mzqnb9e), nothing moved aside left behind. The scratch ends exactly the set's, so SwiftPM finds every pin
     checked out and never reaches for the network, and only the locks and the stamp runs hold open stay beside it.
     Red under: `packagesMissing` always empty.
     */
    @Test func aCheckoutGoneBetweenCallsIsSeededAgain() throws {
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: set))
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        _ = try Self.describeArguments(root: root, scratch: scratch, installedResolvedSet)
        let gone = scratch.appendingPathComponent("checkouts/swift-example", isDirectory: true)
        try FileManager.default.removeItem(at: gone)
        #expect(
            FileManager.default.fileExists(atPath: scratch.appendingPathComponent("checkouts/swift-other").path),
            "the trim took every checkout, so this test would prove nothing a missing folder does not",
        )
        try Self.write("a trimmed build's\n", "out/junk", under: scratch)
        try Self.write("a trimmed build's\n", "manifest.pif", under: scratch)
        try Self.write("", ScratchRelocation.lockName, under: scratch)
        try Self.write(scratch.path, ScratchRelocation.stampName, under: scratch)

        #expect(
            try Self.serverArguments(root: root, scratch: scratch, installedResolvedSet) == [
                "swift", "package", "--package-path", root.path, "--scratch-path", scratch.path,
                "--build-system", "swiftbuild",
                "--disable-automatic-resolution", "--disable-sandbox", "--skip-update", "experimental-build-server",
            ]
        )
        #expect(
            try String(contentsOf: gone.appendingPathComponent("marker"), encoding: .utf8) == "installed\n",
            "the gone checkout was not seeded again",
        )
        var seeded = try Self.tree(scratch)
        #expect(seeded.removeValue(forKey: InstalledResolvedSet.lockName) != nil)
        #expect(seeded.removeValue(forKey: ScratchRelocation.lockName) != nil)
        #expect(seeded.removeValue(forKey: ScratchRelocation.stampName) == "file \(scratch.path)")
        #expect(seeded == (try Self.tree(set.appendingPathComponent("scratch", isDirectory: true))))
    }

    /*
     Every checkout folder in place with no file in any of them, each `.git` an empty folder tree, as Machines read
     Shackler's trimmed scratch (J-mzqnb9e), is no checkout at all: the scratch is emptied and seeded again, ending
     exactly the set's, so SwiftPM finds every pin checked out. Red under: `isCheckedOut` taking the folder, or its
     `.git`, as the checkout.
     */
    @Test func emptyCheckoutFoldersAreSeededAgain() throws {
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: set))
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        for package in ["swift-example", "swift-other"] {
            try FileManager.default.createDirectory(
                at: scratch.appendingPathComponent("checkouts/\(package)/.git/objects/pack", isDirectory: true),
                withIntermediateDirectories: true,
            )
        }

        _ = try Self.describeArguments(root: root, scratch: scratch, installedResolvedSet)
        var seeded = try Self.tree(scratch)
        #expect(seeded.removeValue(forKey: InstalledResolvedSet.lockName) != nil)
        #expect(seeded == (try Self.tree(set.appendingPathComponent("scratch", isDirectory: true))))
    }

    /* Calls racing on one empty scratch, as a run's describe and build server can, seed it whole once, leaving nothing staged. */
    @Test func racingCallsSeedTheScratchOnce() throws {
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: set))
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        let failures = Mutex<[String]>([])
        DispatchQueue.concurrentPerform(iterations: 8) { _ in
            do {
                _ = try Self.serverArguments(root: root, scratch: scratch, installedResolvedSet)
            }
            catch {
                failures.withLock { $0.append("\(error)") }
            }
        }
        #expect(failures.withLock { $0 }.isEmpty)
        #expect(
            try String(contentsOf: scratch.appendingPathComponent("checkouts/swift-example/marker"), encoding: .utf8)
                == "installed\n"
        )
        let entries = try FileManager.default.contentsOfDirectory(atPath: scratch.path).sorted()
        #expect(entries == ["checkouts", "installed-resolved-set.lock", "repositories", "workspace-state.json"])
    }

    /*
     Every clone refused with `EPERM`, as Shackler's job sandbox refuses them (J-pjh3d4h), each leaving part of a tree
     at its target: the scratch is still seeded, by copying, whole and writable, holding exactly the set's scratch and
     nothing the refused clones left.
     */
    @Test func aRefusedCloneThatLeavesAPartialTargetStillSeedsTheScratch() throws {
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let clones = Clones()
        let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: set)) { source, target in
            clones.record(source)
            do {
                try Self.leavePartial(cloning: source, at: target)
            }
            catch {
                Issue.record("no partial target was left at \(target.path): \(error)")
            }
            return EPERM
        }
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }

        #expect(
            try Self.describeArguments(root: root, scratch: scratch, installedResolvedSet) == [
                "package", "--scratch-path", scratch.path, "--disable-sandbox", "--skip-update",
                "describe", "--type", "json",
            ]
        )
        #expect(clones.sources.withLock { $0 } == ["repositories", "workspace-state.json", "checkouts"])
        var seeded = try Self.tree(scratch)
        #expect(seeded.removeValue(forKey: "installed-resolved-set.lock") != nil)
        #expect(seeded == (try Self.tree(set.appendingPathComponent("scratch", isDirectory: true))))
        for (relative, entry) in seeded where !entry.hasPrefix("link to ") {
            #expect(
                FileManager.default.isWritableFile(atPath: scratch.appendingPathComponent(relative).path),
                "\(relative) is not writable",
            )
        }
    }

    /* A clone that succeeds is what the scratch holds: each entry is cloned once, and nothing is copied over it. */
    @Test func aCloneThatSucceedsIsUsedAndNothingIsCopied() throws {
        let clones = Clones()
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: set)) { source, target in
            clones.record(source)
            do {
                if (try source.resourceValues(forKeys: [.isDirectoryKey])).isDirectory == true {
                    try Self.write("cloned\n", "cloned", under: target)
                }
                else {
                    try "cloned\n".write(to: target, atomically: false, encoding: .utf8)
                }
            }
            catch {
                Issue.record("\(target.path) could not be written as cloned: \(error)")
            }
            return 0
        }
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }

        _ = try Self.serverArguments(root: root, scratch: scratch, installedResolvedSet)
        #expect(clones.sources.withLock { $0 } == ["repositories", "workspace-state.json", "checkouts"])
        #expect(
            try Self.tree(scratch) == [
                "checkouts": "folder",
                "checkouts/cloned": "file cloned\n",
                "installed-resolved-set.lock": "file ",
                "repositories": "folder",
                "repositories/cloned": "file cloned\n",
                "workspace-state.json": "file cloned\n",
            ]
        )
    }

    /*
     A set named but not there, or holding no Package.resolved, fails the run's first SwiftPM call before it starts,
     naming the path, from the package's load and from the build server's launch alike. Nothing falls back to the network.
     */
    @Test func aMissingSetFailsNamingItsPath() throws {
        let missing = try Self.folder("parent").appendingPathComponent("not-installed", isDirectory: true)
        defer { TemporaryFolder.remove(missing.deletingLastPathComponent()) }
        let empty = try Self.folder("empty")
        defer { TemporaryFolder.remove(empty) }
        let root = try Self.root(resolved: Self.resolved)
        defer { TemporaryFolder.remove(root) }
        let scratch = try Self.folder("scratch").appendingPathComponent("swift", isDirectory: true)
        defer { TemporaryFolder.remove(scratch.deletingLastPathComponent()) }
        for named in [missing, empty] {
            let installedResolvedSet = InstalledResolvedSet(environment: Self.environment(naming: named))
            do {
                _ = try PackageModel.load(
                    root: root,
                    scratchPath: scratch,
                    runner: ProcessRunner(),
                    toolchain: nil,
                    installedResolvedSet: installedResolvedSet,
                )
                Issue.record("the package loaded with \(named.path) named")
            }
            catch let failure as InstalledResolvedSet.Failure {
                #expect(failure.description.contains(named.path))
                #expect(failure.description.contains(InstalledResolvedSet.variable))
            }
            do {
                _ = try BuildServerClient(
                    configuration: .init(
                        packageRoot: root,
                        scratchPath: scratch,
                        resolutionAllowed: false,
                        installedResolvedSet: installedResolvedSet,
                    )
                )
                Issue.record("the build server started with \(named.path) named")
            }
            catch {
                #expect(error.step == .launch)
                #expect(error.description.contains(named.path))
            }
        }
        #expect(!FileManager.default.fileExists(atPath: scratch.path))
    }

    /*
     A set named, read or not, means the run is inside a job's sandbox, so SwiftPM's sandbox and the compiler's are
     off (#gcnmps2): `--disable-sandbox` for a test's own `swift build`, and `-disable-sandbox` on the driver's plan of a
     check's jobs and of an interface's emit, which hands it to every frontend, so a macro's plugin can start, and
     xcodebuild's manifest and plugin sandboxes for an Xcode root, whose home is then the folder it is handed
     (#k13mq0x). Unset or empty, none, and the plans are as they were.
     */
    @Test func aNamedSetTurnsOffEverySandboxAndNoneOtherwise() throws {
        let missing = try Self.folder("parent").appendingPathComponent("not-installed", isDirectory: true)
        defer { TemporaryFolder.remove(missing.deletingLastPathComponent()) }
        let home = URL(fileURLWithPath: "/scratch/xcode-home", isDirectory: true)
        let unset = [["PATH": "/usr/bin"], [InstalledResolvedSet.variable: ""]].map {
            InstalledResolvedSet(environment: $0)
        }
        let set = try Self.installedSet()
        defer { TemporaryFolder.remove(set) }
        let named = [set, missing].map {
            InstalledResolvedSet(environment: Self.environment(naming: $0))
        }
        for installedResolvedSet in unset {
            #expect(installedResolvedSet.swiftPackageSandboxOptions.isEmpty)
            #expect(installedResolvedSet.compilerSandboxOptions.isEmpty)
            #expect(installedResolvedSet.xcodebuildSandboxOptions.isEmpty)
            #expect(installedResolvedSet.xcodebuildEnvironment(home: home).isEmpty)
        }
        for installedResolvedSet in named {
            #expect(installedResolvedSet.swiftPackageSandboxOptions == ["--disable-sandbox"])
            #expect(installedResolvedSet.compilerSandboxOptions == ["-disable-sandbox"])
            #expect(
                installedResolvedSet.xcodebuildSandboxOptions == [
                    "-IDEPackageSupportDisableManifestSandbox=1", "OTHER_SWIFT_FLAGS=$(inherited) -disable-sandbox",
                ]
            )
            #expect(
                installedResolvedSet.xcodebuildEnvironment(home: home) == ["CFFIXED_USER_HOME": "/scratch/xcode-home"]
            )
        }

        let root = try Self.folder("module")
        defer { TemporaryFolder.remove(root) }
        try Self.write("let answer = 42\n", "Answer.swift", under: root)
        let swiftc = try FrontendCheck.toolchainExecutable(named: "swiftc")
        let arguments = ["-module-name", "Answer", root.appendingPathComponent("Answer.swift").path]
        for (installedResolvedSet, carried) in [(named[0], true), (unset[0], false)] {
            let jobs = try FrontendCheck(
                swiftc: swiftc,
                diagnosticsRoot: root,
                indexStorePath: root.appendingPathComponent("store", isDirectory: true),
                workingDirectory: root,
                installedResolvedSet: installedResolvedSet,
            )
            .plan(FrontendCheck.Module(name: "Answer", arguments: arguments))
            #expect(!jobs.isEmpty)
            #expect(jobs.allSatisfy { $0.plannedArguments.contains("-disable-sandbox") == carried })
            let emit = try InterfaceEmit(
                swiftc: swiftc,
                workingDirectory: root,
                installedResolvedSet: installedResolvedSet,
            )
            .plan(
                moduleName: "Answer",
                arguments: arguments,
                interface: root.appendingPathComponent("Answer.swiftmodule"),
                searchPaths: [],
            )
            #expect(emit.arguments.contains("-disable-sandbox") == carried)
        }
    }
}

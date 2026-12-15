import Foundation
import Testing

@testable import CohereSwift

/*
 SwiftPM's processes leave nothing behind a run (#m3rm9ze). `swift package describe`, `dump-package` and the build
 server each make a `TemporaryDirectory.XXXXXX` in their `TMPDIR` and never remove it, so they are handed the scratch's
 `tmp` (`ScratchRelocation`), one path every run, which the run empties as it ends. Each test runs the whole check for
 real, with the runner handed a folder the test owns as the `TMPDIR` of every other tool, and reads both folders.
 */
struct ScratchTemporaryDirectoryTests {
    /* A folder the test owns, handed to the runner, and the root a run checks, which the test removes itself. */
    struct Planted {
        var temporaryDirectory: URL
        var root: URL

        init(root: URL) throws {
            temporaryDirectory = TemporaryFolder.base
                .appendingPathComponent("cohere-swift-handed-\(UUID().uuidString)", isDirectory: true)
                .resolvingSymlinksInPath()
            try FileManager.default.createDirectory(at: temporaryDirectory, withIntermediateDirectories: true)
            self.root = root
        }

        var scratchTemporaryDirectory: URL {
            Pipeline.scratchPath(for: root).appendingPathComponent(ScratchRelocation.temporaryName, isDirectory: true)
        }

        /* One `--no-fix` run with the runner handed the test's folder: the types record's `build` words. */
        func run() async throws -> String {
            let options = try CommandOptions.parse(
                ["--contract", "\(ProgramVersion.contract)", "--root", root.path, "--no-fix"],
                workingDirectory: root,
            )
            var lines = Data()
            let writer = ContractWriter { lines.append($0) }
            _ = try await Pipeline(
                options: options,
                writer: writer,
                workingDirectory: root,
                runner: ProcessRunner(temporaryDirectory: temporaryDirectory),
            )
            .run()
            for line in lines.split(separator: UInt8(ascii: "\n")) {
                let record = try #require(try JSONSerialization.jsonObject(with: Data(line)) as? [String: Any])
                if record["kind"] as? String == "types" {
                    return record["build"] as? String ?? ""
                }
            }
            return ""
        }

        /* Every `TemporaryDirectory.*` left in either folder, by its path. */
        func leftOver() -> [String] {
            [temporaryDirectory, scratchTemporaryDirectory].flatMap { folder in
                ((try? FileManager.default.contentsOfDirectory(atPath: folder.path)) ?? [])
                    .filter { $0.hasPrefix("TemporaryDirectory.") }
                    .map { folder.appendingPathComponent($0).path }
            }
            .sorted()
        }

        func remove() {
            TemporaryFolder.remove(temporaryDirectory)
        }
    }

    /* The control's one function, its signature changed, so the next run starts the build server and prepares. */
    static let interfaceEdit = PipelineControlTests.cleanSource.replacingOccurrences(
        of: "func doubled() -> Int {\n        value * 2",
        with: "func doubled() -> Double {\n        Double(value) * 2",
    )

    /*
     A cold run, then an interface edit, the two that start SwiftPM: the cold run describes the package and checks it
     through the build server, the edit prepares again. Neither leaves a `TemporaryDirectory.*` in the folder the runner
     was handed or in the scratch's `tmp`. Red on 2026-12-15's main, the describe's folders left in the handed one, and
     under a run that does not empty the scratch's `tmp`, the build server's left there.
     */
    @Test func aColdRunAndAnInterfaceEditLeaveNoTemporaryDirectory() async throws {
        let package = try BuildInputSnapshotTests.Package()
        defer { TemporaryFolder.remove(package.root) }
        let planted = try Planted(root: package.root)
        defer { planted.remove() }
        let cold = try await planted.run()
        #expect(!cold.contains(TypesPhase.reusedWords), "a first run has nothing to reuse: \(cold)")
        #expect(planted.leftOver() == [], "after the cold run")
        try package.write(Self.interfaceEdit)
        let edited = try await planted.run()
        #expect(!edited.contains(TypesPhase.checkedInProcessWords), "the edit was not built: \(edited)")
        #expect(!edited.contains(TypesPhase.reusedWords), "the edit was not built: \(edited)")
        #expect(planted.leftOver() == [], "after the interface edit")
        #expect(
            FileManager.default.fileExists(atPath: planted.scratchTemporaryDirectory.path),
            "the scratch's tmp itself is kept",
        )
    }

    /* The control with a build-tool plugin applied to it, one that adds no command, so SwiftPM compiles it to ask. */
    static let pluginManifest = """
        // swift-tools-version:6.2
        import PackageDescription

        let package = Package(
            name: "Control",
            targets: [
                .plugin(name: "Stamp", capability: .buildTool()),
                .target(name: "Control", plugins: ["Stamp"]),
            ]
        )

        """

    static let pluginSource = """
        import PackagePlugin

        @main
        struct Stamp: BuildToolPlugin {
            func createBuildCommands(context: PluginContext, target: Target) throws -> [Command] {
                []
            }
        }

        """

    /*
     The `TMPDIR` SwiftPM is handed stays one path, so what it keys on its environment stays warm: the plugin the cold
     run compiled is not compiled again when an interface edit prepares, which a fresh folder each run would do, since
     SwiftPM keys a plugin's compile on every variable (`BuildServerClient.environment`). Red under a folder made fresh
     for each run's build server.
     */
    @Test func aBuildToolPluginIsCompiledOnceAcrossRuns() async throws {
        let package = try BuildInputSnapshotTests.Package(manifest: Self.pluginManifest)
        defer { TemporaryFolder.remove(package.root) }
        let planted = try Planted(root: package.root)
        defer { planted.remove() }
        try package.write(Self.pluginSource, at: "Plugins/Stamp/Stamp.swift")
        let compiled = "SwiftPM compiled 1 build-tool plugin to run them: Stamp"
        let cold = try await planted.run()
        #expect(cold.contains(compiled), "the control: the cold run compiled the plugin: \(cold)")
        try package.write(Self.interfaceEdit)
        let edited = try await planted.run()
        #expect(!edited.contains(TypesPhase.reusedWords), "the edit was not built: \(edited)")
        #expect(!edited.contains("SwiftPM compiled"), "the plugin was compiled again: \(edited)")
        #expect(planted.leftOver() == [])
    }

    /*
     An Xcode root's xcodebuild too: a build makes a `TemporaryDirectory.*` in its `TMPDIR` each time it computes a
     build description, so it is handed the scratch's `tmp`, and a cold run leaves none in either folder. Red under an
     xcodebuild handed the runner's `TMPDIR`.
     */
    @Test func anXcodeRootsBuildLeavesNoTemporaryDirectory() async throws {
        try XcodeProjectPipelineTests.requireXcodegen()
        let fixture = try XcodeProjectPipelineTests.fixture(counter: XcodeProjectPipelineTests.cleanCounter)
        defer { TemporaryFolder.remove(fixture.repository) }
        let planted = try Planted(root: fixture.root)
        defer { planted.remove() }
        let cold = try await planted.run()
        #expect(cold.hasPrefix("xcodebuild of 1 targets"), "the control: the run built: \(cold)")
        #expect(planted.leftOver() == [])
    }
}

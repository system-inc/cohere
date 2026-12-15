import Foundation
import Testing

@testable import CohereSwift

/*
 A run of the Swift driver leaves nothing in the `TMPDIR` it was handed (#m3rm9ze). The driver planning with
 `-driver-print-jobs`, or answering `swift --version`, makes a `TemporaryDirectory.XXXXXX` in its `TMPDIR` and never
 removes it, so each such run the check makes, the plans of its jobs and of an interface's emit and the toolchain's
 version, runs in a folder of its own that goes with the run. Each test hands the runner a folder it owns, runs the
 driver for real, a plan of a two-file module or the version, and reads the folder empty after.
 */
struct PlanningTemporaryDirectoryTests {
    /* A folder the test owns, made fresh, and a module of two files beside it, outside it. */
    struct Planted {
        var temporaryDirectory: URL
        var sources: URL
        var module: FrontendCheck.Module

        init() throws {
            let base = FileManager.default.temporaryDirectory
                .appendingPathComponent("cohere-swift-planning-\(UUID().uuidString)", isDirectory: true)
                .resolvingSymlinksInPath()
            temporaryDirectory = base.appendingPathComponent("handed", isDirectory: true)
            sources = base.appendingPathComponent("sources", isDirectory: true)
            try FileManager.default.createDirectory(at: temporaryDirectory, withIntermediateDirectories: true)
            try CheckFixture.write("func first() -> Int { 1 }\n", to: "First.swift", in: sources)
            try CheckFixture.write("func second() -> Int { first() }\n", to: "Second.swift", in: sources)
            module = FrontendCheck.Module(
                name: "Planned",
                arguments: [
                    "-module-name", "Planned", sources.appendingPathComponent("First.swift").path,
                    sources.appendingPathComponent("Second.swift").path,
                ],
            )
        }

        /* Everything the run left in the folder it was handed. */
        func leftOver() throws -> [String] {
            try FileManager.default.contentsOfDirectory(atPath: temporaryDirectory.path).sorted()
        }

        /* The folder holding both, removed so nothing the test made outlives it. */
        func remove() {
            do {
                try FileManager.default.removeItem(at: temporaryDirectory.deletingLastPathComponent())
            }
            catch {
                /* Already gone, which is what was wanted. */
            }
        }
    }

    @Test(.disabled("the planning TMPDIR is off until #mhb1zrj lands"))
    func planningAModulesJobsLeavesNothingInTheHandedTemporaryDirectory() throws {
        let planted = try Planted()
        defer { planted.remove() }
        let check = FrontendCheck(
            swiftc: try FrontendCheck.toolchainExecutable(named: "swiftc"),
            diagnosticsRoot: planted.sources,
            indexStorePath: planted.sources.appendingPathComponent("store", isDirectory: true),
            workingDirectory: planted.sources,
            runner: ProcessRunner(temporaryDirectory: planted.temporaryDirectory),
        )
        let jobs = try check.plan(planted.module)
        #expect(!jobs.isEmpty)
        let leftOver = try planted.leftOver()
        #expect(leftOver == [])
    }

    @Test(.disabled("the planning TMPDIR is off until #mhb1zrj lands"))
    func planningAnInterfacesEmitLeavesNothingInTheHandedTemporaryDirectory() throws {
        let planted = try Planted()
        defer { planted.remove() }
        let emit = InterfaceEmit(
            swiftc: try FrontendCheck.toolchainExecutable(named: "swiftc"),
            workingDirectory: planted.sources,
            runner: ProcessRunner(temporaryDirectory: planted.temporaryDirectory),
        )
        let job = try emit.plan(
            moduleName: planted.module.name,
            arguments: planted.module.arguments,
            interface: planted.sources.appendingPathComponent("Planned.swiftmodule"),
            searchPaths: [],
        )
        #expect(job.arguments.contains("-emit-module"))
        let leftOver = try planted.leftOver()
        #expect(leftOver == [])
    }

    @Test func askingTheToolchainsVersionLeavesNothingInTheHandedTemporaryDirectory() throws {
        let planted = try Planted()
        defer { planted.remove() }
        let output = ProgramVersion.askVersionOutput(
            runner: ProcessRunner(temporaryDirectory: planted.temporaryDirectory)
        )
        #expect(ProgramVersion.toolchainNamed(in: output) != nil)
        let leftOver = try planted.leftOver()
        #expect(leftOver == [])
    }
}

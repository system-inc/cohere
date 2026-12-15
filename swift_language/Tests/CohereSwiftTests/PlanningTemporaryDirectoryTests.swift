import Foundation
import Testing

@testable import CohereSwift

/*
 A run of the Swift driver leaves nothing in the `TMPDIR` it was handed (#m3rm9ze). The driver planning with
 `-driver-print-jobs`, or answering `swift --version`, makes a `TemporaryDirectory.XXXXXX` in its `TMPDIR` and never
 removes it, so each such run the check makes, a check's plans and jobs, an interface's plan and emit, and the
 toolchain's version, runs in a folder of its own that goes when the last of them has run. Each test hands the runner
 a folder it owns, runs the driver for real, a check of a two-file module, an emit or the version, and reads the
 folder empty after. The folder outlives the plan until its jobs have run (#mhb1zrj): a job naming a file its plan
 left in its `TMPDIR` finds it.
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

    @Test func checkingAModuleLeavesNothingInTheHandedTemporaryDirectory() throws {
        let planted = try Planted()
        defer { planted.remove() }
        let check = FrontendCheck(
            swiftc: try FrontendCheck.toolchainExecutable(named: "swiftc"),
            diagnosticsRoot: planted.sources,
            indexStorePath: planted.sources.appendingPathComponent("store", isDirectory: true),
            workingDirectory: planted.sources,
            runner: ProcessRunner(temporaryDirectory: planted.temporaryDirectory),
        )
        let outcome = try check.check([planted.module])
        #expect(outcome.records.count == 2)
        #expect(outcome.failedJobs == [])
        let leftOver = try planted.leftOver()
        #expect(leftOver == [])
    }

    @Test func planningAndRunningAnInterfacesEmitLeavesNothingInTheHandedTemporaryDirectory() throws {
        let planted = try Planted()
        defer { planted.remove() }
        let own = try ProcessRunner(temporaryDirectory: planted.temporaryDirectory).ownTemporaryDirectory()
        do {
            defer { own.remove() }
            let emit = InterfaceEmit(
                swiftc: try FrontendCheck.toolchainExecutable(named: "swiftc"),
                workingDirectory: planted.sources,
                runner: own.runner,
            )
            let planned = try emit.planned(
                moduleName: planted.module.name,
                arguments: planted.module.arguments,
                into: planted.sources.appendingPathComponent("interface", isDirectory: true),
                searchPaths: [],
            )
            #expect(planned.job.arguments.contains("-emit-module"))
            try emit.run(planned)
        }
        let leftOver = try planted.leftOver()
        #expect(leftOver == [])
    }

    /*
     A driver whose plan names a file it left in its `TMPDIR`, as a batch's supplementary output map or a file list
     is, and a frontend that fails when that file is gone. The fakes stand in for the real driver so the check's
     timing is what is tested: a folder removed once planning returns fails the job, one kept until the jobs have run
     lets it finish with a record for its file (#mhb1zrj).
     */
    @Test func aJobFindsTheFileItsPlanLeftInTheTemporaryDirectory() throws {
        let planted = try Planted()
        defer { planted.remove() }
        let tools = planted.temporaryDirectory.deletingLastPathComponent().appendingPathComponent("tools")
        let frontend = tools.appendingPathComponent("frontend").path
        try CheckFixture.write(
            """
            #!/bin/sh
            mkdir -p "$TMPDIR/TemporaryDirectory.fake"
            echo planned > "$TMPDIR/TemporaryDirectory.fake/supplementaryOutputs-1"
            echo "\(frontend) -frontend -typecheck -primary-file \(planted.module.sources[0]) \
            -supplementary-output-file-map $TMPDIR/TemporaryDirectory.fake/supplementaryOutputs-1"

            """,
            to: "swiftc",
            in: tools,
        )
        try CheckFixture.write(
            """
            #!/bin/sh
            while [ $# -gt 0 ]; do
                if [ "$1" = -supplementary-output-file-map ]; then test -f "$2" || exit 3; fi
                shift
            done

            """,
            to: "frontend",
            in: tools,
        )
        for tool in ["swiftc", "frontend"] {
            try FileManager.default.setAttributes(
                [.posixPermissions: 0o755],
                ofItemAtPath: tools.appendingPathComponent(tool).path,
            )
        }
        let check = FrontendCheck(
            swiftc: tools.appendingPathComponent("swiftc").path,
            diagnosticsRoot: planted.sources,
            indexStorePath: planted.sources.appendingPathComponent("store", isDirectory: true),
            workingDirectory: planted.sources,
            runner: ProcessRunner(temporaryDirectory: planted.temporaryDirectory),
            parallelism: 1,
        )
        let outcome = try check.check([planted.module])
        #expect(outcome.failedJobs == [])
        #expect(outcome.records.map(\.file) == [planted.module.sources[0]])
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

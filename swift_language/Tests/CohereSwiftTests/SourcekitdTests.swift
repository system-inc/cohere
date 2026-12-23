import Foundation
import Synchronization
import Testing

@testable import CohereSwift

/*
 The session against the toolchain's real sourcekitd, so the hand-declared C layouts are proven against the
 library rather than against each other. Every direction a session could be quietly wrong in: a clean
 module must come back empty, an injected error and a warning must come back placed where `.dia` places
 them, a name declared in another file of the module must resolve (or the session is checking files
 alone), and expression types must be real types, or a typed rule asking them would judge nothing.

 Serialized, although the session locks each question itself, so a failure here reads as the session's own
 rather than as two tests' requests interleaving.
 */
@Suite(.serialized)
struct SourcekitdTests {
    /*
     A two-file module on disk: `Shape.swift` declares a type and `Use.swift` uses it, in `directory`, which the test
     removes.
     */
    static func module(use: String) throws -> (directory: URL, use: String, arguments: [String]) {
        let directory = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-sourcekitd-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        let shape = directory.appendingPathComponent("Shape.swift")
        try "struct Shape {\n    var sides: Int\n}\n".write(to: shape, atomically: true, encoding: .utf8)
        let useFile = directory.appendingPathComponent("Use.swift")
        try use.write(to: useFile, atomically: true, encoding: .utf8)
        let sdk = try ProcessRunner().run("xcrun", ["--show-sdk-path"], in: directory)
        let sdkPath = String(decoding: sdk.standardOutput, as: UTF8.self).trimmingCharacters(
            in: .whitespacesAndNewlines
        )
        let arguments = [
            "-module-name", "Subject", "-parse-as-library", "-swift-version", "6", "-sdk", sdkPath,
            shape.resolvingSymlinksInPath().path, useFile.resolvingSymlinksInPath().path,
        ]
        return (directory, useFile.resolvingSymlinksInPath().path, arguments)
    }

    static func session() throws -> Sourcekitd {
        try Sourcekitd.shared()
    }

    @Test func aCleanFileThatUsesItsModuleIsEmpty() throws {
        let module = try Self.module(use: "func triangle() -> Shape {\n    Shape(sides: 3)\n}\n")
        defer { TemporaryFolder.remove(module.directory) }
        #expect(try Self.session().diagnostics(file: module.use, arguments: module.arguments).isEmpty)
    }

    /*
     An answer with no diagnostics key is a failure that names the question, never a clean file, whose answer holds the
     key with nothing in it. Red with the key optional: the first reads as no diagnostics.
     */
    @Test func anAnswerWithoutItsDiagnosticsIsAFailure() throws {
        let kind = "source.request.diagnostics"
        let failure = #expect(throws: Sourcekitd.Failure.self) {
            let _: Sourcekitd.DiagnosticsResponse = try Sourcekitd.read(Data("{}".utf8), answering: kind)
        }
        #expect(failure?.description.contains("sourcekitd's answer to \(kind) could not be read") == true)
        let clean: Sourcekitd.DiagnosticsResponse = try Sourcekitd.read(
            Data(#"{"key.diagnostics": []}"#.utf8),
            answering: kind,
        )
        #expect(clean.diagnostics.isEmpty)
    }

    /*
     Tasks that block every thread Swift shares among tasks, as many as the machine has cores, until they are let go,
     and one more that only says it ran. While that one has not, no shared thread is free: these tasks hold each one, or
     another test does and these are ahead of it in line. So the pool is known to be full whoever filled it.
     */
    final class BlockedThreads: Sendable {
        private let count = ProcessInfo.processInfo.activeProcessorCount
        private let arrived = DispatchSemaphore(value: 0)
        private let gate = DispatchSemaphore(value: 0)
        private let oneMoreRan = Mutex(false)

        /* False once a task that came after the blocking ones found a thread. */
        var allBlocked: Bool { oneMoreRan.withLock { !$0 } }

        /* Starts the tasks, and waits at most two seconds for each to take a thread: the rest are in line. */
        func block() {
            for _ in 0..<count {
                Task.detached(priority: .medium) { [self] in holdThread() }
            }
            Task.detached(priority: .medium) { [self] in oneMoreRan.withLock { $0 = true } }
            let deadline = DispatchTime.now() + .seconds(2)
            for _ in 0..<count where arrived.wait(timeout: deadline) == .timedOut {
                return
            }
        }

        private func holdThread() {
            arrived.signal()
            gate.wait()
        }

        func release() {
            for _ in 0..<count {
                gate.signal()
            }
        }
    }

    /*
     The session answers while every shared thread is blocked. Asked at the default priority it never did, and the tests
     waiting on it never ended: the suite stopped on a 12-core Mac and on a 4-core one (#zrjz4na). The steps run on
     threads of their own, since the shared ones are what is blocked, and the wait is bounded, so without its queue the
     session fails this test and stops no other. Red under: `answer(to:)` sending the request itself.
     */
    @Test func anAnswerComesWhileEverySharedThreadIsBlocked() async throws {
        let module = try Self.module(use: "func triangle() -> Shape {\n    Shape(sides: 3)\n}\n")
        defer { TemporaryFolder.remove(module.directory) }
        let session = try Self.session()
        try await withTaskExecutorPreference(CheckProofTests.OwnThreadExecutor()) {
            try Self.expectAnAnswer(from: session, of: module.use, arguments: module.arguments)
        }
    }

    private static func expectAnAnswer(from session: Sourcekitd, of file: String, arguments: [String]) throws {
        let threads = BlockedThreads()
        threads.block()
        let ended = DispatchSemaphore(value: 0)
        let answer = BackgroundWork(label: "cohere-swift.tests.blocked-threads") {
            defer { ended.signal() }
            return try session.diagnostics(file: file, arguments: arguments)
        }
        /* Two minutes, since other tests' questions may be in line first: it bounds a stuck session, not a slow one. */
        let answeredInTime = ended.wait(timeout: .now() + .seconds(120)) == .success
        let allBlocked = threads.allBlocked
        /* Let go before anything is judged, so a session that did not answer can, and the test ends. */
        threads.release()
        #expect(allBlocked, "a shared thread was free before the answer came, so this showed nothing")
        /* Required, since reading the answer waits for it with no limit. */
        try #require(answeredInTime, "sourcekitd gave no answer in 120s with every shared thread blocked")
        #expect(try answer.value().isEmpty)
    }

    @Test func anInjectedErrorComesBackAtItsLine() throws {
        let module = try Self.module(use: "func triangle() -> Shape {\n    Shape(sides: 3)\n}\n")
        defer { TemporaryFolder.remove(module.directory) }
        let injected = "func triangle() -> Shape {\n    Shape(sides: 3)\n}\nlet broken: Int = \"nope\"\n"
        let diagnostics = try Self.session().diagnostics(file: module.use, arguments: module.arguments, text: injected)
        #expect(diagnostics.map(\.findingSeverity) == [.error])
        #expect(diagnostics.first?.line == 4)
        #expect(diagnostics.first?.message.contains("cannot convert") == true)
    }

    /* The `.dia` test's warning, at the `.dia` test's position, so the two readers place a diagnostic the same way. */
    @Test func aWarningCarriesItsPositionAndGroupLink() throws {
        let module = try Self.module(use: SerializedDiagnosticsReaderTests.warningSource)
        defer { TemporaryFolder.remove(module.directory) }
        let diagnostics = try Self.session().diagnostics(file: module.use, arguments: module.arguments)
        #expect(diagnostics.map(\.findingSeverity) == [.warning])
        #expect(diagnostics.first?.line == 3)
        #expect(diagnostics.first?.column == 5)
        /* Spelled as each toolchain's records spell it, `no-usage` on 6.3 (`SerializedDiagnosticsReaderTests.warningSource`). */
        #expect(diagnostics.first.map { TypesOracle.pascalCase(TypesOracle.group(of: $0)) } == "NoUsage")
    }

    /* Without the module's other file, `Shape` would not resolve: the session must check a file in its module. */
    @Test func aNameFromAnotherFileOfTheModuleResolves() throws {
        let module = try Self.module(use: "let square = Shape(sides: 4)\n")
        defer { TemporaryFolder.remove(module.directory) }
        let alone = module.arguments.filter { !$0.hasSuffix("Shape.swift") }
        #expect(try Self.session().diagnostics(file: module.use, arguments: module.arguments).isEmpty)
        #expect(
            try Self.session().diagnostics(file: module.use, arguments: alone).contains { $0.message.contains("Shape") }
        )
    }

    @Test func expressionTypesAreTheCompilersTypes() throws {
        let source = "let names = [\"a\", \"b\"]\nlet total = names.count\n"
        let module = try Self.module(use: source)
        defer { TemporaryFolder.remove(module.directory) }
        let types = try Self.session().expressionTypes(file: module.use, arguments: module.arguments)
        let utf8 = Array(source.utf8)
        func type(of spelled: String) -> String? {
            types.first { String(decoding: utf8[$0.offset..<$0.offset + $0.length], as: UTF8.self) == spelled }?.type
        }
        #expect(type(of: "[\"a\", \"b\"]") == "[String]")
        #expect(type(of: "names.count") == "Int")
    }

    /*
     The record sourcekitd writes from the AST its diagnostics built names the same names the check's record does,
     for every Swift file of the check's fixture, a C module's import, string interpolation and a `@testable import`
     among them. A record's name is a hash of every symbol, occurrence and relation it holds, so the same name is the
     same record: lint reads one file's names alike whichever path answered for it. Red under an index request that
     records what the build does not, `key.include_locals` among them.
     */
    @Test func aRecordFromTheDiagnosticsCheckIsTheChecksOwnRecord() throws {
        let root = try CheckFixture.package()
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        let checked = try CheckFixture.check(root, scratch: scratch)
        try #require(checked.swift.failedJobs.isEmpty, "the fixture must check: \(checked.swift.failedJobs)")
        let library = try IndexStore.toolchainLibraryPath()
        let checkStore = try IndexStore(
            libraryPath: library,
            storePath: IndexStore.storePath(layout: .check(scratchPath: scratch)),
        )
        let commands = try CompileCommands.read(layout: .check(scratchPath: scratch))
        let files = CheckFixture.ownedFiles(root).filter { $0.url.pathExtension == "swift" }.map(\.url)
        try #require(files.count == 4, "\(files)")
        let answers = scratch.appendingPathComponent("answers-index", isDirectory: true)
        for (position, file) in files.enumerated() {
            let command = try #require(commands.command(for: file), "the check kept no command for \(file.path)")
            let path = file.resolvingSymlinksInPath().path
            let text = try String(contentsOf: file, encoding: .utf8)
            let answer = try Self.session().diagnostics(
                file: path,
                arguments: command.arguments,
                text: text,
                indexingInto: answers,
                unitOutputPath: "/answers/\(position).o",
            )
            #expect(answer.indexFailure == nil, "\(answer.indexFailure.map(\.description) ?? "")")
        }
        let answerStore = try IndexStore(libraryPath: library, storePath: answers)
        let checkRecords = IndexStore.freshRecords(of: files, in: [checkStore]).map { $0.first?.record }
        let answerRecords = IndexStore.freshRecords(of: files, in: [answerStore]).map { $0.first?.record }
        #expect(checkRecords.allSatisfy { $0 != nil }, "the control: the check recorded every file: \(checkRecords)")
        #expect(answerRecords == checkRecords)
        let units = try FileManager.default.contentsOfDirectory(
            atPath: answers.appendingPathComponent("v5/units").path
        )
        #expect(units.count == files.count, "the store holds more than the asked files' units: \(units)")
    }
}

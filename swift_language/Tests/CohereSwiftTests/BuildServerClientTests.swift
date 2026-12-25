import Foundation
import Testing

@testable import CohereSwift

/*
 The build server client speaks to SwiftPM's real `swift package experimental-build-server`: it learns every target's
 arguments, prepares the dependency modules into the run's own scratch and nowhere else, and fails by step.
 Serialized, because each starts a server, and several at once only slow each other.
 */
@Suite(.serialized)
struct BuildServerClientTests {
    /* A message split anywhere across reads comes out whole, and two in one read come out one at a time. */
    @Test func theFramerFollowsMessagesAcrossReads() throws {
        let first = #"{"jsonrpc":"2.0","id":1,"result":{}}"#
        let second = #"{"jsonrpc":"2.0","method":"build/logMessage","params":{"message":"hi"}}"#
        let stream = Data(
            "Content-Length: \(first.utf8.count)\r\n\r\n\(first)Content-Length: \(second.utf8.count)\r\n\r\n\(second)"
                .utf8
        )
        var framer = BuildServerClient.MessageFramer()
        var bodies: [String] = []
        for start in stride(from: 0, to: stream.count, by: 7) {
            framer.append(stream[start..<min(start + 7, stream.count)])
            while let body = try framer.next() {
                bodies.append(String(decoding: body, as: UTF8.self))
            }
        }
        #expect(bodies == [first, second])

        var headless = BuildServerClient.MessageFramer()
        headless.append(Data("X-Other: 1\r\n\r\n{}".utf8))
        #expect(throws: BuildServerClient.MessageFramer.FramingError.self) { try headless.next() }
    }

    /*
     Prepare's log names each host tool it linked, timed from the first message that names it. A partial link of a
     library's objects (`Link ArgumentParser.o`) is part of a tool, not one, and a tool linked twice is counted once.
     The words are the ones measured on a large project, mlx-swift's `encuda`.
     */
    @Test func prepareNamesTheToolsItLinked() {
        let start = Date()
        let log: [(arrived: Date, message: String)] = [
            (start, "Write encuda-OutputFileMap.json (arm64)"),
            (start.addingTimeInterval(1), "Link ArgumentParser.o (arm64)"),
            (start.addingTimeInterval(2), "Compiling encuda-compile.swift, encuda.swift"),
            (start.addingTimeInterval(9.75), "Link encuda (arm64)"),
            (start.addingTimeInterval(10), "Link encuda (arm64)"),
        ]
        #expect(BuildServerClient.toolsBuilt(in: log) == [.init(name: "encuda", seconds: 9.75)])
        #expect(BuildServerClient.toolsBuilt(in: [(start, "Compiling Count.swift, Welcome.swift")]).isEmpty)
    }

    /*
     Two runs of one check hand the server the same environment, so SwiftPM's key for a build-tool plugin's compile,
     which hashes every variable, holds between them: cohere's own variables are left out, the yield file and the
     resolving pid among them, which the driver makes new each run, and so is `OLDPWD`. `PWD` is the folder the
     server runs in, Swift Build is told to write each build description before it reports it, and everything else
     passes through as it was.
     */
    @Test func theServerEnvironmentHoldsBetweenRuns() {
        let root = URL(fileURLWithPath: "/work/Package", isDirectory: true)
        let first = BuildServerClient.environment(
            inheriting: [
                "PATH": "/usr/bin", "HOME": "/Users/someone", "DEVELOPER_DIR": "/Applications/Xcode.app",
                "COHERE_PROJECT_YIELD": "/tmp/cohere-yield-1/yield-2.json", "COHERE_SWIFT_RESOLVED_BY": "29427",
                "PWD": "/work", "OLDPWD": "/elsewhere",
            ],
            workingDirectory: root,
        )
        let second = BuildServerClient.environment(
            inheriting: [
                "PATH": "/usr/bin", "HOME": "/Users/someone", "DEVELOPER_DIR": "/Applications/Xcode.app",
                "COHERE_PROJECT_YIELD": "/tmp/cohere-yield-3/yield-4.json", "COHERE_SWIFT_RESOLVED_BY": "32788",
                "PWD": "/work/Sources", "OLDPWD": "/another",
            ],
            workingDirectory: root,
        )
        #expect(first == second)
        #expect(
            first == [
                "PATH": "/usr/bin", "HOME": "/Users/someone", "DEVELOPER_DIR": "/Applications/Xcode.app",
                "PWD": "/work/Package", "UseSynchronousBuildDescriptionSerialization": "YES",
            ]
        )
    }

    /*
     A build description is on disk before the server reports it (#d1ynmrt). Swift Build's copy in memory is turned off
     for these sessions, as memory pressure turns it off for a loaded machine's, so `workspace/buildTargets` reads every
     description from disk; three sessions in a row each list the fixture's targets. Red under: the server's environment
     without `UseSynchronousBuildDescriptionSerialization`, which failed 34 of 36 such sessions with "No such file or
     directory (2)".
     */
    @Test func aDescriptionReadFromDiskIsThereWhenTheServerNamesIt() throws {
        let root = try CheckFixture.package()
        defer { TemporaryFolder.remove(root) }
        var inherited = ProcessInfo.processInfo.environment
        inherited["BuildDescriptionInMemoryCacheSize"] = "0"
        for _ in 0..<3 {
            let scratch = CheckFixture.scratch()
            defer { TemporaryFolder.remove(scratch) }
            var configuration = BuildServerClient.Configuration(
                packageRoot: root,
                scratchPath: scratch,
                resolutionAllowed: false,
            )
            configuration.inherited = inherited
            let description = try BuildServerClient.describe(configuration: configuration, prepare: { _ in [] })
            #expect(
                Set(description.targets.map(\.displayName)) == ["CCore", "Core", "Feature", "FeatureTests-product"]
            )
        }
    }

    /* How one toolchain's `swift package experimental-build-server` behaved when asked, recorded from it. */
    struct RecordedToolchain: Sendable, CustomTestStringConvertible {
        var version: String
        /* What it wrote on standard error before exiting 64 when no build system was named; nil when it answered anyway. */
        var refusalWithoutBuildSystem: String?
        /* The folders its `build/initialize` answer named, relative to the scratch. */
        var indexDatabase: String
        var indexStore: String

        var testDescription: String { "Swift \(version)" }
    }

    /*
     Recorded 2026-12-22: 6.3.3 on GitHub's macos-26-intel (Xcode 26.6, run 51128843986), 6.4.4 on an arm64 Mac. 6.3
     defaults to the native build system, and names the folders one level deeper than 6.4 does.
     */
    static let recordedToolchains = [
        RecordedToolchain(
            version: "6.3.3",
            refusalWithoutBuildSystem: "error: Build server requires --build-system swiftbuild",
            indexDatabase: "out/Products/Debug",
            indexStore: "out/Products/index-store",
        ),
        RecordedToolchain(
            version: "6.4.4",
            refusalWithoutBuildSystem: nil,
            indexDatabase: "out",
            indexStore: "index-store",
        ),
    ]

    /*
     The server starts and answers on every toolchain cohere-swift supports, whichever one this machine has: a stand-in
     `swift` refuses and answers as each was recorded to. Red under the launch that names no build system, on 6.3.3
     alone, which no real server on a 6.4 machine shows.
     */
    @Test(arguments: recordedToolchains)
    func theServerStartsOnEachRecordedToolchain(toolchain: RecordedToolchain) throws {
        let refusal = toolchain.refusalWithoutBuildSystem.map { words in
            """
            case " $* " in
                *" --build-system swiftbuild "*) ;;
                *) echo "\(words)" >&2; exit 64 ;;
            esac
            """
        }
        let (folder, configuration) = try Self.standIn(for: toolchain, first: refusal ?? "")
        defer { TemporaryFolder.remove(folder) }
        let scratch = configuration.scratchPath
        let locations = try BuildServerClient(configuration: configuration).initialize()
        #expect(locations.outputPath.path == scratch.appendingPathComponent(toolchain.indexDatabase).path)
        #expect(locations.indexStorePath.path == scratch.appendingPathComponent(toolchain.indexStore).path)
    }

    /*
     A session on a stand-in `swift`, first on its `PATH`, that runs the shell lines `first`, answers `build/initialize`
     as the toolchain was recorded to and the requests after it with `answers` in their order, then reads until its input
     closes, as a server waits. All of it is in `folder`, which the test removes.
     */
    static func standIn(
        for toolchain: RecordedToolchain,
        first: String,
        answers: [String] = [],
    ) throws -> (folder: URL, configuration: BuildServerClient.Configuration) {
        let folder = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-recorded-\(UUID().uuidString)",
            isDirectory: true,
        )
        let scratch = folder.appendingPathComponent("scratch", isDirectory: true)
        let tools = folder.appendingPathComponent("tools", isDirectory: true)
        for directory in [scratch, tools] {
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        }
        let locations = """
            "result":{"displayName":"SwiftPM Build Server","version":"\(toolchain.version)",\
            "bspVersion":"2.2.0","capabilities":{},"dataKind":"sourceKit","data":{"prepareProvider":true,\
            "outputPathsProvider":true,"sourceKitOptionsProvider":true,"watchers":[],\
            "indexDatabasePath":"\(scratch.path)/\(toolchain.indexDatabase)",\
            "indexStorePath":"\(scratch.path)/\(toolchain.indexStore)"}}
            """
        /* The client numbers its requests from 1 and keeps an answer until it asks, so all may come at once. */
        let framed = ([locations] + answers).enumerated().map { index, answer in
            let body = #"{"jsonrpc":"2.0","id":\#(index + 1),\#(answer)}"#
            return "Content-Length: \(body.utf8.count)\r\n\r\n\(body)"
        }
        try Data(framed.joined().utf8).write(to: tools.appendingPathComponent("answers"))
        let script = """
            #!/bin/sh
            \(first)
            read -r header
            /bin/cat "\(tools.path)/answers"
            exec /bin/cat > /dev/null
            """
        let swift = tools.appendingPathComponent("swift")
        try Data(script.utf8).write(to: swift)
        try FileManager.default.setAttributes([.posixPermissions: 0o755], ofItemAtPath: swift.path)

        var configuration = BuildServerClient.Configuration(
            packageRoot: folder,
            scratchPath: scratch,
            resolutionAllowed: false,
        )
        configuration.inherited = ["PATH": tools.path]
        configuration.timeouts.request = 30
        return (folder, configuration)
    }

    /*
     A package that cannot be resolved says why on every toolchain: 6.4 answers `workspace/buildTargets` with the
     manifest alone and 6.3 with an error, and SwiftPM's own words are on standard error on both. The types phase finds
     the repair by those words, so without them a person was told "No build description" and nothing to do (#esapaab).
     Recorded 2026-12-23 on 6.3.3 (run 51300064657) and 6.4.4.
     */
    @Test(arguments: recordedToolchains)
    func anUnresolvablePackageSaysWhyOnEachRecordedToolchain(toolchain: RecordedToolchain) throws {
        let refused = "error: a resolved file is required when automatic dependency resolution is disabled"
        let answer =
            toolchain.version == "6.3.3"
            ? #""error":{"code":-32001,"message":"No build description"}"#
            : #""result":{"targets":[{"id":{"uri":"swift-package-manifest:///"},"tags":["not-buildable"],"dependencies":[]}]}"#
        let attempt = [#""result":{}"#, answer]
        let (folder, configuration) = try Self.standIn(
            for: toolchain,
            first: "echo \"\(refused)\" >&2",
            answers: attempt + attempt + attempt,
        )
        defer { TemporaryFolder.remove(folder) }
        let client = try BuildServerClient(configuration: configuration)
        _ = try client.initialize()
        try client.waitForUpdates()

        let failure = try #require(throws: BuildServerClient.Failure.self) { try client.buildTargets() }

        #expect(failure.step == .buildTargets)
        #expect(failure.description.contains(refused), "\(failure)")
        if toolchain.version == "6.3.3" {
            #expect(failure.description.contains("error -32001: No build description"), "\(failure)")
        }
    }

    /* A location is inside the scratch whether or not it exists yet, and whichever spelling of a linked folder each uses. */
    @Test func aLocationIsJudgedInsideTheScratchThroughLinks() {
        let scratch = URL(fileURLWithPath: "/var/folders/scratch")
        #expect(BuildServerClient.isInside(URL(fileURLWithPath: "/var/folders/scratch/index-store"), scratch))
        #expect(BuildServerClient.isInside(URL(fileURLWithPath: "/private/var/folders/scratch/out"), scratch))
        #expect(!BuildServerClient.isInside(URL(fileURLWithPath: "/var/folders/elsewhere/out"), scratch))
        #expect(!BuildServerClient.isInside(URL(fileURLWithPath: "/var/folders/scratch"), scratch))
    }

    /*
     The whole session on the fixture: every buildable target with its files, one set of arguments per target and
     language, the dependency modules prepared under the run's scratch, and nothing written into the package.
     */
    @Test func aSessionDescribesAndPreparesIntoTheScratchOnly() throws {
        let root = try CheckFixture.package()
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        let description = try BuildServerClient.describe(
            configuration: .init(packageRoot: root, scratchPath: scratch, resolutionAllowed: false)
        )

        #expect(BuildServerClient.isInside(description.outputPath, scratch))
        #expect(BuildServerClient.isInside(description.indexStorePath, scratch))
        #expect(Set(description.targets.map(\.displayName)) == ["CCore", "Core", "Feature", "FeatureTests-product"])

        let swiftModules = FrontendCheck.modules(from: description.options).map(\.name).sorted()
        #expect(swiftModules == ["Core", "Feature", "FeatureTests"])
        let feature = try #require(FrontendCheck.modules(from: description.options).first { $0.name == "Feature" })
        #expect(
            feature.sources.map { URL(fileURLWithPath: $0).lastPathComponent }.sorted() == [
                "Count.swift", "Welcome.swift",
            ]
        )

        let cOptions = try #require(description.options.first { $0.language == "c" })
        #expect(cOptions.target.displayName == "CCore")
        #expect(cOptions.arguments.contains(cOptions.askedFile.path))

        /* Under the folder the server names, which is the scratch's `out` on 6.4 and one inside it on 6.3 (`recordedToolchains`). */
        let products = description.outputPath.appendingPathComponent("Products/Debug", isDirectory: true)
        for module in ["Core", "Feature"] {
            #expect(
                FileManager.default.fileExists(atPath: products.appendingPathComponent("\(module).swiftmodule").path),
                "prepare left no \(module).swiftmodule under \(products.path)",
            )
        }
        let packageEntries = try FileManager.default.contentsOfDirectory(atPath: root.path).sorted()
        #expect(packageEntries == ["Package.swift", "Sources", "Tests"])
    }

    /* A request the server answers with an error fails as its step, with the server's code and words. */
    @Test func aServerErrorNamesItsStep() throws {
        let root = try CheckFixture.package()
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        let client = try BuildServerClient(
            configuration: .init(packageRoot: root, scratchPath: scratch, resolutionAllowed: false)
        )
        _ = try client.initialize()
        try client.waitForUpdates()
        let bogus = BuildServerClient.Target(
            identifier: "swift-build://configured-target?configuredTargetGUID=bogus&targetGUID=bogus",
            displayName: "Bogus",
            tags: [],
            dependencies: [],
        )
        let failure = try #require(throws: BuildServerClient.Failure.self) { try client.prepare([bogus]) }
        #expect(failure.step == .prepare)
        guard case .serverError(let code, let message) = failure.reason else {
            Issue.record("a server error came back as \(failure.reason)")
            return
        }
        #expect(code == -32001)
        #expect(message.contains("bogus"))
        #expect(failure.description.hasPrefix("the build server's buildTarget/prepare answered with error -32001"))
        try client.shutdown()
    }

    /* A server that says nothing in time fails as the step it was asked. */
    @Test func aTimeoutNamesItsStep() throws {
        let root = try CheckFixture.package()
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        var configuration = BuildServerClient.Configuration(
            packageRoot: root,
            scratchPath: scratch,
            resolutionAllowed: false,
        )
        configuration.timeouts.request = 0.001
        let client = try BuildServerClient(configuration: configuration)
        let failure = try #require(throws: BuildServerClient.Failure.self) { try client.initialize() }
        #expect(failure.step == .initialize)
        #expect(failure.reason == .timedOut(seconds: 0.001))
    }

    /* A server that exits before answering fails as the step it was asked, with what it said on its way out. */
    @Test func aServerThatExitsNamesItsStep() throws {
        let missing = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-no-package-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: missing, withIntermediateDirectories: true)
        defer { TemporaryFolder.remove(missing) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        let client = try BuildServerClient(
            configuration: .init(packageRoot: missing, scratchPath: scratch, resolutionAllowed: false)
        )
        let failure = try #require(throws: BuildServerClient.Failure.self) { try client.initialize() }
        #expect(failure.step == .initialize)
        guard case .serverExited(let standardError) = failure.reason else {
            Issue.record("a server that exited came back as \(failure.reason)")
            return
        }
        #expect(standardError.contains("Package.swift"))
    }

    /* `--triple` and `--sdk` reach the server, so an iOS package's arguments target iOS against the iOS SDK. Needs Xcode's iOS SDK. */
    @Test func aTripleAndSdkReachTheArguments() throws {
        try PlatformPackagePipelineTests.requireIosSdk()
        let sdk = String(
            decoding: try ProcessRunner().run(
                "xcrun",
                ["--sdk", "iphoneos", "--show-sdk-path"],
                in: FileManager.default.temporaryDirectory,
            )
            .standardOutput,
            as: UTF8.self,
        )
        .trimmingCharacters(in: .whitespacesAndNewlines)
        let root = try CheckFixture.package()
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        let client = try BuildServerClient(
            configuration: .init(
                packageRoot: root,
                scratchPath: scratch,
                triple: "arm64-apple-ios18.0",
                sdk: sdk,
                resolutionAllowed: false,
            )
        )
        _ = try client.initialize()
        try client.waitForUpdates()
        let options = try client.sourceKitOptions(for: client.sources(of: client.buildTargets()))
        try client.shutdown()
        let core = try #require(FrontendCheck.modules(from: options).first { $0.name == "Core" })
        let target = try #require(core.arguments.firstIndex(of: "-target"))
        /* 6.3 spells the version it was given with a patch number, the same target to the compiler. */
        #expect(["arm64-apple-ios18.0", "arm64-apple-ios18.0.0"].contains(core.arguments[target + 1]))
        let sdkFlag = try #require(core.arguments.firstIndex(of: "-sdk"))
        #expect(core.arguments[sdkFlag + 1].contains("iPhoneOS"))
    }
}

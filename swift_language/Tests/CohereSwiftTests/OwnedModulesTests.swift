import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 Which modules of an Xcode project are ours, told from what its builds left: a real index store, written by the
 compiler as an xcodebuild has it written, and a task store in the build system's own encoding. The builds here never
 run xcodebuild, so what each toolchain leaves, and what a project turns off, can be shown on any Mac.
 */
struct OwnedModulesTests {
    /* An Xcode project's derived data and its files of ours, in a folder the test removes. */
    struct Project {
        var directory: URL
        var files: [FileSet.OwnedFile] = []

        var derivedData: URL { directory.appendingPathComponent("xcode-build", isDirectory: true) }
        var layouts: [BuildLayout] {
            [.xcode(derivedData: derivedData), .check(scratchPath: directory.appendingPathComponent("scripts"))]
        }

        init() throws {
            directory = TemporaryFolder.base.appendingPathComponent(
                "cohere-swift-owned-modules-\(UUID().uuidString)",
                isDirectory: true,
            )
            try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        }

        /* A target's one file, named for the target. */
        mutating func add(target: String) throws -> URL {
            let file = directory.appendingPathComponent("\(target).swift")
            try "public enum \(target)Mode { case one }\n".write(to: file, atomically: true, encoding: .utf8)
            files.append(FileSet.OwnedFile(url: file, targetName: target, targetKind: "application"))
            return file
        }

        /* The file compiled into `module` with the index an xcodebuild has the compiler write. */
        func index(_ file: URL, module: String) throws {
            let result = try ProcessRunner().run(
                "xcrun",
                [
                    "swiftc", "-c", "-parse-as-library", "-module-name", module, "-index-store-path",
                    IndexStore.storePath(layout: .xcode(derivedData: derivedData)).path, "-o",
                    directory.appendingPathComponent("\(module).o").path, file.path,
                ],
                in: directory,
            )
            try #require(result.succeeded, "the fixture file must compile: \(result.standardError)")
        }

        /* A build description holding the file's compile into `module`. */
        func describe(_ file: URL, module: String) throws {
            let list = directory.appendingPathComponent("\(module).SwiftFileList")
            try "\(file.path)\n".write(to: list, atomically: true, encoding: .utf8)
            try CompileCommandsTests.writeBuildDescription(
                CompileCommandsTests.array([
                    "builtin-SwiftDriver", "--", CompileCommandsTests.swiftc, "-module-name", module, "@\(list.path)",
                ]),
                named: module,
                derivedData: derivedData,
            )
        }

        func ownedModules() -> OwnedModules {
            OwnedModules.compiledModules(
                files: files,
                layouts: layouts,
                stores: SymbolProvider.openStores(layouts: layouts, runner: ProcessRunner()),
            )
        }
    }

    /*
     A target's module is named for its product, and the index says so for every target, with no build description to
     read: Xcode 26.6 leaves none that cohere-swift could read before #esapaab, and any Xcode keeps only its last few,
     so a project with more schemes than that has targets no description names.
     */
    @Test func theIndexNamesEveryTargetsModule() throws {
        var project = try Project()
        defer { TemporaryFolder.remove(project.directory) }
        try project.index(try project.add(target: "App"), module: "Capture")
        try project.index(try project.add(target: "Kit"), module: "CaptureKit")

        let owned = project.ownedModules()

        #expect(owned.names == ["Capture", "CaptureKit"])
        #expect(owned.unknown == nil)
    }

    /* A target whose build writes no index (`COMPILER_INDEX_STORE_ENABLE = NO`) is named by its compile arguments. */
    @Test func aTargetWithNoIndexIsNamedByItsArguments() throws {
        var project = try Project()
        defer { TemporaryFolder.remove(project.directory) }
        try project.index(try project.add(target: "App"), module: "Capture")
        try project.describe(try project.add(target: "Kit"), module: "CaptureKit")

        let owned = project.ownedModules()

        #expect(owned.names == ["Capture", "CaptureKit"])
        #expect(owned.unknown == nil)
    }

    /*
     A unit written before the product was renamed, in a project whose index has been turned off since, names the module
     the target had, so the one its last build compiled is asked of the arguments as well. Red with the arguments asked
     only for a target no unit names: `Recorder` is then missing, with nothing said.
     */
    @Test func aRenamedProductIsNamedPastAnOldUnit() throws {
        var project = try Project()
        defer { TemporaryFolder.remove(project.directory) }
        let app = try project.add(target: "App")
        try project.index(app, module: "Capture")
        try project.describe(app, module: "Recorder")

        let owned = project.ownedModules()

        #expect(owned.names.contains("Recorder"), "\(owned.names)")
        #expect(owned.unknown == nil)
    }

    /* A target nothing names is said, with why its arguments could not be read, and never left out in silence. */
    @Test func aTargetNothingNamesIsSaid() throws {
        var project = try Project()
        defer { TemporaryFolder.remove(project.directory) }
        try project.index(try project.add(target: "App"), module: "Capture")
        let kit = try project.add(target: "Kit")

        let unbuilt = project.ownedModules()
        #expect(unbuilt.names == ["Capture"])
        #expect(unbuilt.unknown == "neither the index nor the build's compile arguments name the module of Kit")

        /* A build that left a description holding no store the reader knows. */
        try project.describe(kit, module: "CaptureKit")
        let store = CompileCommands.buildData(derivedData: project.derivedData).appendingPathComponent(
            "CaptureKit.xcbuilddata/task-store.msgpack"
        )
        try Data([0xC0]).write(to: store)
        let unread = project.ownedModules()
        #expect(unread.names == ["Capture"])
        let reason = try #require(unread.unknown)
        #expect(
            reason.contains("the module of Kit (") && reason.contains("holds no Swift compile cohere-swift recognises"),
            "\(reason)",
        )
        #expect(!reason.contains("check-commands.json"), "no script was checked here, which is no failure: \(reason)")
    }

    static let switchSource = """
        func describe(status: Status) -> String {
            switch status {
            case .running: "running"
            default: "other".lowercased()
            }
        }

        """

    /* `switchSource` judged by the owned-enum rule, its `.running` an element of `Capture`'s enum, with these modules ours. */
    static func judged(owned: OwnedModules) async throws -> (url: URL, result: Linter.Result) {
        let url = URL(fileURLWithPath: "/fixture/Subject.swift")
        let file = ParsedFile(
            url: url,
            targetName: "App",
            targetKind: "application",
            source: switchSource,
            tree: Parser.parse(source: switchSource),
            nodeCount: 1,
        )
        var symbols = FileSymbols(
            [
                FileSymbols.Occurrence(
                    line: 3,
                    column: 11,
                    symbol: "s:7Capture6StatusO7runningyA2CmF",
                    name: "running",
                    isReference: true,
                )
            ],
            ownedModules: owned.names,
        )
        symbols.ownershipIsKnown = owned.unknown == nil
        var linter = Linter(configuration: RuleConfiguration(severities: [:], note: ""), fileRules: [])
        linter.typedRules = [CorrectnessNoDefaultForOwnedEnum()]
        linter.symbols = SymbolProvider.Result(
            symbols: [url.path: symbols],
            unavailable: [:],
            fromIndex: 1,
            fromSourcekitd: 0,
        )
        linter.symbols.ownershipUnknown = owned.unknown
        let package = try PackageModel(
            root: PackageModelTests.root,
            describeJson: PackageModelTests.describe(targets: ["App"]),
            dumpPackageJson: PackageModelTests.dump(tools: "6.4.0"),
        )
        return (url, await linter.run(package: package, manifests: [:], files: [file]))
    }

    /*
     A rule that judges only our declarations, asked of a module that may be ours, leaves the file not judged, with why
     and no crash, since nothing of ours failed on it, and that verdict is not kept. With every module known the same
     file is judged either way, and clean says so.
     */
    @Test func aRuleThatAskedOfAnUnknownModuleLeavesTheFileUnchecked() async throws {
        let rule = CorrectnessNoDefaultForOwnedEnum().name
        let ours = try await Self.judged(owned: OwnedModules(names: ["App", "Capture"], unknown: nil))
        #expect(ours.result.findings.filter { $0.rule == rule }.map(\.line) == [4])
        #expect(ours.result.record.crashes.isEmpty)
        let another = try await Self.judged(owned: OwnedModules(names: ["App"], unknown: nil))
        #expect(!another.result.findings.contains { $0.rule == rule })
        #expect(another.result.record.crashes.isEmpty, "a dependency's enum, known to be one, is judged")

        let unknown = try await Self.judged(owned: OwnedModules(names: ["App"], unknown: "nothing names App's module"))
        #expect(unknown.result.record.crashes.isEmpty)
        #expect(
            unknown.result.record.notJudged == [
                LintRecord.NotJudged(
                    file: unknown.url.path,
                    reason:
                        "which modules are the project's own could not be told: nothing names App's module",
                )
            ]
        )
        #expect(ours.result.record.notJudged == nil && another.result.record.notJudged == nil)
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        let cache = LintVerdictCache(scratchPath: scratch, context: "context", enabledFileRules: [])
        for (judged, isKept) in [(ours, true), (another, true), (unknown, false)] {
            let verdict = try #require(judged.result.verdicts[judged.url.path])
            let entry = try #require(cache.entry(fileKey: "key", verdict: verdict, typedKey: "typed"))
            #expect((entry.typed != nil) == isKept)
        }
    }
}

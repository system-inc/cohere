import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 A Swift file the typed rules did not judge is said so, with why, and never reads as crashed or clean (#qbwphz7):
 `cohere --lint` over code that does not type-check, on a real package, each file one of the ruling's rows. Serialized,
 because each run starts a build server and a pool of frontends.
 */
@Suite(.serialized)
struct NotJudgedTests {
    /* `items` is of a type nobody declares, so the compiler records no `count` to read, which empty-count would report. */
    static let broken = """
        struct Broken {
            let items: [Missing]

            func hasNone() -> Bool {
                items.count == 0
            }
        }

        """

    static let files = [
        "Broken.swift": broken,
        /* Does not type-check either, and holds nothing a typed rule looks at. */
        "Stray.swift": "struct Stray {\n    let value: Absent\n}\n",
        /* Uses nothing broken. */
        "Apart.swift":
            "struct Apart {\n    func isVacant(_ numbers: [Int]) -> Bool {\n        numbers.count == 0\n    }\n}\n",
        /* Clean to the compiler, and `broken.items.count` there resolves to nothing. */
        "User.swift":
            "struct User {\n    let broken: Broken\n\n    func isIdle() -> Bool {\n        broken.items.count == 0\n    }\n}\n",
        /* Spells nothing of Broken's: only Middle, which spells Broken. */
        "Far.swift":
            "struct Far {\n    let middle: Middle\n\n    func isBare(_ entries: [Int]) -> Bool {\n        entries.count == 0\n    }\n}\n",
        "Middle.swift": "struct Middle {\n    let inner: Broken\n}\n",
    ]

    static let mended = "struct Missing {}\n\nstruct Absent {}\n"

    static func package(mended isMended: Bool = false) throws -> LintVerdictCacheTests.Package {
        var sources = Dictionary(uniqueKeysWithValues: files.map { ("Sources/Control/\($0.key)", $0.value) })
        if isMended {
            sources["Sources/Control/Mended.swift"] = mended
        }
        return try LintVerdictCacheTests.Package(files: sources)
    }

    /* The files a run says it did not judge, by name, sorted, with every reason it gave. */
    static func notJudged(_ run: LintVerdictCacheTests.Run) -> (files: [String], reasons: Set<String>) {
        let given = run.lint?["notJudged"] as? [[String: String]] ?? []
        return (
            given.compactMap { $0["file"] }.map { URL(fileURLWithPath: $0).lastPathComponent }.sorted(),
            Set(given.compactMap { $0["reason"] }),
        )
    }

    /* The files empty-count reported in, by name. */
    static func reported(_ run: LintVerdictCacheTests.Run) -> [String] {
        run.findings(of: EmptyCount().name).map {
            String($0.split(separator: " ")[1].split(separator: ":")[0].split(separator: "/").last ?? "")
        }
    }

    static func isComplete(_ run: LintVerdictCacheTests.Run) -> Bool? {
        run.records.last?["complete"] as? Bool
    }

    static func hasNoCrash(_ run: LintVerdictCacheTests.Run) -> Bool {
        (run.lint?["crashes"] as? [Any])?.isEmpty == true
    }

    /*
     The ruling's rows at once. Broken, whose count a typed rule would have reported had it resolved, is not judged; Stray,
     broken too, says nothing, since no typed rule applies to it; Apart uses nothing broken and is judged, with its
     finding; User and Far use a broken declaration, Far through Middle, and are not judged, though the compiler reports
     nothing in either. One reason covers them all, and the compiler's errors are not this run's to print. Every file is
     still walked. Red with the type errors dropped: the run is complete, and Broken and User read as clean.
     */
    @Test func aLintRunSaysWhatATypeErrorKeptFromTheTypedRules() async throws {
        let package = try Self.package()
        defer { TemporaryFolder.remove(package.root) }
        let run = try await package.run(LintVerdictCacheTests.lintOnly)
        let notJudged = Self.notJudged(run)
        #expect(notJudged.files == ["Broken.swift", "Far.swift", "User.swift"])
        #expect(notJudged.reasons == [LintRecord.NotJudged.typeError])
        #expect(Self.reported(run) == ["Apart.swift"], "\(run.findings)")
        #expect(Self.hasNoCrash(run))
        #expect(!run.records.contains { $0["source"] as? String == "compiler" })
        #expect(run.lint?["filesWalked"] as? Int == Self.files.count)
        #expect(Self.isComplete(run) == false)
    }

    /*
     A run over Far alone: what reaches it is in two files out of the scope, which are read for it. Red with only the
     files in scope followed: Far is judged.
     */
    @Test func aTypeErrorOutsideTheScopeStillReachesIn() async throws {
        let package = try Self.package()
        defer { TemporaryFolder.remove(package.root) }
        let far = package.root.appendingPathComponent("Sources/Control/Far.swift").path
        let run = try await package.run(LintVerdictCacheTests.lintOnly + [far])
        #expect(Self.notJudged(run).files == ["Far.swift"])
        #expect(Self.reported(run) == [])
        #expect(Self.isComplete(run) == false)
    }

    /*
     Judged and kept while the code compiles, then broken, run twice, then mended. The broken runs read none of what was
     kept, though the index still describes Far and User as they stand, keep nothing, and say the same both times; the
     mended one judges every file. Red with the kept verdicts read: Far and User report as if the code compiled.
     */
    @Test func nothingIsReplayedOrKeptWhileTheCodeIsBroken() async throws {
        let package = try Self.package(mended: true)
        defer { TemporaryFolder.remove(package.root) }
        let judged = ["Apart.swift", "Broken.swift", "Far.swift", "User.swift"]
        let whole = try await package.run(LintVerdictCacheTests.lintOnly)
        #expect(Self.reported(whole) == judged, "\(whole.findings)")
        #expect(whole.lint?["notJudged"] == nil, "a record with none says nothing of it")
        #expect(Self.isComplete(whole) == true)
        #expect(
            try LintVerdictCacheTests.entries(package).first { $0.key.hasSuffix("/User.swift") }?.value.typed != nil,
            "the premise: a verdict is kept",
        )

        try package.write("", to: "Sources/Control/Mended.swift")
        for _ in 0..<2 {
            let run = try await package.run(LintVerdictCacheTests.lintOnly)
            #expect(Self.notJudged(run).files == ["Broken.swift", "Far.swift", "User.swift"])
            #expect(Self.reported(run) == ["Apart.swift"], "\(run.findings)")
            #expect(Self.isComplete(run) == false)
            let kept = try LintVerdictCacheTests.entries(package)
            for name in Self.notJudged(run).files {
                #expect(kept.first { $0.key.hasSuffix("/\(name)") }?.value.typed == nil, "\(name)'s verdict was kept")
            }
        }

        try package.write(Self.mended, to: "Sources/Control/Mended.swift")
        let again = try await package.run(LintVerdictCacheTests.lintOnly)
        #expect(Self.reported(again) == judged, "\(again.findings)")
        #expect(Self.isComplete(again) == true)
    }

    /*
     A file that crashed and would be said not judged too, for either reason it can be, is only a crash. The same file
     with nothing failed on it is only not judged. Red with the two lists filled apart: the file is in both.
     */
    @Test func aFileThatCrashedIsOnlyACrash() async throws {
        let source = "func isEmpty(_ items: [Int]) -> Bool {\n    items.count == 0\n}\n"
        let url = URL(fileURLWithPath: "/package/Sources/A/Empty.swift")
        let file = ParsedFile(
            url: url,
            targetName: "A",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 1,
        )
        let package = try PackageModel(
            root: PackageModelTests.root,
            describeJson: PackageModelTests.describe(targets: ["A"]),
            dumpPackageJson: PackageModelTests.dump(tools: "6.4.0"),
        )
        var linter = Linter(configuration: RuleConfiguration(severities: [:], note: ""), fileRules: [])
        linter.typedRules = [EmptyCount()]
        linter.notJudged = [url.path: LintRecord.NotJudged.typeError]
        let unjudged = await linter.run(package: package, manifests: [:], files: [file]).record
        #expect(unjudged.crashes.isEmpty)
        #expect(
            unjudged.notJudged == [LintRecord.NotJudged(file: url.path, reason: LintRecord.NotJudged.typeError)]
        )

        linter.symbols.unavailable = [url.path: "sourcekitd could not index it"]
        let crashed = await linter.run(package: package, manifests: [:], files: [file]).record
        #expect(crashed.crashes.map(\.file) == [url.path])
        #expect(crashed.notJudged == nil)
    }
}

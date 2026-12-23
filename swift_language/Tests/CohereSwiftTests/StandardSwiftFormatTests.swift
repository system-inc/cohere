import Foundation
import SwiftFormat
import Testing

@testable import CohereSwift

/*
 The standard Swift format holds exactly what was ruled (#mg4dgjm, 2026-10-03), and nothing configures it
 anywhere else: a `.swift-format` at or above a file of ours is a finding by name that skips formatting, and a
 format key in the project's settings is refused by name. The values are written out here rather than read from
 the standard format, so changing a setting fails this test before it reformats every repository.
 */
struct StandardSwiftFormatTests {
    @Test func theStandardFormatHoldsTheRuledSettings() {
        let standard = StandardSwiftFormat.configuration
        /* The `.swift-format` both proving grounds carried. */
        #expect(standard.lineLength == 120)
        #expect(standard.indentation == .spaces(4))
        #expect(standard.tabWidth == 8)
        #expect(standard.maximumBlankLines == 1)
        #expect(standard.spacesBeforeEndOfLineComments == 1)
        #expect(standard.lineBreakBeforeControlFlowKeywords)
        #expect(standard.indentConditionalCompilationBlocks)
        #expect(!standard.lineBreakBetweenDeclarationAttributes)
        #expect(!standard.lineBreakAroundMultilineExpressionChainComponents)
        #expect(standard.fileScopedDeclarationPrivacy.accessLevel == .private)
        #expect(standard.multiElementCollectionTrailingCommas)
        #expect(standard.reflowMultilineStringLiterals == .never)
        #expect(!standard.indentBlankLines)
        /* The ruling's changes. */
        #expect(standard.multilineTrailingCommaBehavior == .alwaysUsed)
        #expect(standard.lineBreakBeforeEachArgument)
        #expect(standard.prioritizeKeepingFunctionOutputTogether)
        #expect(standard.lineBreakBeforeEachGenericRequirement)
        #expect(standard.indentSwitchCaseLabels)
        /* Kept as they were, by ruling. */
        #expect(standard.respectsExistingLineBreaks)
        #expect(!standard.spacesAroundRangeFormationOperators)
    }

    @Test func theStandardRuleTableIsTheOneTheProvingGroundsCarried() {
        let rules = StandardSwiftFormat.configuration.rules
        /* Every rule swift-format has is named, so a rule a later swift-format adds fails here rather than arriving by accident. */
        #expect(Set(rules.keys) == Set(Configuration.defaultRuleEnablements.keys))
        let on: Set<String> = [
            "AlwaysUseLowerCamelCase",
            "DoNotUseSemicolons",
            "OneVariableDeclarationPerLine",
            "OrderedImports",
            "ReturnVoidInsteadOfEmptyTuple",
            "UseShorthandTypeNames",
            "UseSingleLinePropertyGetter",
            "UseTripleSlashForDocumentationComments",
        ]
        #expect(Set(rules.filter(\.value).keys) == on)
    }

    /* A throwaway directory, with `.git` at its top when it stands for a repository; the caller removes it. */
    static func directory(repository: Bool) throws -> URL {
        let directory = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-standard-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        if repository {
            try FileManager.default.createDirectory(
                at: directory.appendingPathComponent(".git", isDirectory: true),
                withIntermediateDirectories: true,
            )
        }
        return directory.resolvingSymlinksInPath()
    }

    static func write(_ text: String, to file: URL) throws {
        try FileManager.default.createDirectory(
            at: file.deletingLastPathComponent(),
            withIntermediateDirectories: true,
        )
        try text.write(to: file, atomically: true, encoding: .utf8)
    }

    @Test func aSwiftFormatAtOrAboveAFileUpToTheBoundaryIsFound() throws {
        let repository = try Self.directory(repository: true)
        defer { TemporaryFolder.remove(repository) }
        let package = repository.appendingPathComponent("Apps/Tool", isDirectory: true)
        let files = [
            package.appendingPathComponent("Sources/Tool/A.swift"),
            package.appendingPathComponent("Sources/Tool/B.swift"),
        ]
        #expect(StandardSwiftFormat.leftoverConfigurationFiles(above: files, boundary: repository).isEmpty)
        try Self.write("{}", to: repository.appendingPathComponent(".swift-format"))
        try Self.write("{}", to: package.appendingPathComponent("Sources/.swift-format"))
        #expect(
            StandardSwiftFormat.leftoverConfigurationFiles(above: files, boundary: repository).map(\.path)
                == [
                    package.appendingPathComponent("Sources/.swift-format").path,
                    repository.appendingPathComponent(".swift-format").path,
                ].sorted()
        )
    }

    @Test func aSwiftFormatAboveTheBoundaryIsNotOursToRefuse() throws {
        let outer = try Self.directory(repository: false)
        defer { TemporaryFolder.remove(outer) }
        try Self.write("{}", to: outer.appendingPathComponent(".swift-format"))
        let repository = outer.appendingPathComponent("Repository", isDirectory: true)
        let file = repository.appendingPathComponent("Sources/A.swift")
        #expect(StandardSwiftFormat.leftoverConfigurationFiles(above: [file], boundary: repository).isEmpty)
        /* A sibling whose name extends the boundary's is not inside it. */
        try Self.write("{}", to: outer.appendingPathComponent("RepositoryOther/.swift-format"))
        #expect(
            StandardSwiftFormat.leftoverConfigurationFiles(
                above: [outer.appendingPathComponent("RepositoryOther/A.swift")],
                boundary: repository,
            ).isEmpty
        )
    }

    /*
     One run over a package in a repository, with a `.swift-format` at its root when `leftover` is true: the source
     as `Control.swift`, the records by kind in order, and the source as the run left it on disk.
     */
    static func run(
        source: String,
        leftover: Bool,
        arguments: [String] = ["--no-fix"],
    ) async throws -> (run: PipelineControlTests.Run, root: URL, onDisk: String) {
        let root = try Self.directory(repository: true)
        defer { TemporaryFolder.remove(root) }
        try Self.write(PipelineControlTests.manifest, to: root.appendingPathComponent("Package.swift"))
        let file = root.appendingPathComponent("Sources/Control/Control.swift")
        try Self.write(source, to: file)
        if leftover {
            try Self.write(#"{"version":1,"lineLength":100}"#, to: root.appendingPathComponent(".swift-format"))
        }
        let options = try CommandOptions.parse(
            ["--contract", "\(ProgramVersion.contract)", "--root", root.path] + arguments,
            workingDirectory: root,
        )
        var lines = Data()
        let writer = ContractWriter { lines.append($0) }
        _ = try await Pipeline(options: options, writer: writer, workingDirectory: root).run()
        let records = try lines.split(separator: UInt8(ascii: "\n")).map { line in
            try #require(try JSONSerialization.jsonObject(with: Data(line)) as? [String: Any])
        }
        return (
            PipelineControlTests.Run(records: records),
            root,
            String(decoding: try Data(contentsOf: file), as: UTF8.self),
        )
    }

    /* A compiler warning on line 5, a force unwrap lint reports on line 6, and a line the standard format would rewrite. */
    static let faultySource = """
        struct Control {
            let value: Int

            func doubled() -> Int {
                var copy = value
                return copy  *  Int("2")!
            }
        }

        """

    /*
     A `.swift-format` is one finding among the rest, never a stop (#bj5egnw): the run still type-checks and lints, so
     its finding, the compiler's and lint's arrive in one run, and only formatting is skipped while the file is there,
     named in the fix record as the gap the footer says. The run fails on the finding, and stays complete: every phase
     ran, and the skip is said, as `--no-format`'s is.
     */
    @Test func aSwiftFormatIsOneFindingAmongTheRest() async throws {
        let (run, root, onDisk) = try await Self.run(source: Self.faultySource, leftover: true)
        let leftover = root.appendingPathComponent(".swift-format").path
        /* The compiler's by its source, since the name it gives this warning differs by toolchain. */
        let findings = run.of("finding").map {
            let rule = $0["source"] as? String == "compiler" ? "compiler" : $0["rule"] as? String ?? ""
            return
                "\($0["file"] as? String == leftover ? ".swift-format" : "Control.swift"):\($0["line"] as? Int ?? 0) \(rule)/\($0["messageId"] as? String ?? "")"
        }
        #expect(
            findings.sorted()
                == [
                    ".swift-format:1 cohere-swift/consistency-require-formatting/leftoverConfiguration",
                    "Control.swift:5 compiler/",
                    "Control.swift:6 cohere-swift/force-unwrapping/forceUnwrap",
                ].sorted(),
            "the leftover, the compiler's warning and lint's finding, and no format finding: \(findings)",
        )
        let finding = try #require(run.of("finding").first { $0["file"] as? String == leftover })
        #expect(finding["severity"] as? String == "error")
        #expect((finding["message"] as? String)?.contains("delete it") == true)
        #expect(run.phase("fix") == "ran" && run.phase("types") == "ran" && run.phase("lint") == "ran")
        let fix = try #require(run.of("fix").first)
        #expect(fix["formattingNotChecked"] as? String == StandardSwiftFormat.formattingSkipped)
        #expect(fix["notFormattedReasons"] as? [String: Int] == [StandardSwiftFormat.formattingSkipped: 1])
        #expect((fix["formatScope"] as? String)?.contains(".swift-format") == true)
        let summary = try #require(run.of("summary").first)
        #expect(summary["exitCode"] as? Int == 1)
        #expect(summary["complete"] as? Bool == true)
        #expect(summary["findings"] as? Int == 3)
        #expect(onDisk == Self.faultySource, "a --no-fix run wrote to the package")
    }

    /* A type error still stops lint, as it does in any run; the leftover's finding and the compiler's arrive together. */
    @Test func aSwiftFormatBesideATypeErrorReportsBoth() async throws {
        let source = PipelineControlTests.cleanSource.replacingOccurrences(
            of: "        value * 2",
            with: "        let text: Int = \"two\"\n        return value * text",
        )
        let (run, root, _) = try await Self.run(source: source, leftover: true)
        let leftover = root.appendingPathComponent(".swift-format").path
        #expect(run.of("finding").contains { $0["file"] as? String == leftover })
        #expect(
            run.of("finding").contains { $0["source"] as? String == "compiler" && $0["severity"] as? String == "error" }
        )
        #expect(run.phase("types") == "ran")
        #expect(run.phase("lint") == "notReached")
        #expect(run.of("summary").first?["exitCode"] as? Int == 1)
    }

    /* A writing run never formats while the file is there: the fixers still write, and the layout is left as it was. */
    @Test func aFixRunNeverFormatsWhileASwiftFormatIsThere() async throws {
        let source = PipelineControlTests.cleanSource.replacingOccurrences(of: "value * 2", with: "value  *  2")
        let (run, _, onDisk) = try await Self.run(source: source, leftover: true, arguments: ["--fix"])
        #expect(onDisk == source, "the file was formatted while a .swift-format was there")
        let fix = try #require(run.of("fix").first)
        #expect(fix["filesReformatted"] as? Int == 0)
        #expect(fix["formattingNotChecked"] as? String == StandardSwiftFormat.formattingSkipped)
        #expect(
            run.findings == ["cohere-swift/consistency-require-formatting:1"],
            "the leftover alone: \(run.findings)",
        )
        #expect(run.of("summary").first?["exitCode"] as? Int == 1)

        let formatOnly = try await Self.run(source: source, leftover: true, arguments: ["--format-only"])
        #expect(formatOnly.onDisk == source)
        #expect(formatOnly.run.findings == ["cohere-swift/consistency-require-formatting:1"])

        /* Formatting turned off is the reason given: nothing was kept from a formatter the run never asked for. */
        let noFormat = try await Self.run(source: source, leftover: true, arguments: ["--no-fix", "--no-format"])
        let noFormatFix = try #require(noFormat.run.of("fix").first)
        #expect(noFormatFix["formattingNotChecked"] as? String == StandardSwiftFormat.formattingTurnedOff)
        #expect(noFormatFix["notFormattedReasons"] as? [String: Int] == [:])
    }

    /* Without the file the same package runs as it always did: formatted, no leftover finding, no skip in the fix record. */
    @Test func withoutASwiftFormatNothingIsSkipped() async throws {
        let (run, _, _) = try await Self.run(source: Self.faultySource, leftover: false)
        #expect(!run.of("finding").contains { $0["messageId"] as? String == "leftoverConfiguration" })
        #expect(run.of("finding").contains { $0["messageId"] as? String == "notFormatted" })
        let fix = try #require(run.of("fix").first)
        #expect(fix["formattingNotChecked"] == nil, "a run with nothing skipped writes no formattingNotChecked")
        #expect(fix["notFormattedReasons"] as? [String: Int] == [:])

        let source = PipelineControlTests.cleanSource.replacingOccurrences(of: "value * 2", with: "value  *  2")
        let written = try await Self.run(source: source, leftover: false, arguments: ["--fix"])
        #expect(written.onDisk == PipelineControlTests.cleanSource)
        #expect(written.run.of("fix").first?["filesReformatted"] as? Int == 1)
        #expect(written.run.of("fix").first?["formattingNotChecked"] == nil)
    }

    @Test func aFormatKeyInTheProjectSettingsIsRefusedByName() {
        for (settings, key) in [
            (#"{"format":{"printWidth":100},"swift":{"rules":{}}}"#, "\"format\" configures formatting"),
            (
                #"{"swift":{"format":{"lineLength":100},"rules":{}}}"#,
                "the swift block's \"format\" configures formatting",
            ),
        ] {
            do {
                _ = try RuleConfiguration.parse(Data(settings.utf8), path: "/project/Cohere.ts")
                Issue.record("\(settings) was read as if its format key were not there")
            }
            catch let failure as RuleConfiguration.ReadFailure {
                #expect(failure.path == "/project/Cohere.ts")
                #expect(failure.reason.hasPrefix(key))
                #expect(failure.reason.contains("remove the key"))
            }
            catch {
                Issue.record("refused, but not as a settings failure: \(error)")
            }
        }
    }

    @Test func settingsWithoutAFormatKeyStillRead() throws {
        let configuration = try RuleConfiguration.parse(
            Data(#"{"swift":{"rules":{"cohere-swift/consistency-no-print":"off"}}}"#.utf8),
            path: "/project/Cohere.ts",
        )
        #expect(configuration.severity(of: "cohere-swift/consistency-no-print") == .off)
    }
}

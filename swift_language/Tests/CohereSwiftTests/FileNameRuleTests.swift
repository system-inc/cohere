import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 Fixture pairs for consistency-no-utils-file-name and consistency-no-abbreviated-file-name, ported from the Go rules'
 own cases (`internal/text_rules/file_name_words`, `consistency_no_utils_file_name_test.go`). Each path's package root
 is the directory named `project` on it, as the pipeline would set it. The silent cases are the near misses and the
 names nobody inside the package chose.
 */
struct FileNameRuleTests {
    static let source = "/* A header comment, so the finding is seen to sit before it. */\nlet value = 1\n"

    static func file(_ path: String) -> ParsedFile {
        ParsedFile(
            url: URL(fileURLWithPath: path),
            targetName: "Fixture",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 0,
            packageRoot: ConsistencyNoUtilsFolderTests.packageRoot(of: path),
        )
    }

    static func described(_ findings: [FindingRecord]) -> [String] {
        findings.map { "\($0.line):\($0.column)-\($0.endLine ?? 0):\($0.endColumn ?? 0) \($0.messageId) \($0.message)" }
    }

    static func utilsFindings(_ path: String) -> [String] {
        described(ConsistencyNoUtilsFileName().findings(in: file(path)))
    }

    static func abbreviationFindings(_ path: String) throws -> [String] {
        described(
            ConsistencyNoAbbreviatedFileName(
                vocabulary: try AbbreviationVocabulary.compiledIn(),
                nameWords: try AbbreviationVocabulary.nameWordsCompiledIn(),
            )
            .findings(in: file(path))
        )
    }

    static func utilsMessage(_ fileName: String, _ word: String, _ replacement: String) -> String {
        "1:1-1:1 utilsFileName File name \"\(fileName)\" holds \"\(word)\", which names nothing in particular, so the "
            + "file collects whatever has no other home. Name the file for what it holds, or at the least spell the "
            + "word \"\(replacement)\", as we spell it in a folder's name."
    }

    /* The sentence both abbreviation messages end on, the `reasoning` phrase of the rule's message file. */
    static let reasoning =
        "A file's name is read on every path and every import, so the letters saved when it was named are paid back by "
        + "every reader who has to expand the word themselves and hope they expanded it the way the author meant."

    @Test(arguments: [
        ("/project/Sources/Fixture/Utils.swift", FileNameRuleTests.utilsMessage("Utils.swift", "Utils", "Utilities")),
        (
            "/project/Sources/Fixture/ViewUtil.swift",
            FileNameRuleTests.utilsMessage("ViewUtil.swift", "Util", "Utilities"),
        ),
        (
            "/project/Sources/Fixture/String+Utils.swift",
            FileNameRuleTests.utilsMessage("String+Utils.swift", "Utils", "Utilities"),
        ),
        (
            "/project/Sources/Fixture/_utils.swift",
            FileNameRuleTests.utilsMessage("_utils.swift", "utils", "utilities"),
        ),
        ("/project/Sources/Fixture/UTILS.swift", FileNameRuleTests.utilsMessage("UTILS.swift", "UTILS", "UTILITIES")),
        /* A nested type's dot is a word boundary like any other. */
        (
            "/project/Sources/Fixture/Outer.Util.swift",
            FileNameRuleTests.utilsMessage("Outer.Util.swift", "Util", "Utilities"),
        ),
    ])
    func utilsWordsAreFound(path: String, expected: String) {
        #expect(Self.utilsFindings(path) == [expected])
    }

    @Test(arguments: [
        "/project/Sources/Fixture/Utilities.swift",
        "/project/Sources/Fixture/StringFormatting.swift",
        /* One run-together word is not the word, as a folder named myutils passes. */
        "/project/Sources/Fixture/Myutils.swift",
        "/project/Sources/Fixture/Utility.swift",
        /* A folder is the folder rule's. */
        "/project/Sources/Fixture/Utils/Thing.swift",
        /* Named for the rule that bans the word, which is what it holds. */
        "/project/Sources/Fixture/ConsistencyNoUtilsFolder.swift",
        /* Names nobody inside the package chose. */
        "/project/Sources/Fixture/ViewUtil.generated.swift",
        "/project/Sources/Fixture/testdata/Utils.swift",
        "/project/third_party/Library/Utils.swift",
        "/project/vendor/Utils.swift",
    ])
    func utilsNearMissesAreNot(path: String) {
        #expect(Self.utilsFindings(path).isEmpty)
    }

    @Test(arguments: [
        (
            "/project/Sources/Fixture/Cfg.swift",
            "abbreviatedFileName File name \"Cfg.swift\" abbreviates \"cfg\". Spell it out as \"configuration\".",
        ),
        (
            "/project/Sources/Fixture/MsgPrinter.swift",
            "abbreviatedFileName File name \"MsgPrinter.swift\" abbreviates \"msg\". Spell it out as \"message\".",
        ),
        (
            "/project/Sources/Fixture/String+Msg.swift",
            "abbreviatedFileName File name \"String+Msg.swift\" abbreviates \"msg\". Spell it out as \"message\".",
        ),
        (
            "/project/Sources/Fixture/PosLabel.swift",
            "abbreviatedFileName File name \"PosLabel.swift\" abbreviates \"pos\". Spell it out as \"position\" or "
                + "\"positive\", whichever it means.",
        ),
        /* A word of `policy/NameWords.json`, judged in a name on a path and never in an identifier (#zyq63kk). */
        (
            "/project/Sources/Fixture/DocsReader.swift",
            "abbreviatedFileName File name \"DocsReader.swift\" abbreviates \"docs\". Spell it out as "
                + "\"documentation\".",
        ),
        (
            "/project/Sources/Fixture/Fn.swift",
            "abbreviatedFileNameAdvice File name \"Fn.swift\" abbreviates \"fn\". Use \"callback\", \"handler\", "
                + "\"factory\", or a more descriptive name.",
        ),
        /* `sync` names its three meanings and asks which (#h8xahnf). */
        (
            "/project/Sources/Fixture/UserSync.swift",
            "abbreviatedFileName File name \"UserSync.swift\" abbreviates \"sync\". Spell it out as \"synchronize\", "
                + "\"synchronous\" or \"synchronization\", whichever it means.",
        ),
    ])
    func abbreviationsAreFound(path: String, expected: String) throws {
        #expect(try Self.abbreviationFindings(path) == ["1:1-1:1 \(expected) \(Self.reasoning)"])
    }

    /* `max` between two words (#p8vappq), apart so the list above type-checks in time. */
    @Test func maximumBetweenWordsIsFound() throws {
        let expected = #"File name "SessionMaxAge.swift" abbreviates "max". Spell it out as "maximum"."#
        #expect(
            try Self.abbreviationFindings("/project/Sources/Fixture/SessionMaxAge.swift") == [
                "1:1-1:1 abbreviatedFileName \(expected) \(Self.reasoning)"
            ]
        )
    }

    /* `info` as a name's last word (#p8vappq). */
    @Test func informationAsTheLastWordIsFound() throws {
        let expected = #"File name "PeriodInfo.swift" abbreviates "info". Spell it out as "information"."#
        #expect(
            try Self.abbreviationFindings("/project/Sources/Fixture/PeriodInfo.swift") == [
                "1:1-1:1 abbreviatedFileName \(expected) \(Self.reasoning)"
            ]
        )
    }

    /* `admin` as a name's first word (#1jsseat). */
    @Test func administratorAsTheFirstWordIsFound() throws {
        let expected = #"File name "AdminPanel.swift" abbreviates "admin". Spell it out as "administrator"."#
        #expect(
            try Self.abbreviationFindings("/project/Sources/Fixture/AdminPanel.swift") == [
                "1:1-1:1 abbreviatedFileName \(expected) \(Self.reasoning)"
            ]
        )
    }

    /* `gt` as a name's first word (#szg7j0g). */
    @Test func greaterThanAsTheFirstWordIsFound() throws {
        let expected = #"File name "GtCondition.swift" abbreviates "gt". Spell it out as "greaterThan"."#
        #expect(
            try Self.abbreviationFindings("/project/Sources/Fixture/GtCondition.swift") == [
                "1:1-1:1 abbreviatedFileName \(expected) \(Self.reasoning)"
            ]
        )
    }

    /* `cert` as a name's first word (#k1ngcz8). */
    @Test func certificateAsTheFirstWordIsFound() throws {
        let expected = #"File name "CertUtilities.swift" abbreviates "cert". Spell it out as "certificate"."#
        #expect(
            try Self.abbreviationFindings("/project/Sources/Fixture/CertUtilities.swift") == [
                "1:1-1:1 abbreviatedFileName \(expected) \(Self.reasoning)"
            ]
        )
    }

    /* `temp` as a name's first word names both its meanings and asks which (#zv6sc9v). */
    @Test func temporaryOrTemperatureAsTheFirstWordIsFound() throws {
        let expected =
            #"File name "TempFiles.swift" abbreviates "temp". "#
            + #"Spell it out as "temporary" or "temperature", whichever it means."#
        #expect(
            try Self.abbreviationFindings("/project/Sources/Fixture/TempFiles.swift") == [
                "1:1-1:1 abbreviatedFileName \(expected) \(Self.reasoning)"
            ]
        )
    }

    /* `int` as a name's first word gives its advice (#hgf0d5c). */
    @Test func integerAsTheFirstWordIsFound() throws {
        let expected =
            #"File name "IntParser.swift" abbreviates "int". "#
            + #"Use "Integer" for an integer, or a name saying it means an interrupt."#
        #expect(
            try Self.abbreviationFindings("/project/Sources/Fixture/IntParser.swift") == [
                "1:1-1:1 abbreviatedFileNameAdvice \(expected) \(Self.reasoning)"
            ]
        )
    }

    @Test(arguments: [
        "/project/Sources/Fixture/MessagePrinter.swift",
        "/project/Sources/Fixture/Configuration.swift",
        /* An initialism in capitals, here Switzerland's code, is no abbreviation of the vocabulary's. */
        "/project/Sources/Fixture/FlagCH.swift",
        /* Google Docs, the product, is an allowed segment of the name words, and `doc` is no entry (#zyq63kk). */
        "/project/Sources/Fixture/GoogleDocsClient.swift",
        "/project/Sources/Fixture/DocPrinter.swift",
        "/project/Sources/Fixture/Documentation.swift",
        /* Words that hold `sync`'s letters (#h8xahnf). */
        "/project/Sources/Fixture/UserSynchronization.swift",
        "/project/Sources/Fixture/AsyncQueue.swift",
        /* Words that hold `max`'s, `min`'s and `info`'s letters (#p8vappq), and `admin`'s (#1jsseat). */
        "/project/Sources/Fixture/SessionMaximumAge.swift",
        "/project/Sources/Fixture/AdministratorPanel.swift",
        "/project/Sources/Fixture/Administration.swift",
        "/project/Sources/Fixture/PeriodInformation.swift",
        /* The comparison words spelled out, words that hold `lt`'s letters, and `lte`, which is no entry (#szg7j0g). */
        "/project/Sources/Fixture/GreaterThanOrEqualCondition.swift",
        "/project/Sources/Fixture/AlternateFilter.swift",
        "/project/Sources/Fixture/LteSignal.swift",
        /* `cert` spelled out, and words that hold its letters (#k1ngcz8). */
        "/project/Sources/Fixture/CertificateUtilities.swift",
        "/project/Sources/Fixture/UncertainConcert.swift",
        /* `temp` spelled out, and words that hold its letters (#zv6sc9v). */
        "/project/Sources/Fixture/TemporaryFiles.swift",
        "/project/Sources/Fixture/SensorTemperature.swift",
        "/project/Sources/Fixture/TemplateRenderer.swift",
        "/project/Sources/Fixture/RetryAttempt.swift",
        /* `int` spelled out, and words that hold its letters (#hgf0d5c). */
        "/project/Sources/Fixture/IntegerParser.swift",
        "/project/Sources/Fixture/IntervalTimer.swift",
        "/project/Sources/Fixture/InternalHint.swift",
        "/project/Sources/Fixture/BigIntCodec.swift",
        "/project/Package.swift",
        "/project/Package@swift-6.0.swift",
        "/project/Sources/Fixture/main.swift",
        "/project/Sources/Fixture/MsgPrinter.generated.swift",
        "/project/Sources/Fixture/testdata/Cfg.swift",
        "/project/third_party/Cfg.swift",
    ])
    func abbreviationNearMissesAreNot(path: String) throws {
        #expect(try Self.abbreviationFindings(path).isEmpty)
    }

    /*
     A word is judged once, whatever case its first letter is in (#1t86wcj). For every word with a prefix form, a type
     named with it, `CharCodeAt`, is reported by the identifier vocabulary exactly when the file named for it,
     `CharCodeAt.swift`, is reported, so no file name is asked for that the file rule then refuses: Go's
     `TestATypeAndTheFileNamedForItReadOneVerdict`.
     */
    @Test func aTypeAndTheFileNamedForItReadOneVerdict() throws {
        let vocabulary = try AbbreviationVocabulary.compiledIn()
        let entries = vocabulary.earlyPrefixes + vocabulary.latePrefixes
        /* A vocabulary read wrongly would agree with anything. */
        #expect(entries.count >= 20)
        for entry in entries {
            let typeName = AbbreviationVocabulary.capitalized(entry.abbreviation) + "CodeAt"
            let typeFound = vocabulary.find(typeName) != nil
            let fileFound = try !Self.abbreviationFindings("/project/Sources/Fixture/\(typeName).swift").isEmpty
            #expect(typeFound == fileFound, "type \(typeName) found \(typeFound), its file found \(fileFound)")
        }
    }

    /* The words `FileNameWords` reads off a name, Go's `Words` for Swift, case and punctuation separating them. */
    @Test(arguments: [
        ("ViewUtil.swift", ["View", "Util"]),
        ("Outer.Inner+Purpose.swift", ["Outer", "Inner", "Purpose"]),
        ("URLSession+Cfg.swift", ["URL", "Session", "Cfg"]),
        ("View_Util2.swift", ["View", "Util"]),
    ])
    func wordsOfAName(fileName: String, words: [String]) {
        #expect(FileNameWords.words(ofName: fileName) == words)
    }

    /* A registered rule's name is set aside, and the words beside it are judged, as Go's `WithoutRuleName` does. */
    @Test func aRegisteredRulesNameIsSetAside() {
        let names = FileNameWords.ruleNames(["max-lines", "cohere-swift/force-unwrapping", "no-var"])
        #expect(FileNameWords.withoutRuleName(["Max", "Lines", "Rule"], ruleNames: names) == ["Rule"])
        #expect(FileNameWords.withoutRuleName(["Force", "Unwrapping"], ruleNames: names) == [])
        #expect(FileNameWords.withoutRuleName(["no", "var", "cfg"], ruleNames: names) == ["cfg"])
        #expect(FileNameWords.withoutRuleName(["Msg", "Printer"], ruleNames: names) == ["Msg", "Printer"])
        let oneWord = FileNameWords.ruleNames(["boundaries/dependencies"])
        #expect(FileNameWords.withoutRuleName(["Dependencies"], ruleNames: oneWord) == ["Dependencies"])
        #expect(
            FileNameWords.withoutRuleName(["Dependencies", "Ref", "Current"], ruleNames: oneWord)
                == ["Dependencies", "Ref", "Current"]
        )
    }

    /* The rule reads the registry cohere-swift holds: its own name is among the names it sets aside. */
    @Test func theRuleReadsTheRegistry() {
        #expect(ConsistencyNoAbbreviatedFileName.registeredRuleNames.contains("consistency no abbreviated file name"))
        #expect(ConsistencyNoAbbreviatedFileName.registeredRuleNames.contains("force unwrapping"))
    }
}

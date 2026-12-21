import Foundation
import SwiftSyntax

/*
 A name this code declares, and a file's name, say no word we have replaced: the Swift form of
 `nexus/consistency-no-replaced-word` and `cohere-go/consistency-no-replaced-word`, reading the entries of cohere's
 `policy/ReplacedWords.json` that name Swift (`ReplacedWordVocabulary`), so the three engines judge one name alike
 (#qxtp574, the text rules family `replaced-word`).

 `door` is the word Swift reads (#02havrw), where it opens a word of the name: `doorName`, `DoorOpener` and `Doorway` say
 it, `indoor` and `backdoor` never do, and `DoorDashClient` is DoorDash's, read whole. The finding says what we
 write instead, a capability or an adapter.

 The names judged are the ones `ConsistencyNoAbbreviatedIdentifier` judges, through its own visitor, so the two rules
 read one list of what Swift declares: types, generic parameters, functions and their parameters, closure parameters,
 enum cases and their labels, and every binding a pattern introduces, with an `override`'s name, the superclass's,
 left out. A file's name is read as `ConsistencyNoAbbreviatedFileName` reads it (`FileNameWords`), with a registered
 rule's name set aside, and a generated file's, SwiftPM's and one under a foreign folder are not judged. No fixer: a
 replaced word has no one spelling to rename it to.

 An entry read in comments, `door`, is read in a comment's prose too (`commentFindings`), through the comment reading
 `ConsistencyNoShouting` reads, so what is code or quoted there is code or quoted here.
 */
public struct ConsistencyNoReplacedWord: FileRule {
    public static let ruleName = "cohere-swift/consistency-no-replaced-word"
    public let name = ruleName
    public let origin = RuleOrigin.own
    public let upstreamName: String? = nil
    let vocabulary: ReplacedWordVocabulary

    /* The vocabulary is handed in, loaded by the pipeline before anything is checked, never looked up here. */
    public init(vocabulary: ReplacedWordVocabulary) {
        self.vocabulary = vocabulary
    }

    public func findings(in file: ParsedFile) -> [FindingRecord] {
        var findings: [FindingRecord] = []
        if let words = FileNameWords.words(of: file),
            let found = vocabulary.find(
                inWords: FileNameWords.withoutRuleName(
                    words,
                    ruleNames: ConsistencyNoAbbreviatedFileName.registeredRuleNames,
                )
            )
        {
            let message = RuleMessages.ConsistencyNoReplacedWord.replacedWordInFileName(
                fileName: file.url.lastPathComponent,
                word: found.word,
                message: found.message,
            )
            findings.append(FileNameWords.finding(in: file, rule: name, message: message))
        }
        let visitor = ConsistencyNoAbbreviatedIdentifier.Visitor(viewMode: .sourceAccurate)
        visitor.walk(file.tree)
        for token in visitor.declared {
            let spelled = token.text.trimmingCharacters(in: CharacterSet(charactersIn: "`"))
            guard let found = vocabulary.find(spelled) else { continue }
            let message = RuleMessages.ConsistencyNoReplacedWord.replacedWordInName(
                name: spelled,
                word: found.word,
                message: found.message,
            )
            findings.append(file.finding(at: token, rule: name, messageId: message.id, message: message.text))
        }
        findings.append(contentsOf: commentFindings(in: file))
        return findings
    }

    /*
     Each replaced word read in comments (`ReplacedWordVocabulary.inComments`) where a comment's prose says it, through
     the reading `ConsistencyNoShouting` reads a comment with: `CommentText`'s texts, a run of `//` lines one text,
     each line past its slashes and one space and a block comment past its delimiters; the generated-code marker and
     the `MARK` word blanked as notation; and the masks of code, quotes and command lines
     (`ConsistencyNoShouting.maskCodeQuotesAndCommands`) blanking what is quoted grammar, so Loom's `loom-door-scan`
     in backticks or a string says nothing. A parenthesized aside is still our prose and is read. Each finding covers
     the prose token holding the replaced word, `doorName` whole.
     */
    func commentFindings(in file: ParsedFile) -> [FindingRecord] {
        let commentWords = vocabulary.inComments
        guard !commentWords.entries.isEmpty else { return [] }
        let source = Array(file.source.utf8)
        let comments = CommentText.comments(in: file)
        guard comments.contains(where: { commentWords.mayHold($0.bytes) }) else { return [] }
        let notation = ConsistencyNoShouting.notationOffsets(of: comments, in: file)
        var findings: [FindingRecord] = []
        for text in CommentText.texts(
            of: comments,
            source: source,
            droppingOneSpace: true,
            cuttingBlockDelimiters: true,
        ) {
            var masked = text.map(\.byte)
            guard commentWords.mayHold(masked) else { continue }
            for (index, entry) in text.enumerated() where notation.marker.contains(entry.offset) {
                masked[index] = ConsistencyNoShouting.space
            }
            ConsistencyNoShouting.maskCodeQuotesAndCommands(&masked)
            for (index, entry) in text.enumerated() where notation.words.contains(entry.offset) {
                masked[index] = ConsistencyNoShouting.space
            }
            for found in commentWords.findInProse(masked) {
                let start = file.locations.location(for: AbsolutePosition(utf8Offset: text[found.offset].offset))
                let end = file.locations.location(
                    for: AbsolutePosition(utf8Offset: text[found.offset + found.length - 1].offset + 1)
                )
                let message = RuleMessages.ConsistencyNoReplacedWord.replacedWordInComment(
                    name: String(decoding: masked[found.offset..<(found.offset + found.length)], as: UTF8.self),
                    word: found.finding.word,
                    message: found.finding.message,
                )
                findings.append(
                    FindingRecord(
                        source: .rule,
                        file: file.url.path,
                        line: start.line,
                        column: start.column,
                        endLine: end.line,
                        endColumn: end.column,
                        severity: .error,
                        rule: name,
                        messageId: message.id,
                        message: message.text,
                    )
                )
            }
        }
        return findings
    }
}

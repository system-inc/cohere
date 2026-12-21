import Foundation
import SwiftSyntax

/*
 A name this code declares, and a file's name, say no word we have replaced: the Swift form of
 `nexus/consistency-no-replaced-word` and `cohere-go/consistency-no-replaced-word`, reading the entries of cohere's
 `policy/ReplacedWords.json` that name Swift (`ReplacedWordVocabulary`), so the three engines judge one name alike
 (#qxtp574, the text rules family `replaced-word`).

 No entry names Swift: fetch, orm and drizzle name TypeScript code alone, and door is an ordinary word of ours
 (#k5aqqjd). So the rule reads an empty vocabulary and reports nothing until an entry names Swift, read then as the
 Go and TypeScript rules read it, with the finding saying the entry's own message.

 The names judged are the ones `ConsistencyNoAbbreviatedIdentifier` judges, through its own visitor, so the two rules
 read one list of what Swift declares: types, generic parameters, functions and their parameters, closure parameters,
 enum cases and their labels, and every binding a pattern introduces, with an `override`'s name, the superclass's,
 left out. A file's name is read as `ConsistencyNoAbbreviatedFileName` reads it (`FileNameWords`), with a registered
 rule's name set aside, and a generated file's, SwiftPM's and one under a foreign folder are not judged. No fixer: a
 replaced word has no one spelling to rename it to.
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
        return findings
    }
}

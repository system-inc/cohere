import Foundation

/*
 The words we have replaced, cohere's `policy/ReplacedWords.json`, the file the Go rules
 `nexus/consistency-no-replaced-word` and `cohere-go/consistency-no-replaced-word` embed, read through a port of
 `internal/text_rules/replaced_words` so the three engines judge one name alike (#qxtp574, the text rules family
 `replaced-word`). Only the entries naming Swift in their `languages` are kept, and none does: fetch, orm and drizzle
 name TypeScript code alone.

 A name is cut into words as Go's `file_name_words.WordsOf` cuts it, `FileNameWords`' cut, and the first of its words
 holding an entry's word is the finding, in the file's order: a whole-word entry only as a word itself, and any other
 entry inside a word. A word of two or more capitals and nothing else is passed over, another system's constant or an
 initialism.

 The words are compiled in (`PolicyReplacedWords`, generated from the file), so a released cohere-swift carries them
 with no checkout. A test fails while the compiled-in copy and the file differ. A copy that would not load refuses the
 run with exit 2 (`Pipeline`), never a rule that quietly judges nothing.
 */
public struct ReplacedWordVocabulary: Sendable {
    /* One replaced word, as the rule reads it. */
    struct Entry: Sendable {
        /* The word, lowercase letters a to z. */
        var word: String
        /* What a finding says after naming the word: what we write instead. */
        var message: String
        var wholeWord: Bool
    }

    /* A name's word holding a replaced word: the entry's word and message, and the name's own word, as it spells it. */
    struct Finding: Equatable, Sendable {
        var word: String
        var message: String
        var nameWord: String
    }

    struct LoadFailure: Error, CustomStringConvertible {
        var description: String
    }

    /* The language a Swift rule reads, as the file spells it. */
    static let language = "Swift"

    /* The languages an entry may name, Go's `languages`. */
    static let languages: Set<String> = ["TypeScript", "Go", "Swift"]

    private(set) var entries: [Entry] = []

    /* An empty vocabulary judges nothing, which is right only where nothing is judged: listing rule names, or a run with the rule off. */
    public init() {}

    /* The compiled-in words naming Swift. The reason alone, in words: the caller says what failed to load. */
    public static func compiledIn() throws -> ReplacedWordVocabulary {
        do {
            return try load(data: Data(PolicyReplacedWords.file.utf8))
        }
        catch let failure as LoadFailure {
            throw failure
        }
        catch {
            throw LoadFailure(description: "it is not valid JSON (\((error as NSError).localizedDescription))")
        }
    }

    /*
     Parsed by hand from JSON objects rather than decoded, because an unknown key must be refused, as Go's
     `DisallowUnknownFields` refuses it. Each check is the Go loader's (`replaced_words.Load`), so a file one loader
     refuses the other refuses too, save Go's refusal of a word the abbreviation vocabulary holds, which reads both
     files and stops the Go build first.
     */
    static func load(data: Data) throws -> ReplacedWordVocabulary {
        guard let file = try JSONSerialization.jsonObject(with: data) as? [String: Any] else {
            throw LoadFailure(description: "the file is not a JSON object")
        }
        try refuseUnknownKeys(in: file, allowed: ["about", "replacedWords"], context: "the file")
        var vocabulary = ReplacedWordVocabulary()
        var seen: Set<String> = []
        for (index, object) in (file["replacedWords"] as? [[String: Any]] ?? []).enumerated() {
            let entry = try parseEntry(object, index: index)
            guard seen.insert(entry.word).inserted else {
                throw LoadFailure(description: "entry \"\(entry.word)\" appears twice")
            }
            let languages = object["languages"] as? [String] ?? []
            if languages.contains(language) {
                vocabulary.entries.append(entry)
            }
        }
        return vocabulary
    }

    private static func parseEntry(_ object: [String: Any], index: Int) throws -> Entry {
        try refuseUnknownKeys(
            in: object,
            allowed: ["word", "message", "reason", "wholeWord", "languages"],
            context: "entry \(index)",
        )
        let word = object["word"] as? String ?? ""
        guard !word.isEmpty, word.utf8.allSatisfy(AbbreviationVocabulary.isLowercase) else {
            throw LoadFailure(
                description: "entry \(index) (\"\(word)\"): the word must be present and lowercase letters, a to z"
            )
        }
        let message = object["message"] as? String ?? ""
        guard !message.trimmingCharacters(in: .whitespaces).isEmpty else {
            throw LoadFailure(
                description: "entry \"\(word)\": no message, so its finding would say nothing of what to write"
            )
        }
        let wholeWord = object["wholeWord"] as? Bool ?? false
        let languages = object["languages"] as? [String] ?? []
        guard !languages.isEmpty else {
            throw LoadFailure(description: "entry \"\(word)\": no languages, so no rule would read it")
        }
        for (position, named) in languages.enumerated() {
            guard Self.languages.contains(named) else {
                throw LoadFailure(
                    description: "entry \"\(word)\": language \"\(named)\" is none of \(Self.languages.sorted())"
                )
            }
            guard !languages[..<position].contains(named) else {
                throw LoadFailure(description: "entry \"\(word)\": language \"\(named)\" appears twice")
            }
        }
        return Entry(
            word: word,
            message: message,
            wholeWord: wholeWord,
        )
    }

    private static func refuseUnknownKeys(in object: [String: Any], allowed: Set<String>, context: String) throws {
        if let unknown = object.keys.sorted().first(where: { !allowed.contains($0) }) {
            throw LoadFailure(description: "\(context) has an unknown field \"\(unknown)\"")
        }
    }

    /* The first of a name's words holding a replaced word, the name cut as Go's `file_name_words.WordsOf` cuts it. */
    func find(_ name: String) -> Finding? {
        let bytes = Array(name.utf8)
        return find(
            inWords: ConsistencyRequireSeparatedFolderWords.parts(of: bytes).map {
                String(decoding: bytes[$0], as: UTF8.self)
            }
        )
    }

    /* `find` for a name already cut into words, as a file's name is (`FileNameWords.words(of:)`): Go's `FindInWords`. */
    func find(inWords words: [String]) -> Finding? {
        for nameWord in words where !Self.isCapitals(nameWord) {
            let lowered = nameWord.lowercased()
            for entry in entries where entry.wholeWord ? lowered == entry.word : lowered.contains(entry.word) {
                return Finding(word: entry.word, message: entry.message, nameWord: nameWord)
            }
        }
        return nil
    }

    /* Whether a word is two or more ASCII capitals and nothing else, the spelling of another system's constant or of an initialism. */
    static func isCapitals(_ word: String) -> Bool {
        word.utf8.count >= 2 && word.utf8.allSatisfy(AbbreviationVocabulary.isUppercase)
    }
}

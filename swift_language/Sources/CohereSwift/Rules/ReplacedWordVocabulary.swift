import Foundation

/*
 The words we have replaced, cohere's `policy/ReplacedWords.json`, the file the Go rules
 `nexus/consistency-no-replaced-word` and `cohere-go/consistency-no-replaced-word` embed, read through a port of
 `internal/text_rules/replaced_words` so the three engines judge one name alike (#qxtp574, the text rules family
 `replaced-word`). Only the entries naming Swift in their `languages` are kept: `door` is, and fetch, orm and drizzle
 name TypeScript code alone.

 A name is cut into words as Go's `file_name_words.WordsOf` cuts it, `FileNameWords`' cut, and the first of its words
 holding an entry's word is the finding, in the file's order: a whole-word entry only as a word itself, an opening entry
 only at a word's start, so `Doorway` says `door` and `indoor` does not, and any other entry inside a word. A word of two
 or more capitals and nothing else is passed over, another system's constant or an initialism. A name holding one of
 the entry's allowed segments, read against the name spelled as one identifier (`FileNameWords.identifier(of:)`) and
 closing a word (`AbbreviationVocabulary.holdsClosedAllowedSegment`), is not read for that entry, so `DoorDashClient`
 is DoorDash's and `DoorDashboard` still says `door`.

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
        var opensWord: Bool
        var allowedSegments: [String]
        /* Whether the word is read in a comment's prose too, Go's `InComments`. */
        var inComments: Bool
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
            allowed: [
                "word", "message", "reason", "wholeWord", "opensWord", "allowedSegments", "languages", "inComments",
            ],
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
        let opensWord = object["opensWord"] as? Bool ?? false
        guard !(wholeWord && opensWord) else {
            throw LoadFailure(
                description: "entry \"\(word)\": whole word and opening a word are two readings, so it sets one"
            )
        }
        var allowedSegments: [String] = []
        for allowed in object["allowedSegments"] as? [[String: Any]] ?? [] {
            try refuseUnknownKeys(
                in: allowed,
                allowed: ["segment", "reason"],
                context: "entry \"\(word)\"'s allowed segment",
            )
            let segment = allowed["segment"] as? String ?? ""
            guard segment.utf8.allSatisfy(AbbreviationVocabulary.isLetter), segment.lowercased().contains(word) else {
                throw LoadFailure(
                    description: "entry \"\(word)\": allowed segment \"\(segment)\" must be letters holding the word"
                )
            }
            guard !(allowed["reason"] as? String ?? "").trimmingCharacters(in: .whitespaces).isEmpty else {
                throw LoadFailure(description: "entry \"\(word)\": allowed segment \"\(segment)\" gives no reason")
            }
            allowedSegments.append(segment)
        }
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
            opensWord: opensWord,
            allowedSegments: allowedSegments,
            inComments: object["inComments"] as? Bool ?? false,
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
        /* The words spelled as one identifier, built only once an entry with allowed segments asks, since nearly every name holds none. */
        var identifier: String?
        for nameWord in words where !Self.isCapitals(nameWord) {
            let lowered = nameWord.lowercased()
            for entry in entries {
                let holds: Bool
                if entry.wholeWord {
                    holds = lowered == entry.word
                }
                else if entry.opensWord {
                    holds = lowered.hasPrefix(entry.word)
                }
                else {
                    holds = lowered.contains(entry.word)
                }
                guard holds else { continue }
                if !entry.allowedSegments.isEmpty {
                    let spelled = identifier ?? FileNameWords.identifier(of: words)
                    identifier = spelled
                    if entry.allowedSegments.contains(where: {
                        AbbreviationVocabulary.holdsClosedAllowedSegment(spelled, $0)
                    }) {
                        continue
                    }
                }
                return Finding(word: entry.word, message: entry.message, nameWord: nameWord)
            }
        }
        return nil
    }

    /* The entries read in a comment's prose too, in their order, the vocabulary the rule's comment arm reads: Go's `InComments`. */
    var inComments: ReplacedWordVocabulary {
        var vocabulary = ReplacedWordVocabulary()
        vocabulary.entries = entries.filter(\.inComments)
        return vocabulary
    }

    /*
     Each replaced word in a comment's prose, its text masked first so code and quotes are blanked, one finding for each
     token holding one, with where the token starts and its length: Go's `FindInProse`. A token is a run of ASCII
     letters, digits and underscores, so `front-door` is two tokens and `DoorDash's` reads as `DoorDash`, and each
     is read as a name is.
     */
    func findInProse(_ masked: [UInt8]) -> [(finding: Finding, offset: Int, length: Int)] {
        var findings: [(finding: Finding, offset: Int, length: Int)] = []
        var start: Int?
        for index in 0...masked.count {
            if index < masked.count, Self.isTokenCharacter(masked[index]) {
                start = start ?? index
                continue
            }
            guard let tokenStart = start else { continue }
            start = nil
            let token = Array(masked[tokenStart..<index])
            guard mayHold(token) else { continue }
            let parts = ConsistencyRequireSeparatedFolderWords.parts(of: token)
            if let found = find(inWords: parts.map { String(decoding: token[$0], as: UTF8.self) }) {
                findings.append((found, tokenStart, token.count))
            }
        }
        return findings
    }

    /* Whether bytes hold any entry's word in either case, the cheap question asked before a token or a text is cut into words. */
    func mayHold(_ bytes: [UInt8]) -> Bool {
        guard !entries.isEmpty, bytes.count >= 2 else { return false }
        let lowered = bytes.map { AbbreviationVocabulary.isUppercase($0) ? $0 + 32 : $0 }
        return entries.contains { entry in
            let word = Array(entry.word.utf8)
            return lowered.count >= word.count
                && (0...(lowered.count - word.count)).contains { lowered[$0..<($0 + word.count)].elementsEqual(word) }
        }
    }

    /* Whether a byte continues a prose token: an ASCII letter, a digit or an underscore. */
    static func isTokenCharacter(_ byte: UInt8) -> Bool {
        AbbreviationVocabulary.isLetter(byte) || AbbreviationVocabulary.isDigit(byte) || byte == UInt8(ascii: "_")
    }

    /* Whether a word is two or more ASCII capitals and nothing else, the spelling of another system's constant or of an initialism. */
    static func isCapitals(_ word: String) -> Bool {
        word.utf8.count >= 2 && word.utf8.allSatisfy(AbbreviationVocabulary.isUppercase)
    }
}

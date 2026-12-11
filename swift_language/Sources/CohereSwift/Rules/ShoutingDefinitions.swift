import Foundation

/*
 The acronyms a comment spells out once, each of which then passes everywhere in that comment's text, before its
 definition or after: Retrieval Augmented Generation (`RAG`). The shared Go package's `definedAcronymsIn`, which is
 nexus's `findDefinedAcronyms`, read the same way here so the corpus holds every language to one verdict (#158ma2r).
 */
enum ShoutingDefinitions {
    /* The small words a spelled-out acronym may leave out: the "of" in Bureau of Labor Statistics (`BLS`). */
    static let skippableWords: Set<String> = [
        "of", "and", "the", "for", "to", "in", "on", "a", "an", "with", "by", "at", "or",
    ]

    /* The bytes a sentence breaks at, so the words of a definition are read back to the last of them. */
    static let sentenceBreaks = Set(".!?;:()[]".utf8)

    /*
     The acronyms a text defines, read from its bytes with code, quotes and commands already blanked. A definition is
     the spelled-out words, then the acronym alone in parentheses, `\(\s*([A-Z]{2,})s?\s*\)`, a plural's `s` allowed.
     The words are read back from the parenthesis to the sentence's last break, across line breaks and a comment's
     gutter, so a definition a comment wrapped still counts.
     */
    static func definedAcronyms(in masked: [UInt8]) -> Set<String> {
        var defined = Set<String>()
        var index = 0
        while let opening = masked[index...].firstIndex(of: UInt8(ascii: "(")) {
            index = opening + 1
            guard let (acronym, closing) = parenthesizedAcronym(in: masked, at: opening) else { continue }
            index = closing + 1
            let sentenceStart = (masked[..<opening].lastIndex { sentenceBreaks.contains($0) } ?? -1) + 1
            if spellsOut(acronym, words: words(in: masked[sentenceStart..<opening])) {
                defined.insert(acronym)
            }
        }
        return defined
    }

    /* The acronym alone in the parentheses opening at `opening`, and where they close, or nil when they hold more. */
    static func parenthesizedAcronym(in text: [UInt8], at opening: Int) -> (String, Int)? {
        var index = opening + 1
        while index < text.count, ConsistencyNoShouting.isRegexSpace(text[index]) {
            index += 1
        }
        let acronymStart = index
        while index < text.count, text[index] >= UInt8(ascii: "A"), text[index] <= UInt8(ascii: "Z") {
            index += 1
        }
        guard index - acronymStart >= 2 else { return nil }
        let acronym = String(decoding: text[acronymStart..<index], as: UTF8.self)
        if index < text.count, text[index] == UInt8(ascii: "s") {
            index += 1
        }
        while index < text.count, ConsistencyNoShouting.isRegexSpace(text[index]) {
            index += 1
        }
        guard index < text.count, text[index] == UInt8(ascii: ")") else { return nil }
        return (acronym, index)
    }

    /*
     The words of a sentence, `[\p{L}\p{N}]+(?:['’]\p{L}+)*`: letters and digits, with a possessive or a contraction
     kept whole, so a hyphen or a slash between two parts makes each part its own word.
     */
    static func words(in sentence: ArraySlice<UInt8>) -> [[Unicode.Scalar]] {
        let scalars = Array(String(decoding: sentence, as: UTF8.self).unicodeScalars)
        var words: [[Unicode.Scalar]] = []
        var index = 0
        while index < scalars.count {
            guard ConsistencyNoShouting.isLetterOrNumber(scalars[index]) else {
                index += 1
                continue
            }
            let start = index
            while index < scalars.count, ConsistencyNoShouting.isLetterOrNumber(scalars[index]) {
                index += 1
            }
            /* An apostrophe joins the letters after it, and only letters, as many times as the word holds one. */
            while index + 1 < scalars.count, scalars[index] == "'" || scalars[index] == "\u{2019}",
                isLetter(scalars[index + 1])
            {
                index += 1
                while index < scalars.count, isLetter(scalars[index]) {
                    index += 1
                }
            }
            words.append(Array(scalars[start..<index]))
        }
        return words
    }

    /* Go's `unicode.IsLetter`: a scalar whose general category is a letter. */
    static func isLetter(_ scalar: Unicode.Scalar) -> Bool {
        switch scalar.properties.generalCategory {
            case .uppercaseLetter, .lowercaseLetter, .titlecaseLetter, .modifierLetter, .otherLetter:
                return true
            default:
                return false
        }
    }

    /*
     Whether an acronym's letters are, in order, the initials of the words that end at the parenthesis. The last word
     gives the last letter, and each letter before it comes from an earlier word, with only skippable small words
     between two that give letters. A small word may give a letter too, so Department of Energy (`DOE`) reads its `of`.
     Letters compare without case. Each answer is kept, so many small words before a long acronym are read once per
     letter and word.
     */
    static func spellsOut(_ acronym: String, words: [[Unicode.Scalar]]) -> Bool {
        guard !words.isEmpty else { return false }
        let letters = Array(acronym.lowercased().unicodeScalars)
        let initials = words.map { $0.first?.properties.lowercaseMapping.unicodeScalars.first }
        let skippable = words.map { skippableWords.contains(String(String.UnicodeScalarView($0)).lowercased()) }
        var answers = [Bool?](repeating: nil, count: letters.count * words.count)
        func spellsThrough(_ letterIndex: Int, _ wordIndex: Int) -> Bool {
            if let answer = answers[letterIndex * words.count + wordIndex] {
                return answer
            }
            var answer = false
            if initials[wordIndex] == letters[letterIndex] {
                answer = letterIndex == 0
                var previousIndex = wordIndex - 1
                while !answer, previousIndex >= 0 {
                    answer = spellsThrough(letterIndex - 1, previousIndex)
                    if !skippable[previousIndex] {
                        break
                    }
                    previousIndex -= 1
                }
            }
            answers[letterIndex * words.count + wordIndex] = answer
            return answer
        }
        return spellsThrough(letters.count - 1, words.count - 1)
    }
}

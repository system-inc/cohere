import Foundation
import SwiftSyntax

/*
 No all-caps words in comments: "don't shout" is a house standard. A file that already shouts makes the next writer
 come in braced and a little louder, until emphasis means nothing because everything has it, and "NEVER cache this"
 is usually a sentence hoping volume will carry a claim its reason should. The Swift form of
 `nexus/consistency-no-shouting`, held by the text rules corpus to one verdict in every language (#4b337jk,
 `internal/text_rules/conformance`, family `shouting`; #y8whqbe):
   - which words are acronyms is `policy/Shouting.json`, the one list every language reads (`ShoutingVocabulary`);
   - what counts as code is the TypeScript and Go rules' masks, ported here byte for byte: fences, indented code
     blocks, backticks, double-quoted and typographic quoted text and a quote that wraps a line, single-quoted tokens
     and phrases, `@example` blocks, and command lines, though a sentence wrapped onto a line opening with a command
     word, or one a comment opens on, is still read. Code wears backticks or quotes, and inside them nothing is read. A
     parenthesized aside on one line is blanked last, since an aside is never a raised voice;
   - an acronym the text spells out once, Retrieval Augmented Generation (`RAG`), passes everywhere in it, read as
     nexus's `findDefinedAcronyms` reads it (`ShoutingDefinitions`);
   - a run of `//` lines, each on the line after the last, is one text (`CommentText`), so a fence or a backtick span
     across lines masks what it holds, and each line is read past its slashes and the one space after them, as go/doc
     reads a `//` line, so an indented code block is measured by the writer's indentation;
   - a block comment is read without its delimiters, as the TypeScript rule reads one (#gzwa8xr), so a command line
     in a one-line block comment opens its line and is masked as one behind a gutter is;
   - Swift's own notations are not prose: the generated-code marker, `// Code generated ... DO NOT EDIT.`, whose
     text an external convention fixes (only before the first token, where tools look for it), and Xcode's
     `// MARK:`, whose word is the editor's;
   - each finding covers one word, with its end.

 Comments only, never string literals, though the house standard covers strings too: the TypeScript and Go rules
 read comments alone, and the corpus rules one verdict, with no case for a string. A string is also often a value
 whose capitals belong to someone else (an HTTP method, a SQL keyword, an environment key), which the masks above
 cannot tell from a raised voice without the backticks a comment gives them.

 No fix, deliberately, as in TypeScript: lowercasing the word leaves the sentence that needed shouting still weak,
 and the repair is usually to state the reason instead, which a rule cannot write.
 */
public struct ConsistencyNoShouting: FileRule {
    public static let ruleName = "cohere-swift/consistency-no-shouting"
    public let name = ruleName
    public let origin = RuleOrigin.house
    public let upstreamName: String? = nil

    let vocabulary: ShoutingVocabulary

    /* The vocabulary is handed in, loaded by the pipeline before anything is checked, never looked up here. */
    public init(vocabulary: ShoutingVocabulary) {
        self.vocabulary = vocabulary
    }

    static let space = UInt8(ascii: " ")
    static let tab = UInt8(ascii: "\t")
    static let newline = UInt8(ascii: "\n")
    static let backtick = UInt8(ascii: "`")
    static let doubleQuote = UInt8(ascii: "\"")
    static let singleQuote = UInt8(ascii: "'")

    public func findings(in file: ParsedFile) -> [FindingRecord] {
        let source = Array(file.source.utf8)
        let comments = CommentText.comments(in: file)
        let notation = Self.notationOffsets(of: comments, in: file)
        var findings: [FindingRecord] = []
        for text in CommentText.texts(
            of: comments,
            source: source,
            droppingOneSpace: true,
            cuttingBlockDelimiters: true,
        ) {
            var masked = text.map(\.byte)
            /* Nothing is reported without two capitals in a row, so most texts skip the masking. */
            guard Self.hasAdjacentUppercaseLetters(masked) else { continue }
            for (index, entry) in text.enumerated() where notation.marker.contains(entry.offset) {
                masked[index] = Self.space
            }
            Self.maskCodeQuotesAndCommands(&masked)
            /*
             A notation word is blanked after the code masks, since blanking it first would leave its line opening with
             four spaces, which the indented code block mask reads as code, hiding the prose after it.
             */
            for (index, entry) in text.enumerated() where notation.words.contains(entry.offset) {
                masked[index] = Self.space
            }
            /* Definitions are read before the parentheses are blanked, since a definition's acronym sits inside one. */
            let definedAcronyms = ShoutingDefinitions.definedAcronyms(in: masked)
            Self.maskParentheses(&masked)
            for word in Self.words(in: masked) {
                let spelled = String(decoding: masked[word], as: UTF8.self)
                guard !definedAcronyms.contains(spelled), vocabulary.isShouted(spelled) else { continue }
                let start = file.locations.location(for: AbsolutePosition(utf8Offset: text[word.lowerBound].offset))
                let end = file.locations.location(
                    for: AbsolutePosition(utf8Offset: text[word.upperBound - 1].offset + 1)
                )
                let message = RuleMessages.ConsistencyNoShouting.shoutingInComment(tokens: "\"\(spelled)\"")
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

    /*
     The file offsets of Swift's own notations in its comments, which are never read: a generated-code marker before
     the first token, all of it, set aside before the code masks run as go/doc sets it aside; and the `MARK` of a line
     comment that opens `MARK:`, the word alone, since what follows it is prose.
     */
    static func notationOffsets(
        of comments: [CommentText.Comment],
        in file: ParsedFile,
    ) -> (marker: Set<Int>, words: Set<Int>) {
        let firstToken =
            file.tree.firstToken(viewMode: .sourceAccurate)?.positionAfterSkippingLeadingTrivia.utf8Offset
            ?? file.source.utf8.count
        var marker = Set<Int>()
        var words = Set<Int>()
        for comment in comments where comment.isLineComment {
            if comment.offset < firstToken, isGeneratedMarker(comment.bytes) {
                marker.formUnion(comment.offset..<(comment.offset + comment.bytes.count))
                continue
            }
            var index = 0
            while index < comment.bytes.count, comment.bytes[index] == UInt8(ascii: "/") {
                index += 1
            }
            while index < comment.bytes.count, comment.bytes[index] == space || comment.bytes[index] == tab {
                index += 1
            }
            if comment.bytes[index...].starts(with: Array("MARK:".utf8)) {
                words.formUnion((comment.offset + index)..<(comment.offset + index + 4))
            }
        }
        return (marker, words)
    }

    /* Go's `^// Code generated .* DO NOT EDIT\.$`, the line go.dev/s/generatedcode says marks a file as generated. */
    static func isGeneratedMarker(_ bytes: [UInt8]) -> Bool {
        let opening = Array("// Code generated ".utf8)
        let closing = Array(" DO NOT EDIT.".utf8)
        return bytes.count >= opening.count + closing.count && bytes.starts(with: opening)
            && bytes.suffix(closing.count).elementsEqual(closing) && !bytes.contains(newline)
    }

    /* Whether two uppercase letters appear in a row: the shortest thing that can be reported, so a superset of it. */
    static func hasAdjacentUppercaseLetters(_ bytes: [UInt8]) -> Bool {
        var previousWasUppercase = false
        for byte in bytes {
            let isUppercase = byte >= UInt8(ascii: "A") && byte <= UInt8(ascii: "Z")
            if isUppercase && previousWasUppercase {
                return true
            }
            previousWasUppercase = isUppercase
        }
        return false
    }

    /* A byte an uppercase word is made of past its first letter: `[A-Z0-9_]`. */
    static func isUppercaseWordCharacter(_ byte: UInt8) -> Bool {
        (byte >= UInt8(ascii: "A") && byte <= UInt8(ascii: "Z"))
            || (byte >= UInt8(ascii: "0") && byte <= UInt8(ascii: "9")) || byte == UInt8(ascii: "_")
    }

    /*
     Each uppercase word in masked text the run rule leaves to be judged, as the range of its bytes, the shared Go
     package's `uppercaseTokens` (#1z7kbtz). A word is Go's `\b[A-Z][A-Z0-9_]*\b`, which matches only a whole run of
     ASCII word characters, so a run of them is a word when it opens with a capital and holds no lowercase.

     Words a hyphen or an ampersand joins are read whole first, as nexus's `findUppercaseTokens` reads them, its
     `\b[A-Z][A-Z0-9_]*(?:[-&][A-Z0-9_]+)*\b`: a word, then each joiner whose following run of word characters is not
     empty and holds no lowercase. A joined run with a digit anywhere or a part one letter long is an identifier and
     gives up no word, so a fact id, `F-PROMISE-13`, and a name, `AT&T`, are not shouting, while `WILL-NOT` has neither
     and each of its words is judged alone.
     */
    static func words(in masked: [UInt8]) -> [Range<Int>] {
        var words: [Range<Int>] = []
        var index = 0
        while index < masked.count {
            guard CommentText.isWordCharacter(masked[index]) else {
                index += 1
                continue
            }
            var end = wordEnd(in: masked, from: index)
            if isUppercaseWord(masked[index..<end]) {
                var parts = [index..<end]
                while end < masked.count, isJoiner(masked[end]) {
                    let partEnd = wordEnd(in: masked, from: end + 1)
                    guard partEnd > end + 1, masked[(end + 1)..<partEnd].allSatisfy(isUppercaseWordCharacter) else {
                        break
                    }
                    parts.append((end + 1)..<partEnd)
                    end = partEnd
                }
                if !isJoinedIdentifier(parts, in: masked) {
                    words.append(contentsOf: parts.filter { isUppercaseWord(masked[$0]) })
                }
            }
            index = end
        }
        return words
    }

    /* Where the run of ASCII word characters at `start` ends, `start` itself when there is none. */
    static func wordEnd(in bytes: [UInt8], from start: Int) -> Int {
        var end = start
        while end < bytes.count, CommentText.isWordCharacter(bytes[end]) {
            end += 1
        }
        return end
    }

    /* Whether a run of word characters is an uppercase word: it opens with a capital and holds no lowercase. */
    static func isUppercaseWord(_ bytes: ArraySlice<UInt8>) -> Bool {
        guard let first = bytes.first, first >= UInt8(ascii: "A"), first <= UInt8(ascii: "Z") else { return false }
        return bytes.allSatisfy(isUppercaseWordCharacter)
    }

    /* A byte that joins the parts of an uppercase run, a hyphen or an ampersand. */
    static func isJoiner(_ byte: UInt8) -> Bool {
        byte == UInt8(ascii: "-") || byte == UInt8(ascii: "&")
    }

    /* nexus's `isJoinedIdentifier`, given a run's parts: joined, with a digit anywhere or a part one letter long. */
    static func isJoinedIdentifier(_ parts: [Range<Int>], in bytes: [UInt8]) -> Bool {
        guard parts.count > 1 else { return false }
        return parts.contains { part in
            part.count == 1 || bytes[part].contains { $0 >= UInt8(ascii: "0") && $0 <= UInt8(ascii: "9") }
        }
    }

    /*
     Blanks everything that is code or quoted, in the order and the shapes of the shared Go masks
     (`maskCodeQuotesAndCommands`), so nothing inside it is read. Every masked byte becomes a space, one per byte,
     keeping each offset; a mask that can span lines keeps its line breaks, so the masks after it still see the lines.
     The parentheses are `maskParentheses`'s, run after the definitions are read.
     */
    static func maskCodeQuotesAndCommands(_ text: inout [UInt8]) {
        maskFences(&text)
        maskIndentedCodeBlocks(&text)
        maskBacktickSpans(&text)
        maskDoubleQuoted(&text)
        maskWrappedDoubleQuotes(&text)
        maskSingleQuotedTokens(&text)
        maskSingleQuotedPhrases(&text)
        maskExamples(&text)
        maskCommandLines(&text)
    }

    /*
     Every parenthesized span on a line, parentheses included, the shared Go package's `maskParentheses`: each `)`
     pairs with the nearest `(` before it on its line and every pair blanks, so a nested pair, or a closed pair inside
     an unclosed one, blanks; a parenthesis with no partner on its line blanks nothing.
     */
    static func maskParentheses(_ text: inout [UInt8]) {
        var openings: [Int] = []
        for index in text.indices {
            switch text[index] {
                case newline:
                    openings.removeAll()
                case UInt8(ascii: "("):
                    openings.append(index)
                case UInt8(ascii: ")"):
                    guard let opening = openings.popLast() else { continue }
                    blank(&text, opening..<(index + 1))
                default:
                    continue
            }
        }
    }

    static func blank(_ text: inout [UInt8], _ range: Range<Int>) {
        for index in range where text[index] != newline {
            text[index] = space
        }
    }

    /* The offset of the next `needle` at or after `start`, if there is one. */
    static func find(_ needle: [UInt8], in text: [UInt8], from start: Int) -> Int? {
        guard needle.count <= text.count, start <= text.count - needle.count else { return nil }
        return (start...(text.count - needle.count)).first { text[$0..<($0 + needle.count)].elementsEqual(needle) }
    }

    /* The lines of a text as ranges of it, line breaks left out. */
    static func lines(of text: [UInt8]) -> [Range<Int>] {
        var lines: [Range<Int>] = []
        var start = 0
        for (index, byte) in text.enumerated() where byte == newline {
            lines.append(start..<index)
            start = index + 1
        }
        lines.append(start..<text.count)
        return lines
    }

    /* "(?s)```.*?```": three backticks and the next three after them, anywhere on any line. An unclosed fence is not one. */
    static func maskFences(_ text: inout [UInt8]) {
        let fence = Array("```".utf8)
        var start = 0
        while let opening = find(fence, in: text, from: start) {
            guard let closing = find(fence, in: text, from: opening + 3) else { return }
            blank(&text, opening..<(closing + 3))
            start = closing + 3
        }
    }

    /*
     An indented code block, the markdown form of a fence: lines indented four spaces or a tab, opened after a blank
     line or at the start, running until a line that is not indented. A block comment's gutter, `*` and one space or
     tab, is set aside before the indentation is measured. An indented line straight after prose continues the
     paragraph and is read.
     */
    static func maskIndentedCodeBlocks(_ text: inout [UInt8]) {
        var previousIsBlank = true
        var insideBlock = false
        for line in lines(of: text) {
            let content = pastBlockCommentGutter(text, line)
            if text[content..<line.upperBound].allSatisfy(isWhitespace) {
                previousIsBlank = true
                continue
            }
            let isIndented =
                text[content..<line.upperBound].starts(with: [space, space, space, space]) || text[content] == tab
            insideBlock = isIndented && (insideBlock || previousIsBlank)
            previousIsBlank = false
            if insideBlock {
                blank(&text, line)
            }
        }
    }

    /*
     Where a line's text starts past a block comment's gutter alone, `^[ \t]*\*(?: |\t|$)`: leading spaces or tabs, the
     star and one space or tab. A line with no star is left whole, so its indentation can be measured.
     */
    static func pastBlockCommentGutter(_ text: [UInt8], _ line: Range<Int>) -> Int {
        var content = line.lowerBound
        while content < line.upperBound, text[content] == space || text[content] == tab {
            content += 1
        }
        guard content < line.upperBound, text[content] == UInt8(ascii: "*"),
            content + 1 == line.upperBound || text[content + 1] == space || text[content + 1] == tab
        else { return line.lowerBound }
        return min(content + 2, line.upperBound)
    }

    /* Whitespace as a line's blankness is judged, the ASCII part of JavaScript's set. */
    static func isWhitespace(_ byte: UInt8) -> Bool {
        byte == space || byte == tab || byte == UInt8(ascii: "\r") || byte == 0x0B || byte == 0x0C
    }

    /* "`[^`]*`": a backtick and the next one, across lines. A backtick with no partner is literal. */
    static func maskBacktickSpans(_ text: inout [UInt8]) {
        var start = 0
        while let opening = text[start...].firstIndex(of: backtick) {
            guard let closing = text[(opening + 1)...].firstIndex(of: backtick) else { return }
            blank(&text, opening..<(closing + 1))
            start = closing + 1
        }
    }

    /* The quote pairs the double-quote mask reads: straight, typographic double, and typographic single. */
    static let quotePairs: [(opening: [UInt8], closing: [UInt8])] = [
        ([doubleQuote], [doubleQuote]),
        (Array("\u{201C}".utf8), Array("\u{201D}".utf8)),
        (Array("\u{2018}".utf8), Array("\u{2019}".utf8)),
    ]

    /*
     `"[^"\n]*"|“[^”\n]*”|‘[^’\n]*’`: a quoted phrase on one line, whose words are a value quoted rather than the
     writer's voice. A typographic quote's opening mark is never an apostrophe, so both of its pairs are read too.
     */
    static func maskDoubleQuoted(_ text: inout [UInt8]) {
        var start = 0
        while start < text.count {
            guard let (opening, pair) = nextQuote(in: text, from: start) else { return }
            var closing = opening + pair.opening.count
            while closing < text.count, text[closing] != newline, !text[closing...].starts(with: pair.closing) {
                closing += 1
            }
            guard closing < text.count, text[closing] != newline else {
                start = opening + 1
                continue
            }
            blank(&text, opening..<(closing + pair.closing.count))
            start = closing + pair.closing.count
        }
    }

    /* The first quote at or after `start` that opens one of `quotePairs`, and its pair. */
    static func nextQuote(in text: [UInt8], from start: Int) -> (Int, (opening: [UInt8], closing: [UInt8]))? {
        for index in start..<text.count {
            if let pair = quotePairs.first(where: { text[index...].starts(with: $0.opening) }) {
                return (index, pair)
            }
        }
        return nil
    }

    /*
     A double-quoted phrase a comment wrapped onto the next line. After the one-line pass each line has at most one
     quote left, and only those leftovers pair, a line's with the very next line's, so a stray inch mark can only blank
     text and never unblank what the one-line pass masked.
     */
    static func maskWrappedDoubleQuotes(_ text: inout [UInt8]) {
        guard text.contains(newline), text.count(where: { $0 == doubleQuote }) >= 2 else { return }
        let lines = lines(of: text)
        for index in 0..<(lines.count - 1) {
            guard let opening = text[lines[index]].firstIndex(of: doubleQuote),
                let closing = text[lines[index + 1]].firstIndex(of: doubleQuote)
            else { continue }
            blank(&text, opening..<lines[index].upperBound)
            /* The closing quote is blanked with the rest, so it cannot also open a pair with the line after it. */
            blank(&text, lines[index + 1].lowerBound..<(closing + 1))
        }
    }

    /* A byte of a single-quoted token: `[A-Za-z0-9_.\-/]`. */
    static func isQuotedTokenCharacter(_ byte: UInt8) -> Bool {
        CommentText.isWordCharacter(byte) || byte == UInt8(ascii: ".") || byte == UInt8(ascii: "-")
            || byte == UInt8(ascii: "/")
    }

    /* `'[A-Za-z0-9_.\-/]+'`: a single-quoted token with no space inside, so an apostrophe in prose never opens one. */
    static func maskSingleQuotedTokens(_ text: inout [UInt8]) {
        var start = 0
        while let opening = text[start...].firstIndex(of: singleQuote) {
            var closing = opening + 1
            while closing < text.count, isQuotedTokenCharacter(text[closing]) {
                closing += 1
            }
            guard closing > opening + 1, closing < text.count, text[closing] == singleQuote else {
                start = opening + 1
                continue
            }
            blank(&text, opening..<(closing + 1))
            start = closing + 1
        }
    }

    /*
     A single-quoted phrase of any length on one line, the shared Go package's `maskSingleQuotedPhrases`: a quote opens
     only where no letter or digit comes before it and something other than a space comes after, and closes at the
     next quote on the line only where something other than a space comes before it and no letter or digit after, so
     an apostrophe inside a word opens nothing. Letters, digits and spaces are Unicode's.
     */
    static func maskSingleQuotedPhrases(_ text: inout [UInt8]) {
        guard text.count(where: { $0 == singleQuote }) >= 2 else { return }
        var opening = 0
        while opening < text.count {
            defer { opening += 1 }
            guard text[opening] == singleQuote, opensSingleQuote(text, at: opening) else { continue }
            /* The phrase holds no quote, so the first quote after the opening one, on its line, is the only closer. */
            var closing = opening + 1
            while closing < text.count, text[closing] != singleQuote, text[closing] != newline {
                closing += 1
            }
            guard closing < text.count, text[closing] == singleQuote, closesSingleQuote(text, at: closing) else {
                continue
            }
            blank(&text, opening..<(closing + 1))
            opening = closing
        }
    }

    /* Whether the quote at `index` can open a phrase: no letter or digit before it, and no space after it. */
    static func opensSingleQuote(_ text: [UInt8], at index: Int) -> Bool {
        if index > 0, isLetterOrNumber(scalar(endingAt: index, in: text)) {
            return false
        }
        guard index + 1 < text.count else { return false }
        return !scalar(startingAt: index + 1, in: text).properties.isWhitespace
    }

    /* Whether the quote at `index` can close a phrase: no space before it, and no letter or digit after it. */
    static func closesSingleQuote(_ text: [UInt8], at index: Int) -> Bool {
        if scalar(endingAt: index, in: text).properties.isWhitespace {
            return false
        }
        return index + 1 == text.count || !isLetterOrNumber(scalar(startingAt: index + 1, in: text))
    }

    /* Go's `unicode.IsLetter` or `unicode.IsNumber`: a scalar whose general category is a letter or a number. */
    static func isLetterOrNumber(_ scalar: Unicode.Scalar) -> Bool {
        switch scalar.properties.generalCategory {
            case .uppercaseLetter, .lowercaseLetter, .titlecaseLetter, .modifierLetter, .otherLetter, .decimalNumber,
                .letterNumber, .otherNumber:
                return true
            default:
                return false
        }
    }

    /* The scalar whose `UTF-8` starts at `index`, or U+FFFD where the bytes there are not one, as Go decodes them. */
    static func scalar(startingAt index: Int, in text: [UInt8]) -> Unicode.Scalar {
        var iterator = text[index...].makeIterator()
        var decoder = UTF8()
        if case .scalarValue(let scalar) = decoder.decode(&iterator) {
            return scalar
        }
        return "\u{FFFD}"
    }

    /* The scalar whose `UTF-8` ends just before `index`, or U+FFFD where the bytes there are not one. */
    static func scalar(endingAt index: Int, in text: [UInt8]) -> Unicode.Scalar {
        var start = index - 1
        while start > max(0, index - 4), text[start] & 0xC0 == 0x80 {
            start -= 1
        }
        var iterator = text[start..<index].makeIterator()
        var decoder = UTF8()
        if case .scalarValue(let scalar) = decoder.decode(&iterator), iterator.next() == nil {
            return scalar
        }
        return "\u{FFFD}"
    }

    /* Go's `\s`: space, tab, line feed, form feed and carriage return. */
    static func isRegexSpace(_ byte: UInt8) -> Bool {
        byte == space || byte == tab || byte == newline || byte == 0x0C || byte == UInt8(ascii: "\r")
    }

    /* Where a line's text starts past a doc comment's gutter, `^\s*\*?\s?`. */
    static func pastGutter(_ text: [UInt8], _ line: Range<Int>) -> Int {
        var index = line.lowerBound
        while index < line.upperBound, isRegexSpace(text[index]) {
            index += 1
        }
        if index < line.upperBound, text[index] == UInt8(ascii: "*") {
            index += 1
        }
        if index < line.upperBound, isRegexSpace(text[index]) {
            index += 1
        }
        return index
    }

    /* The lines under an `@example` tag, which are code whatever they look like, up to the next tag. */
    static func maskExamples(_ text: inout [UInt8]) {
        guard text.contains(UInt8(ascii: "@")) else { return }
        var insideExample = false
        for line in lines(of: text) {
            let content = text[pastGutter(text, line)..<line.upperBound]
            let tag = Array("@example".utf8)
            if content.starts(with: tag),
                content.count == tag.count || !CommentText.isWordCharacter(content[content.startIndex + tag.count])
            {
                insideExample = true
                blank(&text, line)
                continue
            }
            if insideExample, content.first == UInt8(ascii: "@"), content.count > 1,
                CommentText.isWordCharacter(content[content.startIndex + 1])
            {
                insideExample = false
            }
            if insideExample {
                blank(&text, line)
            }
        }
    }

    /* The commands a line can open with: `$`, or one of these and a space. */
    static let commandStarters = ["ahra", "git", "pnpm", "npm", "sqlite3", "curl"].map { Array($0.utf8) }

    /*
     A line that is plainly a command to run, past the gutter: `^\s*(\$|s\s+c\b)` always, and
     `^\s*(ahra|git|pnpm|npm|sqlite3|curl)\s` unless `commandWordReadsAsProse` reads it as a sentence that wrapped onto
     the word or that opens the text. The shared Go package's `blankCommandLines`: each line is read in the state the
     lines before it were left in, so a run of commands stays masked, each one following a blanked line.
     */
    static func maskCommandLines(_ text: inout [UInt8]) {
        let lines = lines(of: text)
        for (lineIndex, line) in lines.enumerated() {
            var index = pastGutter(text, line)
            while index < line.upperBound, isRegexSpace(text[index]) {
                index += 1
            }
            let rest = text[index..<line.upperBound]
            var isCommand = rest.first == UInt8(ascii: "$") || isStructureCommand(rest)
            if let starter = commandStarters.first(where: { starter in
                rest.starts(with: starter) && rest.count > starter.count
                    && isRegexSpace(rest[rest.startIndex + starter.count])
            }) {
                let opensText = lineIndex == 0 || (lineIndex == 1 && isOpeningDelimiterLine(text[lines[0]]))
                isCommand = !commandWordReadsAsProse(
                    in: text,
                    previousLine: opensText ? nil : lines[lineIndex - 1],
                    line: line,
                    afterWord: (index + starter.count + 1)..<line.upperBound,
                )
            }
            if isCommand {
                blank(&text, line)
            }
        }
    }

    /*
     The first line of a text holding nothing but a block comment's opening, the shared Go package's
     `openingDelimiterLine`, `^(?:(?:/\*+|\*+)[ \t]*)?$`: nothing, or a slash and its asterisks whole, as Go keeps a
     block comment's opening, or the asterisks left once its slash and first asterisk are cut, then spaces or tabs. A
     line a mask blanked is spaces, which this never matches, so code masked on the first line still reads as a blank
     before the line under it.
     */
    static func isOpeningDelimiterLine(_ line: ArraySlice<UInt8>) -> Bool {
        guard !line.isEmpty else { return true }
        var index = line.startIndex
        if line[index] == UInt8(ascii: "/") {
            index += 1
        }
        let stars = line[index...].prefix { $0 == UInt8(ascii: "*") }.count
        guard stars > 0 else { return false }
        return line[(index + stars)...].allSatisfy { $0 == space || $0 == tab }
    }

    /*
     The shared Go package's `commandWordReadsAsProse`, decision for decision: whether a line opening with a command
     word is a sentence, given the line before it as masked so far, nil where the line opens the text with nothing but
     a block comment's opening delimiter before it, the line, and what follows the word. The words are English too, so
     a rewrapped comment puts "git and go are stand-ins" at a line's start, and only a line passing both halves is read:
       - it continues a sentence: the line before it holds text that does not end in `.`, `:`, `!`, `?` or `;`, and the
         line sits no deeper than it, so a command after `Usage:`, after a blank or masked line, or in a table set in
         under a sentence stays masked;
       - what follows the word is not shaped like a command's arguments (`isCommandShaped`), reached through at most two
         lowercase words such as `git merge-base` takes as a subcommand. Prose reaches a capitalized word, a comma, or a
         third plain word first.
     The line that opens the text has no sentence before it to continue or to wrap out of, so the second half alone
     decides it: "curl stood in, on PATH" opening a comment is prose, and "curl -X POST" opening one is a command.
     */
    static func commandWordReadsAsProse(
        in text: [UInt8],
        previousLine: Range<Int>?,
        line: Range<Int>,
        afterWord: Range<Int>,
    ) -> Bool {
        if let previousLine {
            var previous = trimmingJavaScriptWhitespace(text[pastGutter(text, previousLine)..<previousLine.upperBound])
            /* A block comment's opening delimiter is no part of the sentence on its line. */
            if previous.starts(with: Array("/*".utf8)) {
                previous.removeFirst(2)
            }
            previous = trimmingJavaScriptWhitespace(previous.drop { $0 == UInt8(ascii: "*") })
            guard let last = previous.last, !Array(".:!?;".utf8).contains(last) else { return false }
            /* A sentence wraps back to where it started, never further in. */
            if indentation(text, line) > indentation(text, previousLine) {
                return false
            }
        }
        let words = fields(text[afterWord])
        for index in 0..<3 {
            if index == words.count || isCommandShaped(words[index]) {
                return false
            }
            if !isLowercaseWord(words[index]) {
                return true
            }
        }
        return true
    }

    /* How many spaces or tabs a line's text sits in from its block comment gutter, the Go package's `indentation`. */
    static func indentation(_ text: [UInt8], _ line: Range<Int>) -> Int {
        text[pastBlockCommentGutter(text, line)..<line.upperBound].prefix { $0 == space || $0 == tab }.count
    }

    /*
     Whether a word is shaped like a command's argument rather than prose: a flag, a path, a placeholder, a quoted or
     signed word, an assignment, a file name, a label, or a word wholly in capitals, as an SQL keyword after
     `sqlite3 db` is. A shout that early goes unread, the side to err on, since reading an argument as a shout is a
     false finding.
     */
    static func isCommandShaped(_ word: [UInt8]) -> Bool {
        guard let first = word.first else { return false }
        return Array("-<[\"'`+/~.".utf8).contains(first) || word.contains(UInt8(ascii: "/"))
            || word.contains(UInt8(ascii: "=")) || hasDotBetweenLetters(word) || word.last == UInt8(ascii: ":")
            || isUppercaseWord(word[...])
    }

    /* `[A-Za-z]\.[A-Za-z]`: a dot between letters, as in a file name like `PhiSocialUpload.ts`. */
    static func hasDotBetweenLetters(_ word: [UInt8]) -> Bool {
        guard word.count >= 3 else { return false }
        return (1..<(word.count - 1)).contains { index in
            word[index] == UInt8(ascii: ".") && isAsciiLetter(word[index - 1]) && isAsciiLetter(word[index + 1])
        }
    }

    /* `[A-Za-z]`. */
    static func isAsciiLetter(_ byte: UInt8) -> Bool {
        (byte >= UInt8(ascii: "a") && byte <= UInt8(ascii: "z"))
            || (byte >= UInt8(ascii: "A") && byte <= UInt8(ascii: "Z"))
    }

    /* `^[a-z][a-z-]*$`: a word an argument cannot be, a lowercase word, possibly hyphenated, as a subcommand is. */
    static func isLowercaseWord(_ word: [UInt8]) -> Bool {
        guard let first = word.first, first >= UInt8(ascii: "a"), first <= UInt8(ascii: "z") else { return false }
        return word.allSatisfy { ($0 >= UInt8(ascii: "a") && $0 <= UInt8(ascii: "z")) || $0 == UInt8(ascii: "-") }
    }

    /* Go's `strings.Fields`: the runs between Unicode whitespace, each as its bytes. */
    static func fields(_ bytes: ArraySlice<UInt8>) -> [[UInt8]] {
        String(decoding: bytes, as: UTF8.self).unicodeScalars.split(whereSeparator: \.properties.isWhitespace).map {
            Array(String(String.UnicodeScalarView($0)).utf8)
        }
    }

    /* Go's `text.TrimWhitespace`, JavaScript's `trim`: the bytes without JavaScript's whitespace at either end. */
    static func trimmingJavaScriptWhitespace<Bytes: Collection<UInt8>>(_ bytes: Bytes) -> [UInt8] {
        let scalars = String(decoding: bytes, as: UTF8.self).unicodeScalars
        guard let first = scalars.firstIndex(where: { !isJavaScriptWhitespace($0) }),
            let last = scalars.lastIndex(where: { !isJavaScriptWhitespace($0) })
        else { return [] }
        return Array(String(String.UnicodeScalarView(scalars[first...last])).utf8)
    }

    /* JavaScript's whitespace, what `\s` matches and `trim` removes: ECMAScript's WhiteSpace and LineTerminator. */
    static func isJavaScriptWhitespace(_ scalar: Unicode.Scalar) -> Bool {
        switch scalar.value {
            case 0x09, 0x0B, 0x0C, 0x20, 0xA0, 0xFEFF, 0x1680, 0x2000...0x200A, 0x202F, 0x205F, 0x3000,
                0x0A, 0x0D, 0x2028, 0x2029:
                return true
            default:
                return false
        }
    }

    /* `s\s+c\b`: the structure command, `s c`, with any run of spaces between. */
    static func isStructureCommand(_ rest: ArraySlice<UInt8>) -> Bool {
        guard rest.first == UInt8(ascii: "s") else { return false }
        var index = rest.startIndex + 1
        guard index < rest.endIndex, isRegexSpace(rest[index]) else { return false }
        while index < rest.endIndex, isRegexSpace(rest[index]) {
            index += 1
        }
        guard index < rest.endIndex, rest[index] == UInt8(ascii: "c") else { return false }
        return index + 1 == rest.endIndex || !CommentText.isWordCharacter(rest[index + 1])
    }
}

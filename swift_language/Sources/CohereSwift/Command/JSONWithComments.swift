import Foundation

/*
 JSON with comments, the shape `Cohere.jsonc` is written in, as tsconfig and Adamic.jsonc are: `//` line comments,
 block comments and trailing commas before a `]` or `}`, each outside a string. `plainJSON(from:)` makes each of them
 spaces and leaves every other byte at its offset, newlines inside a block comment included, so a decoder's line and
 column still point into the file as written. A string is read through its escapes, so a `//` inside one, or a quote
 after a backslash, stays as it is. It reads as the Go engine's reader does (modules/adamic_project/jsonc.go), so the
 two engines read one file alike.

 Foundation's `json5Allowed` is not used: JSON5 reads more than this, unquoted keys, single quotes and hexadecimal
 numbers among it, and a file the Swift engine read while the Go engine refused it would be two verdicts on one file.
 */
enum JSONWithComments {
    /* A block comment that is never closed, named by the line it opens on. */
    struct UnclosedComment: Error, Equatable, CustomStringConvertible {
        var line: Int

        var description: String { "the block comment opened on line \(line) is never closed" }
    }

    private static let quote = UInt8(ascii: "\"")
    private static let backslash = UInt8(ascii: "\\")
    private static let slash = UInt8(ascii: "/")
    private static let asterisk = UInt8(ascii: "*")
    private static let comma = UInt8(ascii: ",")
    private static let space = UInt8(ascii: " ")
    private static let newline = UInt8(ascii: "\n")
    private static let carriageReturn = UInt8(ascii: "\r")
    private static let tab = UInt8(ascii: "\t")

    /* The file's bytes as plain JSON, its comments and trailing commas made spaces. */
    static func plainJSON(from data: Data) throws -> Data {
        var bytes = [UInt8](data)
        try blankComments(in: &bytes)
        blankTrailingCommas(in: &bytes)
        return Data(bytes)
    }

    /* Each comment's bytes made spaces, except a block comment's line breaks, which keep every later line's number. */
    private static func blankComments(in bytes: inout [UInt8]) throws {
        var inString = false
        var index = 0
        while index < bytes.count {
            let byte = bytes[index]
            let next = index + 1 < bytes.count ? bytes[index + 1] : nil
            if inString {
                /* An escape's second byte is passed over, so an escaped quote never ends the string. */
                if byte == backslash {
                    index += 1
                }
                else if byte == quote {
                    inString = false
                }
            }
            else if byte == quote {
                inString = true
            }
            else if byte == slash, next == slash {
                while index < bytes.count, bytes[index] != newline {
                    bytes[index] = space
                    index += 1
                }
                continue
            }
            else if byte == slash, next == asterisk {
                guard let end = end(ofBlockCommentAt: index, in: bytes) else {
                    throw UnclosedComment(line: bytes[..<index].count(where: { $0 == newline }) + 1)
                }
                for position in index..<end where bytes[position] != newline && bytes[position] != carriageReturn {
                    bytes[position] = space
                }
                index = end
                continue
            }
            index += 1
        }
    }

    /* The offset just past the `*` and `/` that close the block comment opening at `start`, or nil when none does. */
    private static func end(ofBlockCommentAt start: Int, in bytes: [UInt8]) -> Int? {
        var index = start + 2
        while index + 1 < bytes.count {
            if bytes[index] == asterisk && bytes[index + 1] == slash {
                return index + 2
            }
            index += 1
        }
        return nil
    }

    /*
     Each trailing comma made a space, over bytes with no comments left, so the next byte that is not white space is
     found by skipping white space alone. A comma is trailing when a `]` or `}` follows it and a value comes before it,
     so `[,]` stays for the decoder to refuse.
     */
    private static func blankTrailingCommas(in bytes: inout [UInt8]) {
        var inString = false
        var previous: UInt8 = 0
        var index = 0
        while index < bytes.count {
            let byte = bytes[index]
            if inString {
                if byte == backslash {
                    index += 1
                }
                else if byte == quote {
                    inString = false
                    previous = byte
                }
            }
            else if byte == quote {
                inString = true
            }
            else if byte == comma, ![UInt8(ascii: "["), UInt8(ascii: "{"), comma].contains(previous),
                closesNext(after: index, in: bytes)
            {
                bytes[index] = space
            }
            else if !isWhiteSpace(byte) {
                previous = byte
            }
            index += 1
        }
    }

    /* Whether the first byte after `index` that is not white space closes an array or an object. */
    private static func closesNext(after index: Int, in bytes: [UInt8]) -> Bool {
        var next = index + 1
        while next < bytes.count, isWhiteSpace(bytes[next]) {
            next += 1
        }
        return next < bytes.count && (bytes[next] == UInt8(ascii: "]") || bytes[next] == UInt8(ascii: "}"))
    }

    /* Whether a byte is white space between JSON's tokens. */
    private static func isWhiteSpace(_ byte: UInt8) -> Bool {
        byte == space || byte == tab || byte == carriageReturn || byte == newline
    }
}

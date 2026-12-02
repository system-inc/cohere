import Foundation
import Testing

@testable import CohereSwift

/*
 Each shape `JSONWithComments` reads, as the bytes it leaves: a comment or a trailing comma becomes spaces, every other
 byte stays at its offset, and what sits inside a string is never touched.
 */
struct JSONWithCommentsTests {
    static func plain(_ text: String) throws -> String {
        String(decoding: try JSONWithComments.plainJSON(from: Data(text.utf8)), as: UTF8.self)
    }

    @Test func aLineCommentBecomesSpacesUpToItsLineBreak() throws {
        #expect(try Self.plain("{} // done\n") == "{}        \n")
    }

    @Test func aBlockCommentBecomesSpacesAndKeepsItsLineBreaks() throws {
        #expect(try Self.plain("{/* one\r\ntwo */}") == "{      \r\n      }")
    }

    @Test func aTrailingCommaBecomesASpace() throws {
        #expect(try Self.plain(#"{"a":[1,2,],}"#) == #"{"a":[1,2 ] }"#)
        /* Before a comment, too: the comment is spaces by the time the comma is judged. */
        #expect(try Self.plain("[1, // last\n]") == "[1" + String(repeating: " ", count: 9) + "\n]")
    }

    /* No value comes before these commas, so they stay for the decoder to refuse. */
    @Test func aCommaWithNoValueBeforeItStays() throws {
        #expect(try Self.plain("[,]") == "[,]")
        #expect(try Self.plain("[1,,]") == "[1,,]")
    }

    @Test func commentMarksAndCommasInsideAStringStay() throws {
        let text = #"{"a":"x // y /* z */ ,]","b":"q\" // r,}"}"#
        #expect(try Self.plain(text) == text)
    }

    @Test func anUnclosedBlockCommentIsRefusedWithItsLine() throws {
        #expect(throws: JSONWithComments.UnclosedComment(line: 3)) {
            try JSONWithComments.plainJSON(from: Data("{\n\"a\": 1\n/* open\n}\n".utf8))
        }
        do {
            _ = try RuleConfiguration.parse(Data("{\n\n  /* open */ /* again\n}".utf8), path: "/p/Cohere.jsonc")
            Issue.record("a file whose comment is never closed was read")
        }
        catch {
            #expect("\(error)" == "reading /p/Cohere.jsonc: the block comment opened on line 3 is never closed")
        }
    }
}

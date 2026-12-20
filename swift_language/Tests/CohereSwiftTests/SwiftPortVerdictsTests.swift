import Foundation
import Testing

@testable import CohereSwift

/*
 `SwiftPortVerdicts.json` gives every TypeScript rule of our own (`nexus/`, `structure/`, `base/`) one Swift verdict,
 and the rule catalog (#gawdsvx) is generated from it, so the file must not drift from either registry.
 Its match to the TypeScript registry, a row for every rule of our own cohere-go registers and none for a rule it
 doesn't, is held by Go's TestEveryRuleThatTakesASwiftVerdictHasOne in internal/documentation_data, which reads the
 live registry, so a `Name:` in a rule file the registry never registers needs no row. These tests hold what
 Swift alone can judge: the rows decode, none is named twice, they are sorted, and each Swift rule a row names is
 one cohere-swift registers.
 */
struct SwiftPortVerdictsTests {
    enum Verdict: String, Decodable {
        case ported = "Ported"
        case port = "Port"
        case compiler = "Compiler"
        case formatter = "Formatter"
        case notApplicable = "NotApplicable"
    }

    struct Row: Decodable {
        var typeScriptRule: String
        var verdict: Verdict
        var swiftRule: String?
        var reason: String?
    }

    static let packageRoot = URL(fileURLWithPath: #filePath)
        .deletingLastPathComponent().deletingLastPathComponent().deletingLastPathComponent()

    /* Decoding refuses a verdict outside the five, which is the unknown-verdict check. */
    static func rows() throws -> [Row] {
        try JSONDecoder().decode(
            [Row].self,
            from: Data(contentsOf: packageRoot.appendingPathComponent("SwiftPortVerdicts.json")),
        )
    }

    @Test func eachRuleIsNamedOnceAndTheRowsAreSorted() throws {
        let names = try Self.rows().map(\.typeScriptRule)
        #expect(!names.isEmpty, "SwiftPortVerdicts.json holds no row")
        let duplicates = Dictionary(grouping: names, by: \.self).filter { $0.value.count > 1 }.keys.sorted()
        #expect(duplicates.isEmpty, "named twice: \(duplicates)")
        #expect(names == names.sorted(), "rows are sorted by typeScriptRule")
    }

    /* A Ported row names the Swift rule that carries it, and that rule exists; every other row says why in a sentence. */
    @Test func eachVerdictCarriesWhatItClaims() throws {
        let swiftRules = Set(RuleRegistry.allNames)
        for row in try Self.rows() {
            if let swiftRule = row.swiftRule {
                #expect(
                    swiftRules.contains(swiftRule),
                    "\(row.typeScriptRule) names \(swiftRule), which cohere-swift does not register",
                )
            }
            if row.verdict == .ported {
                #expect(row.swiftRule != nil, "\(row.typeScriptRule) is Ported but names no Swift rule")
            }
            else {
                #expect(
                    !(row.reason ?? "").trimmingCharacters(in: .whitespaces).isEmpty,
                    "\(row.typeScriptRule) needs a reason",
                )
            }
        }
    }
}

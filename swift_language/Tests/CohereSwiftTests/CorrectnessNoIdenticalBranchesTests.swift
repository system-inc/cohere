import Foundation
import SwiftParser
import Testing

@testable import CohereSwift

/*
 `correctness-no-identical-branches` both ways. Each case returns its findings as the source text each one covers, so a
 finding on the wrong `if` of a chain fails rather than passing on its count. Whole sites come first, written the way
 app code is: the shape the TypeScript rule was born on, as a Swift order builder; an `else if` chain in a `Void`
 method, a decoder's `if let` chain, a builder chain, a one-ternary getter and a border, each with one branch copied
 over another and as written; the shape of the one finding the rule's first survey made, before and after its
 repair; and `?? fallback : fallback` ternaries, which look like this shape to a regular expression and are not.
 Then the original's own cases, each one ported, then the places Swift needs its own exactness.
 */
struct CorrectnessNoIdenticalBranchesTests {
    /* Every finding as the text of its span, for a file the rule agrees to read, as the pipeline runs it. */
    static func findings(_ source: String) -> [String] {
        let file = ParsedFile(
            url: URL(fileURLWithPath: "/fixture/Subject.swift"),
            targetName: "Fixture",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 0,
        )
        let rule = CorrectnessNoIdenticalBranches()
        let found = rule.findings(in: file)
        #expect(found.isEmpty || rule.applies(to: file), "the prefilter must never hide a finding")
        let utf8 = Array(source.utf8)
        var lineStarts = [0]
        for (offset, byte) in utf8.enumerated() where byte == UInt8(ascii: "\n") {
            lineStarts.append(offset + 1)
        }
        return found.map { finding in
            #expect(finding.fixes.isEmpty && finding.suggestions.isEmpty, "the rule never fixes")
            #expect(finding.messageId == "identicalBranches")
            #expect(finding.rule == "cohere-swift/correctness-no-identical-branches")
            guard let endLine = finding.endLine, let endColumn = finding.endColumn else { return "no end" }
            let start = lineStarts[finding.line - 1] + finding.column - 1
            let end = lineStarts[endLine - 1] + endColumn - 1
            return String(decoding: utf8[start..<end], as: UTF8.self)
        }
    }

    // MARK: Whole sites

    /*
     The shape of the TypeScript rule's first finding, written as the Swift a print order builder would be: `glossy`
     picked `"gloss"` either way, and the fix sends `"matte"` on the false side. The other ternaries beside it differ
     and stay silent.
     */
    static func printOrder(falseFinish: String) -> String {
        """
        func buildOrder(uploadedUrl: String?, paperVersion: String, glossy: Bool, hasBorder: Bool, size: String, caption: String) -> [String: Any] {
            let isLegacy = paperVersion == "2.0"
            if let uploadedUrl {
                let productType = isLegacy ? "print_classic" : glossy ? "print_photo_gloss" : "print_photo"
                let effectiveSize = isLegacy ? (hasBorder ? "4x6" : "5x7") : size
                return [
                    "type": productType,
                    "image": uploadedUrl,
                    "options": [
                        ["name": "caption", "value": caption],
                        ["name": "size", "value": effectiveSize],
                        ["name": "finish", "value": glossy ? "gloss" : \(falseFinish)],
                    ],
                ]
            }
            else {
                let productType = isLegacy ? "print_classic" : glossy ? "poster_gloss" : "poster"
                return [
                    "type": productType,
                    "options": [
                        ["name": "caption", "value": caption],
                        ["name": "size", "value": isLegacy ? "5x7" : size],
                        ["name": "finish", "value": glossy ? "gloss" : \(falseFinish)],
                    ],
                ]
            }
        }
        """
    }

    @Test func printOrderFiresOnBothBuildersBeforeTheFix() {
        #expect(
            Self.findings(Self.printOrder(falseFinish: "\"gloss\"")) == [
                #"glossy ? "gloss" : "gloss""#, #"glossy ? "gloss" : "gloss""#,
            ]
        )
    }

    @Test func printOrderIsSilentAfterTheFix() {
        #expect(Self.findings(Self.printOrder(falseFinish: "\"matte\"")).isEmpty)
    }

    /*
     A map view's `applyBasemap()`: a three-arm chain in a `Void` method. As written every arm differs. With the last
     arm copied from the middle one, only `isOffline` is ignored, so the finding starts at its `if`.
     */
    static func applyBasemap(lastArm: String) -> String {
        """
        private func applyBasemap() {
            let tint = self.style.tint
            if self.isOffline, self.style == .satellite, let tiles = self.cachedTiles {
                self.mapView?.layer.overlay.background = .solid(
                    CGColor(red: 0, green: 0, blue: 0, alpha: 1))
                tiles.region = self.visibleRegion
                self.layers?.base = .tiles(tiles)
            }
            else if self.isOffline {
                self.mapView?.layer.overlay.background = .solid(
                    CGColor(red: 0, green: 0, blue: 0, alpha: 1))
                self.layers?.base = .flat(self.offlineShade())
            }
            else {
        \(lastArm)
            }
        }
        """
    }

    @Test func applyBasemapFiresWhenTheLastArmIsACopy() {
        let copied = """
                    // Copied from the arm above and never edited.
                    self.mapView?.layer.overlay.background =
                        .solid(CGColor(red: 0, green: 0, blue: 0, alpha: 1))
                    self.layers?.base = .flat(self.offlineShade())
            """
        let expected = """
            if self.isOffline {
                    self.mapView?.layer.overlay.background = .solid(
                        CGColor(red: 0, green: 0, blue: 0, alpha: 1))
                    self.layers?.base = .flat(self.offlineShade())
                }
                else {
                    // Copied from the arm above and never edited.
                    self.mapView?.layer.overlay.background =
                        .solid(CGColor(red: 0, green: 0, blue: 0, alpha: 1))
                    self.layers?.base = .flat(self.offlineShade())
                }
            """
        #expect(Self.findings(Self.applyBasemap(lastArm: copied)) == [expected])
    }

    @Test func applyBasemapIsSilentAsWritten() {
        let written = """
                    // Online, the live style draws its own ground, shaded to match when dimmed.
                    self.mapView?.layer.overlay.background =
                        self.mapView?.isDimmed == true
                        ? .solid(CGColor(red: 0, green: 0, blue: 0, alpha: 1)) : .solid(tint.cgColor)
                    self.layers?.base = nil
            """
        #expect(Self.findings(Self.applyBasemap(lastArm: written)).isEmpty)
    }

    /*
     A setting value's decoder, a chain of `if let` attempts in an initializer. Its arms use the names they bind, so
     the bindings keep the chain silent. With the `[String]` arm's body copied from the fallback, the branch no longer
     reads `tags`, the binding cannot reach it, and the attempt chooses nothing.
     */
    static func settingValue(tagsArm: String) -> String {
        """
        init(from decoder: any Decoder) throws {
            let container = try decoder.singleValueContainer()
            if let enabled = try? container.decode(Bool.self) {
                self = .toggle(enabled)
            }
            else if let amount = try? container.decode(Int.self) {
                self = .count(amount)
            }
            else if let tags = try? container.decode([String].self) {
                \(tagsArm)
            }
            else {
                self = .label(try container.decode(String.self))
            }
        }
        """
    }

    @Test func settingValueFiresWhenABoundArmIsACopyOfTheFallback() {
        #expect(
            Self.findings(Self.settingValue(tagsArm: "self = .label(try container.decode(String.self))")) == [
                """
                if let tags = try? container.decode([String].self) {
                        self = .label(try container.decode(String.self))
                    }
                    else {
                        self = .label(try container.decode(String.self))
                    }
                """
            ]
        )
    }

    @Test func settingValueIsSilentAsWritten() {
        #expect(Self.findings(Self.settingValue(tagsArm: "self = .tags(tags)")).isEmpty)
    }

    /*
     A `@ViewBuilder` chain choosing what a photo gallery's sidebar shows. With the last two arms the same, a builder
     still gives each arm its own identity, so flipping between them rebuilds the view: the chain is left alone. The
     very same arms in a `Void` method choose nothing, and fire.
     */
    static func gallerySidebar(declaration: String) -> String {
        """
        \(declaration) {
            if let album = self.gallery.selectedAlbum {
                AlbumDetail(gallery: self.gallery, album: album)
                    .id(album.id)
            }
            else if self.gallery.selection == GalleryNode.sharedId {
                Placeholder(
                    symbol: "person.2",
                    title: "Shared",
                    text: "Albums shared with you appear here."
                )
            }
            else {
                Placeholder(
                    symbol: "person.2",
                    title: "Shared",
                    text: "Albums shared with you appear here."
                )
            }
        }
        """
    }

    @Test func gallerySidebarChainUnderAViewBuilderIsSilent() {
        #expect(
            Self.findings(Self.gallerySidebar(declaration: "@ViewBuilder\nprivate var selected: some View")).isEmpty
        )
        #expect(Self.findings(Self.gallerySidebar(declaration: "var body: some View")).isEmpty)
    }

    @Test func gallerySidebarChainInAVoidMethodFires() {
        #expect(Self.findings(Self.gallerySidebar(declaration: "func showSelection()")).count == 1)
    }

    /*
     A netstring reader's length state, the shape of the one finding the rule's first survey made: the last two arms
     both `restart()`, each with its own comment, so the separator test chooses nothing. Merged into one `else` that
     keeps both reasons, the chain is silent.
     */
    static func netstringLength(tail: String) -> String {
        """
        mutating func consume(_ byte: UInt8) {
            switch phase {
            case .length:
                if byte >= 0x30 && byte <= 0x39 { // a digit of the length
                    length = length * 10 + Int(byte - 0x30)
                }
                else if byte == 0x3a { // ':' ends the length
                    body.removeAll(keepingCapacity: true)
                    phase = .body
                }
        \(tail)
            default:
                break
            }
        }
        """
    }

    @Test func netstringLengthChainFiresOnItsTwoRestarts() {
        let tail = """
                    else if byte == 0x2c || byte == 0x0a || byte == 0x00 {
                        // A ',' or a line end before any ':' leaves no length to read.
                        restart()
                    }
                    else {
                        // Anything else in a length is not a digit: start over.
                        restart()
                    }
            """
        #expect(
            Self.findings(Self.netstringLength(tail: tail)) == [
                """
                if byte == 0x2c || byte == 0x0a || byte == 0x00 {
                            // A ',' or a line end before any ':' leaves no length to read.
                            restart()
                        }
                        else {
                            // Anything else in a length is not a digit: start over.
                            restart()
                        }
                """
            ]
        )
    }

    @Test func netstringLengthChainIsSilentMerged() {
        let tail = """
                    else {
                        // A separator before any ':' leaves no length, and any other byte is not a digit: start over either way.
                        restart()
                    }
            """
        #expect(Self.findings(Self.netstringLength(tail: tail)).isEmpty)
    }

    /* A getter that is one ternary: as written it differs; copied, the reduced-motion flag does nothing. */
    @Test func aFadeDurationGetter() {
        #expect(Self.findings("var fadeDuration: TimeInterval { Self.reduceMotion ? 0 : 0.35 }").isEmpty)
        #expect(
            Self.findings("var fadeDuration: TimeInterval { Self.reduceMotion ? 0.35 : 0.35 }") == [
                "Self.reduceMotion ? 0.35 : 0.35"
            ]
        )
    }

    /* A filter bar's border: a ternary is one value of one type, so it is judged inside a builder too. */
    @Test func aFilterBarBorderInsideAViewBuilder() {
        let source = """
            var body: some View {
                VStack {
                    Text("Filters")
                }
                .overlay(
                    Capsule(style: .continuous)
                        .strokeBorder(Color.secondary.opacity(self.isCompact ? 0 : 0.2), lineWidth: 1)
                )
            }
            """
        #expect(Self.findings(source).isEmpty)
        #expect(
            Self.findings(source.replacingOccurrences(of: "? 0 :", with: "? 0.2 :")) == [
                "self.isCompact ? 0.2 : 0.2"
            ]
        )
    }

    /*
     Lookalikes of a kind the rule's first survey found fourteen of: a fallback after `??` sits right before the `:`,
     so a regular expression sees `x : x`. The fold groups `??` above the ternary, as the compiler does, and none
     matches.
     */
    @Test func nilCoalescingFallbacksAreNotThisShape() {
        let source = """
            let retries = options.count > 2 ? Int(options[2]) ?? 3 : 3
            let score = rated ? scores[item.id] ?? 0 : 0
            let shift = dragging?.id == card.id ? dragging?.shift ?? .zero : .zero
            let anchor = resizing?.id == card.id ? resizing?.anchor ?? card : card
            let window = isZoomed ? zoomedRange ?? visibleRange : visibleRange
            let weight = column < widths.count ? widths[column].map { scale[$0] } ?? fallback : fallback
            let padded = name.count >= 24 ? name : name + String(repeating: " ", count: 24 - name.count)
            let track = requested == "first" ? tracks.first : tracks.first { $0.id == requested }
            let fill = step == 0 ? Color.accentColor : Color.accentColor.opacity(0.6)
            """
        #expect(Self.findings(source).isEmpty)
    }

    // MARK: The original's cases, ported

    @Test func ifAndElseDoingTheSameThing() {
        #expect(
            Self.findings(
                "func run(ready: Bool) {\n    if ready {\n        start()\n    }\n    else {\n        start()\n    }\n}"
            ) == [
                "if ready {\n        start()\n    }\n    else {\n        start()\n    }"
            ]
        )
    }

    /* Structure, not text: line breaks, spacing and comments inside the branches do not count. */
    @Test func branchesDifferingOnlyInWhitespaceAndComments() {
        let source = """
            func run(ready: Bool, count: Int) {
                if ready {
                    // keep it
                    save("count", count + 1)
                }
                else {
                    save( "count" ,
                        count + 1 /* again */ )
                }
            }
            """
        #expect(Self.findings(source).count == 1)
    }

    @Test func branchesThatOnlyExit() {
        let source = """
            func run(ready: Bool, items: [Int]) throws {
                if ready { return } else { return }
                for item in items {
                    if item > 1 { continue } else { continue }
                    if item > 2 { break } else { break }
                    if item > 3 { throw Failure.bad } else { throw Failure.bad }
                }
            }
            """
        #expect(
            Self.findings(source) == [
                "if ready { return } else { return }",
                "if item > 1 { continue } else { continue }",
                "if item > 2 { break } else { break }",
                "if item > 3 { throw Failure.bad } else { throw Failure.bad }",
            ]
        )
    }

    /* Every branch of the chain is the same, so the finding covers the whole chain once. */
    @Test func anElseIfChainWhoseEveryBranchIsTheSame() {
        #expect(
            Self.findings(
                "func run(a: Bool, b: Bool) {\n    if a { start() }\n    else if b { start() }\n    else { start() }\n}"
            ) == [
                "if a { start() }\n    else if b { start() }\n    else { start() }"
            ]
        )
    }

    /* Only `b` is ignored, so the finding starts at its `if`. */
    @Test func anElseIfChainWhoseLastConditionIsIgnored() {
        #expect(
            Self.findings(
                "func run(a: Bool, b: Bool) {\n    if a { stop() }\n    else if b { start() }\n    else { start() }\n}"
            ) == [
                "if b { start() }\n    else { start() }"
            ]
        )
    }

    @Test func ternaryChains() {
        #expect(Self.findings(#"let mode = a ? "pro" : b ? "pro" : "pro""#) == [#"a ? "pro" : b ? "pro" : "pro""#])
        #expect(Self.findings(#"let mode = a ? "std" : (b ? "pro" : "pro")"#) == [#"b ? "pro" : "pro""#])
        #expect(
            Self.findings(#"let mode = a ? ("pro") : (b ? "pro" : "pro")"#) == [#"a ? ("pro") : (b ? "pro" : "pro")"#]
        )
    }

    @Test func parenthesesAroundOneTernaryBranch() {
        #expect(Self.findings("let next = a ? (count + 1) : count + 1") == ["a ? (count + 1) : count + 1"])
    }

    @Test func emptyCollectionsAndLiteralsWrittenTwoWays() {
        let source = """
            let list = ready ? [] : [ ]
            let entry = ready
                ? ["name": "prompt", "value": prompt]
                : [
                    "name": "prompt",
                    "value": prompt
                ]
            """
        #expect(Self.findings(source).count == 2)
    }

    /* The rare `if` whose first branch holds the same `if` as its `else`: `a` is ignored, and the whole statement is the finding. */
    @Test func anIfWhoseElseIsTheSameIfAsItsBranch() {
        #expect(
            Self.findings(
                "func run(a: Bool, c: Bool) {\n    if a { if c { p() } else { q() } } else if c { p() } else { q() }\n}"
            ) == [
                "if a { if c { p() } else { q() } } else if c { p() } else { q() }"
            ]
        )
    }

    /* Each condition still chooses between `start` and `stop`: this is `if a || b` written long. */
    @Test func twoEqualBranchesFollowedByADifferentOne() {
        #expect(
            Self.findings(
                "func run(a: Bool, b: Bool) {\n    if a { start() }\n    else if b { start() }\n    else { stop() }\n}"
            ).isEmpty
        )
    }

    @Test func chainsWithNoFinalElseAndUnequalNeighbours() {
        let source = """
            func run(a: Bool, b: Bool, c: Bool) {
                if a { start() }
                else if b { start() }
                if a { start() }
                else if b { stop() }
                else if c { start() }
                if a { start() }
                start()
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    /* Empty branches are another rule's, and commented ones carry the only difference an empty branch can carry. */
    @Test func emptyBranches() {
        let source = """
            func run(ready: Bool) {
                if ready {} else {}
                if ready {
                    // handled by the caller
                }
                else {
                    // nothing to do
                }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    @Test func tokensThatDiffer() {
        let source = """
            let sign = ready ? -1 : +1
            let name = ready ? item.name : item?.name
            let pattern = ready ? /a b/ : /a  b/
            let text = ready ? "a /* b */ c" : "a  c"
            let quoted = ready ? "pro" : #"pro"#
            let list = ready ? [prompt] : [prompt,]
            func run(ready: Bool, count: Int) {
                if ready { let value = 1; use(value) } else { var value = 1; use(value) }
                if ready { save("count", count + 1) } else { save("count", count - 1) }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    /* `switch` is declined by decision, as the original declines it. */
    @Test func switchWhoseEveryCaseIsTheSame() {
        let source = """
            func run(kind: String) {
                switch kind {
                case "a": start()
                default: start()
                }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    // MARK: Where Swift needs its own exactness

    /* Swift narrows nothing through a Boolean: `value` is the same `Any` in both branches, so the check is dead. */
    @Test func aTypeCheckConditionDoesNotNarrow() {
        #expect(
            Self.findings("func run(value: Any) {\n    if value is String { show(value) } else { show(value) }\n}")
                .count == 1
        )
    }

    /* `if let name` gives the first branch a new `name` of another type, so the same call can mean two things. */
    @Test func aBindingTheFirstBranchReadsKeepsItSilent() {
        let source = """
            func run(name: String?, state: Result<Int, Error>) {
                if let name { show(name) } else { show(name) }
                if let `default` = fallback { show(`default`) } else { show(`default`) }
                if case .success(let value) = state { show(value) } else { show(value) }
                if case let .success(value) = state { show(value) } else { show(value) }
                if let self { reload(self) } else { reload(self) }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    /* A binding the branches never read cannot reach them, and a pattern that binds nothing changes no name. */
    @Test func aBindingTheBranchesDoNotReadIsJudged() {
        let source = """
            func run(cache: [String: Int], key: String, state: Phase) {
                if let cached = cache[key] { reset() } else { reset() }
                if case .ready = state { reset() } else { reset() }
            }
            """
        #expect(Self.findings(source).count == 2)
    }

    /* The widening stops at an `if let` whose branch reads its binding: there `value` is another declaration. */
    @Test func aBindingStopsTheWidening() {
        #expect(
            Self.findings(
                "func run(value: Int?, b: Bool) {\n    if let value { use(value) } else if b { use(value) } else { use(value) }\n}"
            ) == [
                "if b { use(value) } else { use(value) }"
            ]
        )
    }

    /* A bound name beside a Boolean clause still keeps it silent, and so does a pattern's spelling of a name it does not bind: a miss written down. */
    @Test func aPatternNameTheBranchSpellsIsLeftAloneEvenWhenNotBound() {
        let source = """
            func run(cache: [String: Int], key: String, state: Phase, expected: Int) {
                if let cached = cache[key], cached > 0 { record(cached) } else { record(cached) }
                if case .loaded(expected) = state { show(expected) } else { show(expected) }
                if case .loaded = state { log(.loaded) } else { log(.loaded) }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    @Test func availabilityConditionsAreLeftAlone() {
        let source = """
            func run(view: NSView) {
                if #available(macOS 15, *) { view.refresh() } else { view.refresh() }
                if #unavailable(macOS 15) { view.refresh() } else { view.refresh() }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    /* `#line` is where it is written, so the two copies are two values; any macro may read its position. */
    @Test func branchesExpandingAMacroAreLeftAlone() {
        let source = """
            func run(verbose: Bool) {
                if verbose { log(#line) } else { log(#line) }
                let column = verbose ? #column : #column
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    /* A default argument that captures the caller's line is not a difference the condition chooses. */
    @Test func copiedCrashesStillChooseNothing() {
        #expect(
            Self.findings(
                "func run(strict: Bool) {\n    if strict { fatalError(\"unreachable\") } else { fatalError(\"unreachable\") }\n}"
            ).count == 1
        )
    }

    /* Swift reads a line break: `load` then `(next)` is two statements, where `load(next)` is one call, with the same tokens. */
    @Test func theSameTokensInADifferentTree() {
        let source = """
            func run(ready: Bool) {
                if ready {
                    load
                    (next)
                }
                else {
                    load(next)
                }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    /* A multi-line string keeps its indentation past the closing delimiter in its token, so these two values differ. */
    @Test func multiLineStringsDifferingOnlyInIndentation() {
        let different = "let text = ready ? \"\"\"\n    a\n    \"\"\" : \"\"\"\n    a\n  \"\"\""
        #expect(Self.findings(different).isEmpty)
        let same = "let text = ready ? \"\"\"\n    a\n    \"\"\" : \"\"\"\n      a\n      \"\"\""
        #expect(Self.findings(same).count == 1)
    }

    @Test func aTrailingSemicolonIsADifferentToken() {
        #expect(Self.findings("func run(ready: Bool) {\n    if ready { start(); } else { start() }\n}").isEmpty)
    }

    /* A closure with no `return` may be a builder's: SwiftUI gives each arm its own identity. */
    @Test func statementsAResultBuilderMayTransformAreLeftAlone() {
        let source = """
            var body: some View {
                VStack {
                    if self.isEditing { Editor(text: self.text) } else { Editor(text: self.text) }
                }
            }
            @ViewBuilder func row() -> some View {
                if compact { Label("Row") } else { Label("Row") }
            }
            func mode(highQuality: Bool) -> String {
                if highQuality { "pro" } else { "pro" }
            }
            let handler = { (ready: Bool) in
                if ready { start() } else { start() }
            }
            """
        #expect(Self.findings(source).isEmpty)
    }

    /* A `return`, a `Void` result, an initializer or a setter turns the transform off or never had one, and an `if` expression is a value. */
    @Test func statementsNoBuilderCanTransformAreJudged() {
        let source = """
            let handler = { (ready: Bool) -> Int in
                if ready { start() } else { start() }
                return 1
            }
            func mode(highQuality: Bool) -> String {
                if highQuality { log() } else { log() }
                return "pro"
            }
            func modes() -> Void {
                if highQuality { log() } else { log() }
            }
            var title: String {
                get { if compact { log() } else { log() }; return "a" }
                set { if compact { log() } else { log() } }
            }
            let task = Task {
                let mode = if highQuality { "pro" } else { "pro" }
            }
            if ready { start() } else { start() }
            """
        #expect(Self.findings(source).count == 7)
    }

    /* A ternary among operators the standard table does not know is grouped at a guess, so it is skipped. */
    @Test func aTernaryBesideAnUnknownOperatorIsLeftAlone() {
        #expect(Self.findings("let order = a <=> b ? left : left").isEmpty)
        #expect(Self.findings("let order = (a <=> b) ? left : left") == ["(a <=> b) ? left : left"])
    }

    /* A `#if` is a compile-time choice, never read as a conditional. */
    @Test func compilationConditionsAreNotRead() {
        let source = """
            #if os(macOS)
            let spacing = 8
            #else
            let spacing = 8
            #endif
            """
        #expect(Self.findings(source).isEmpty)
    }

    @Test func theMessageNamesTheRepair() {
        let file = ParsedFile(
            url: URL(fileURLWithPath: "/fixture/Subject.swift"),
            targetName: "Fixture",
            targetKind: "library",
            source: "let a = b ? 1 : 1",
            tree: Parser.parse(source: "let a = b ? 1 : 1"),
            nodeCount: 0,
        )
        let messages = CorrectnessNoIdenticalBranches().findings(in: file).map(\.message)
        #expect(
            messages == [
                "Every branch of this conditional does the same thing, so its condition chooses nothing: the code runs the same way whether it is true or false. Usually one branch was meant to differ and a copy was never edited (highQuality ? \"pro\" : \"pro\"). Write the branch that was meant, or, if both really are the same, drop the conditional and keep one copy."
            ]
        )
    }
}

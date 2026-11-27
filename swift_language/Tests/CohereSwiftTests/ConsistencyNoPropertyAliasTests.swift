import Foundation
import SwiftParser
import SwiftSyntax
import Testing

@testable import CohereSwift

/*
 `consistency-no-property-alias` both ways. Each case parses a source string and reads back the text of every
 finding's span, which is the binding (`tooltip = sortMode.tooltip`), or the reasons a silent line was silenced.

 Whole sites come first, written the way app code is, in the shapes the rule's first survey found: six that report
 (a sidebar's tooltip, a focus generation, a window's size, a menu's presets, an alias in a loop, a read in an
 interpolation), then lines that must stay silent and why (a clock read stored three times, a counter compared and
 stored, a take-and-clear, a write through the local after an `await`, a hoist before a hot loop, a value captured
 into a detached task). Then the TypeScript rule's own cases carried over where Swift has them, and the Swift-only
 reasons for silence.
 */
struct ConsistencyNoPropertyAliasTests {
    static func parsed(_ source: String) -> ParsedFile {
        ParsedFile(
            url: URL(fileURLWithPath: "/fixture/Subject.swift"),
            targetName: "Fixture",
            targetKind: "library",
            source: source,
            tree: Parser.parse(source: source),
            nodeCount: 0,
        )
    }

    /* The text of every finding's span, after checking what every finding must be. */
    static func spans(_ source: String) -> [String] {
        let file = parsed(source)
        let rule = ConsistencyNoPropertyAlias()
        let findings = rule.findings(in: file)
        #expect(findings.isEmpty || rule.applies(to: file), "the prefilter must never hide a finding")
        for finding in findings {
            #expect(finding.rule == "cohere-swift/consistency-no-property-alias")
            #expect(finding.messageId == "noPropertyAlias")
            #expect(finding.fixes.isEmpty && finding.suggestions.isEmpty, "the rule never fixes")
        }
        let lines = source.split(separator: "\n", omittingEmptySubsequences: false).map { Array($0.utf8) }
        return findings.map { finding in
            guard let endLine = finding.endLine, let endColumn = finding.endColumn, endLine == finding.line else {
                return "spans lines"
            }
            return String(decoding: lines[finding.line - 1][(finding.column - 1)..<(endColumn - 1)], as: UTF8.self)
        }
    }

    /* Why each alias-shaped binding in the source is silent, in source order; an empty list is a finding. */
    static func silences(_ source: String) -> [[ConsistencyNoPropertyAlias.Silence]] {
        ConsistencyNoPropertyAlias.candidates(in: Syntax(Parser.parse(source: source))).map(\.silences)
    }

    /* Lines inside a function of a class, with the members the cases lean on. */
    static func subject(
        _ bodyLines: String,
        signature: String = "func subject(options: Options, state: State)",
    ) -> String {
        """
        final class Subject {
            var count = 0
            var library = Library()
            var layer = Layer()
            var stream = AsyncStream<Int> { _ in }
            func save() async {}
            func use(_ value: Any) {}

            \(signature) {
        \(bodyLines)
            }
        }
        """
    }

    // MARK: Whole sites, reported

    /* A library sidebar: a `@ViewBuilder` property passes the alias once, as an argument. */
    @Test func theSidebarTooltipIsReported() {
        let source = """
            struct LibrarySidebar: View {
                let sortMode: SortMode

                @ViewBuilder
                private var sortToggle: some View {
                    let symbol = sortMode.iconSystemName
                    let tooltip = sortMode.tooltip
                    // Every mode draws in the same `.secondary` tint.
                    IconButton(
                        systemName: symbol,
                        iconColor: .secondary,
                        iconSize: 12,
                        tooltip: tooltip,
                        action: cycleSortMode
                    )
                }
            }
            """
        #expect(Self.spans(source) == ["tooltip = sortMode.tooltip"])
    }

    /* A canvas view's selection: a static counter bumped, then read once into the call that carries it. */
    @Test func theFocusGenerationIsReported() {
        let source = """
            func updateNSView(_ nsView: CanvasView) {
                SelectionArbiter.generation += 1
                let generation = SelectionArbiter.generation
                reclaimSelection(on: nsView.documentView, generation: generation, attemptsRemaining: 6)
            }
            """
        #expect(Self.spans(source) == ["generation = SelectionArbiter.generation"])
    }

    /* A banner placed on a screen: a struct copied off a window, read once, with only a property read and arithmetic before it. */
    @Test func theBannerSizeIsReported() {
        let source = """
            func position(_ banner: NSWindow, on screen: NSScreen) {
                let size = banner.frame.size
                let visible = screen.visibleFrame
                let origin = NSPoint(x: (visible.midX - size.width / 2).rounded(), y: visible.maxY - Self.dropFromTop)
                if banner.frame.origin != origin { banner.setFrameOrigin(origin) }
            }
            """
        #expect(Self.spans(source) == ["size = banner.frame.size"])
    }

    /* A presets menu: read once, as an `if` condition, through `self.`. */
    @Test func thePresetsMenuPresetsAreReported() {
        let source = """
            func buildMenu(_ menu: NSMenu) {
                let presets = self.presetLibrary.presets
                if presets.isEmpty {
                    let empty = NSMenuItem(title: "No presets yet", action: nil, keyEquivalent: "")
                    menu.addItem(empty)
                }
            }
            """
        #expect(Self.spans(source) == ["presets = self.presetLibrary.presets"])
    }

    /* A particle step: declared inside a loop and read once in the same iteration, which is not a hoist. */
    @Test func anAliasInsideALoopReadInTheSameIterationIsReported() {
        let source = """
            func stepParticles() {
                for var drifting in self.particles.drifting {
                    let sprite = drifting.particle.sprite
                    let position = sprite.position
                    if simd_distance(position, drifting.rest) > ParticleField.restWithin {
                        drifting.rest = position
                        drifting.restSince = now
                    }
                }
            }
            """
        #expect(Self.spans(source) == ["sprite = drifting.particle.sprite"])
    }

    /* A search probe: read once inside a string interpolation in the call that logs it. */
    @Test func aReadInsideAnInterpolationIsReported() {
        let source = """
            func report(_ name: String) {
                let isOpen = QuickSearchPanel.shared.isOpen
                searchLog("quick search probe: \\(name): \\(isOpen ? "open" : "closed")")
                QuickSearchPanel.shared.close()
            }
            """
        #expect(Self.spans(source) == ["isOpen = QuickSearchPanel.shared.isOpen"])
    }

    // MARK: Whole sites, silent

    /* A download's timing: one instant, stored three times. Three reaches would be three instants. */
    @Test func aClockReadStoredThreeTimesIsSilent() {
        let source = """
            func markChunk() {
                let now = clock.now
                if firstChunkAt == nil { firstChunkAt = now }
                if let previous = previousChunkAt {
                    let gap = now - previous
                    if gap > longestGap { longestGap = gap }
                }
                previousChunkAt = now
                lastChunkAt = now
            }
            """
        #expect(Self.spans(source).isEmpty)
        #expect(Self.silences(source) == [[.repeated]])
    }

    /* A renderer's shader revision: a locked counter compared and then stored. Two reaches could disagree. */
    @Test func aCounterComparedAndStoredIsSilent() {
        let source = """
            func render() {
                let revision = ShaderLibrary.shared.revision
                if revision != self.loadedRevision {
                    self.loadedRevision = revision
                }
            }
            """
        #expect(Self.silences(source) == [[.repeated]])
    }

    /* A member label: a true alias, read three times with nothing between, silent as the price of the clock above. */
    @Test func aTrueAliasReadThreeTimesIsAKnownMiss() {
        let source = """
            func authorLabel(for member: Member) -> String {
                let handle = member.handle
                let name = member.fullName
                if !name.isEmpty && name != handle {
                    return "\\(name) (@\\(handle))"
                }
                return "@\\(handle)"
            }
            """
        #expect(Self.silences(source) == [[.repeated]])
    }

    /* A recorder's pending completion: take and clear, then a shorthand `guard let` that reads the local. */
    @Test func aTakeAndClearIsSilent() {
        let source = Self.subject(
            """
                    let pending = self.pending
                    self.pending = nil
                    guard let pending else { return }
                    use(pending)
            """
        )
        #expect(Self.silences(source) == [[.runs]])
    }

    /* The same shorthand with nothing between: the reach is `guard let pending = self.pending`. */
    @Test func aShorthandReadWithNothingBetweenIsReported() {
        let source = Self.subject(
            """
                    let pending = self.pending
                    guard let pending else { return }
                    use(pending)
            """
        )
        #expect(Self.spans(source) == ["pending = self.pending"])
    }

    /* A draft discarded from a task: written through after an `await` in the same statement, the lost-update shape. */
    @Test func aWriteThroughTheLocalAfterAnAwaitIsSilent() {
        let source = """
            func discard(_ draft: Draft) {
                Task { @MainActor in
                    let library = self.library
                    library.removal = await DraftRemoval.perform(draft)
                }
            }
            """
        #expect(Self.spans(source).isEmpty)
        #expect(Self.silences(source).first?.contains(.suspension) == true)
    }

    /* The suspension alone: an awaited property read, with no call and no assignment to stand in for it. */
    @Test func aReadAfterAnAwaitedPropertyIsSilent() {
        let source = Self.subject(
            """
                    let count = self.count
                    let total = await state.total
                    use(count)
            """,
            signature: "func subject(options: Options, state: Store) async",
        )
        #expect(Self.silences(source) == [[.suspension]])
    }

    /* The suspension alone, written to the local's object after the await in the same statement. */
    @Test func aWriteThroughAfterAnAwaitedPropertyIsSilent() {
        let source = Self.subject(
            """
                    let library = self.library
                    library.removal = await state.removal
            """,
            signature: "func subject(options: Options, state: Store) async",
        )
        #expect(Self.silences(source) == [[.suspension]])
    }

    /* A `for await` loop between: each step suspends. */
    @Test func aReadAfterAForAwaitIsSilent() {
        let source = Self.subject(
            """
                    let count = self.count
                    for await _ in stream {}
                    use(count)
            """,
            signature: "func subject(options: Options, state: State) async",
        )
        #expect(Self.silences(source).first?.contains(.suspension) == true)
    }

    /* A spectrum's frame: a class's array hoisted before a hot loop, on purpose. */
    @Test func theSpectrumHoistIsSilent() {
        let source = """
            final class Spectrum {
                var levels: [Float] = []
                private func frame(from start: Int) {
                    // A local for the frame, since every read of a class's array property costs an
                    // exclusivity check.
                    let levels = self.levels
                    let scale = 1 / Double(window)
                    for band in bands {
                        let level = Double(levels[band]) * scale
                        summed[band] += level
                    }
                }
            }
            """
        #expect(Self.spans(source).isEmpty)
        #expect(Self.silences(source).first?.contains(.hoisted) == true)
    }

    /* The hoist alone, with nothing else between the declaration and the loop. */
    @Test func aHoistBeforeALoopIsSilent() {
        let source = Self.subject(
            """
                    let values = state.values
                    for index in 0..<4 {
                        total += values[index]
                    }
            """
        )
        #expect(Self.silences(source) == [[.hoisted]])
    }

    /* A read in a loop's sequence runs once, so it is not a hoist; the body is. */
    @Test func aReadInALoopsSequenceIsNotAHoist() {
        let source = Self.subject(
            """
                    let values = state.values
                    for value in values {
                        total += value
                    }
            """
        )
        #expect(Self.spans(source) == ["values = state.values"])
    }

    /* A recording opened off the main actor: a value captured into a detached task, so `self` stays out of it. */
    @Test func aValueCapturedIntoADetachedTaskIsSilent() {
        let source = """
            func open(_ recording: Recording) {
                let folder = recording.folder
                Task.detached(priority: .userInitiated) {
                    let loaded = Self.load(folder)
                    await MainActor.run { self.finishOpening(recording, loaded) }
                }
            }
            """
        #expect(Self.silences(source).first == [.captured])
    }

    /* A capture list naming the local, a `defer`, a nested function and an `async let`: each reads it on another schedule. */
    @Test func everyOtherScheduleIsCaptured() {
        #expect(
            Self.silences(Self.subject("        let count = state.count\n        run { [count] in print(count) }"))
                .first?.contains(.captured) == true
        )
        #expect(
            Self.silences(Self.subject("        let count = state.count\n        defer { use(count) }")).first == [
                .captured
            ]
        )
        #expect(
            Self.silences(Self.subject("        let count = state.count\n        func nested() -> Int { count }")).first
                == [.captured]
        )
        #expect(
            Self.silences(
                Self.subject(
                    "        let count = state.count\n        async let doubled = count * 2",
                    signature: "func subject(state: State) async",
                )
            ).first == [.captured]
        )
    }

    // MARK: What runs between

    /* A call before the read, an argument before it, an assignment, an `inout`, a subscript and a macro: any of them could change the property. */
    @Test func codeThatRunsBeforeTheReadSilencesIt() {
        for between in [
            "refresh()", "_ = 1", "total += 1", "swap(&a, &b)", "let first = items[0]", "let file = #fileID",
        ] {
            let source = Self.subject("        let count = state.count\n        \(between)\n        use(count)")
            #expect(Self.silences(source) == [[.runs]], "\(between)")
        }
        #expect(Self.silences(Self.subject("        let count = state.count\n        use(make(), count)")) == [[.runs]])
    }

    /* A call that takes the read as its argument runs after it, and a receiver is read before its arguments. */
    @Test func callsThatContainTheReadDoNotSilenceIt() {
        #expect(
            Self.spans(Self.subject("        let count = state.count\n        use(String(count).count)")) == [
                "count = state.count"
            ]
        )
        #expect(
            Self.spans(Self.subject("        let library = self.library\n        library.reload(make())")) == [
                "library = self.library"
            ]
        )
    }

    /* Written through: the write lands after its right side runs, so a call there counts. */
    @Test func aWriteThroughTheLocalAfterACallIsSilent() {
        #expect(
            Self.silences(Self.subject("        let layer = self.layer\n        layer.contents = make()")) == [[.runs]]
        )
        #expect(
            Self.silences(Self.subject("        let layer = self.layer\n        layer?.contents = make()")) == [[.runs]]
        )
        #expect(
            Self.spans(Self.subject("        let layer = self.layer\n        layer.contentsFormat = .rgba")) == [
                "layer = self.layer"
            ]
        )
        #expect(
            Self.spans(Self.subject("        let layer = self.layer\n        use(layer.contents == make())")) == [
                "layer = self.layer"
            ]
        )
    }

    /* Property reads, operators and interpolation between are taken as safe, as TypeScript takes them. */
    @Test func readsAndOperatorsBetweenAreSafe() {
        let source = Self.subject(
            "        let count = state.count\n        let other = state.other + 1\n        let label = \"\\(other)\"\n        use(count)"
        )
        #expect(Self.spans(source) == ["count = state.count"])
    }

    /* The chain's first name declared again before the read: the reach would name another object. */
    @Test func aRedeclaredRootIsSilent() {
        let source = Self.subject(
            "        let count = state.count\n        let state = options.state\n        use(count)"
        )
        #expect(Self.silences(source).first == [.shadowed])
    }

    /* A `#if` that declares the name again hides which declaration a later read means. */
    @Test func aReadTheScopeReadingCannotPlaceIsSilent() {
        let source = Self.subject(
            "        let count = state.count\n        #if DEBUG\n        let count = 1\n        #endif\n        use(count)"
        )
        #expect(Self.silences(source).first?.contains(.unreadable) == true)
        #expect(Self.spans(source).isEmpty)
    }

    /* Never read: the compiler already says so. */
    @Test func anUnreadAliasIsSilent() {
        #expect(Self.silences(Self.subject("        let count = state.count")) == [[.unread]])
    }

    // MARK: TypeScript's cases, carried over

    /* TypeScript's real `Run.ts` and `TrackedPromise` shapes, a nested reach, a long one, a closure body and `self.`. */
    @Test func theTypeScriptFiringShapesAreReported() {
        #expect(
            Self.spans(Self.subject("        let onOutputLine = options.onOutputLine\n        return onOutputLine"))
                == ["onOutputLine = options.onOutputLine"]
        )
        #expect(
            Self.spans(Self.subject("        let promise = tracked.promise\n        return promise")) == [
                "promise = tracked.promise"
            ]
        )
        #expect(
            Self.spans(Self.subject("        let value = state.inner.value\n        return value")) == [
                "value = state.inner.value"
            ]
        )
        #expect(
            Self.spans(Self.subject("        let value = a.one.two.three.value\n        return value")) == [
                "value = a.one.two.three.value"
            ]
        )
        #expect(
            Self.spans("let run = { (options: Options) in\n    let timeout = options.timeout\n    return timeout\n}\n")
                == ["timeout = options.timeout"]
        )
        #expect(
            Self.spans(Self.subject("        let count = self.count\n        return count")) == ["count = self.count"]
        )
        #expect(
            Self.spans(Self.subject("        let value = (state).value\n        return value")) == [
                "value = (state).value"
            ]
        )
        #expect(
            Self.spans("var total: Int {\n    let count = state.count\n    return count\n}\n") == [
                "count = state.count"
            ]
        )
    }

    /* Several bindings in one `let`: each is judged, and a later binding's call runs before a read below it. */
    @Test func eachBindingOfOneLetIsJudged() {
        #expect(
            Self.spans(Self.subject("        let host = url.host, port = url.port\n        use(host)")) == [
                "host = url.host"
            ]
        )
        #expect(
            Self.silences(Self.subject("        let host = url.host, port = make()\n        use(host)")) == [[.runs]]
        )
    }

    /* The TypeScript clean cases Swift has: a different name, calls anywhere in the chain, a subscript, an optional at any depth. */
    @Test func theTypeScriptCleanShapesAreSilent() {
        for initializer in [
            "options.other", "Intl.DateTimeFormat().resolvedOptions().value", "make().value", "a.make().inner.value",
            "make()[key].value",
            "(make()).value", "record[name]", "options?.value", "account.data?.profile.value",
            "o.locales[index]?.value",
            "self.plainTerminalView.getTerminal().value",
        ] {
            #expect(
                Self.spans(Self.subject("        let value = \(initializer)\n        use(value)")).isEmpty,
                "\(initializer)",
            )
        }
    }

    /* File scope and a type's own members are out of scope, and so is a `let` with no value or a tuple pattern. */
    @Test func outsideAFunctionIsSilent() {
        #expect(Self.spans("let shared = Store.shared\nprint(shared)\n").isEmpty)
        #expect(Self.spans("if flag {\n    let shared = Store.shared\n    print(shared)\n}\n").isEmpty)
        #expect(Self.spans("struct Holder {\n    let shared = Store.shared\n}\n").isEmpty)
        #expect(Self.spans("func run() {\n    struct Local {\n        let shared = Store.shared\n    }\n}\n").isEmpty)
        #expect(Self.spans(Self.subject("        let value: Int\n        value = 1\n        use(value)")).isEmpty)
        #expect(
            Self.spans(Self.subject("        let (count, other) = (state.count, state.other)\n        use(count)"))
                .isEmpty
        )
    }

    // MARK: Swift's own shapes

    /* `if let`, `guard let` and `while let` narrow; `var` is a copy made to change; an annotation may convert; a force unwrap and a cast are not plain reads. */
    @Test func swiftsOwnSilentShapes() {
        for source in [
            "        if let count = state.count { use(count) }",
            "        guard let count = state.count else { return }\n        use(count)",
            "        while let count = state.count { use(count) }",
            "        var count = state.count\n        count += 1\n        use(count)",
            "        var count = state.count\n        use(count)",
            "        let count: Int = state.count\n        use(count)",
            "        let count = state!.count\n        use(count)",
            "        let count = (state as State).count\n        use(count)",
            "        let count = .count\n        use(count)",
            "        let count = try state.count\n        use(count)",
            "        lazy var count = state.count\n        use(count)",
        ] {
            #expect(Self.spans(Self.subject(source)).isEmpty, "\(source)")
        }
    }

    /* A function's name is not a property read. */
    @Test func aMethodReferenceWithArgumentNamesIsSilent() {
        #expect(Self.spans(Self.subject("        let run = state.run(_:)\n        use(run)")).isEmpty)
    }

    /* The message names the local, the reach and the repair. */
    @Test func theMessageNamesTheRepair() {
        let findings = ConsistencyNoPropertyAlias().findings(
            in: Self.parsed(Self.subject("        let count = self.count\n        use(count)"))
        )
        #expect(findings.count == 1)
        #expect(
            findings.first?.message
                == "`count` is a pure alias for `self.count`. It is read once, and nothing runs between its declaration and that read. Write `self.count` where `count` is read and delete the declaration, so the value keeps the object it came from and a naked local still means this scope made it."
        )
    }
}

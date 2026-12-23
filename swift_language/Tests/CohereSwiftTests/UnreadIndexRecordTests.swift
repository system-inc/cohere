import Foundation
import Testing

@testable import CohereSwift

/*
 The unused reports over an index whose units are whole and one of whose records cannot be read, deleted or damaged
 under the unit that still names it. What the record held is unknown, so the reports say which record it is and report
 nothing on the strength of it. Each test asks first with every record whole, so what it says of the unread one is the
 record's doing. A real package's check writes the index, as `SymbolProviderTests` has it written.
 */
@Suite(.serialized)
struct UnreadIndexRecordTests {
    /* The fixture's test target depending on Core too, so a file of it may import both. */
    static let manifest = CheckFixture.manifest.replacingOccurrences(
        of: "dependencies: [\"Feature\"]",
        with: "dependencies: [\"Core\", \"Feature\"]",
    )

    /* A checked package with these files beside `CheckFixture`'s, its Swift files parsed and its index opened. */
    struct Checked {
        var root: URL
        var scratch: URL
        var files: [ParsedFile] = []
        var store: IndexStore?

        /* The folders are made by the caller, which removes them, so one that throws here leaves nothing behind. */
        init(root: URL, scratch: URL) {
            self.root = root
            self.scratch = scratch
        }

        mutating func check() async throws {
            let checked = try CheckFixture.check(root, scratch: scratch)
            try #require(checked.swift.failedJobs.isEmpty, "the fixture must check: \(checked.swift.failedJobs)")
            let owned = CheckFixture.ownedFiles(root).filter { $0.url.pathExtension == "swift" }
            files = await SourceParser().parse(owned).files
            store = try IndexStore(
                libraryPath: IndexStore.toolchainLibraryPath(),
                storePath: IndexStore.storePath(layout: .check(scratchPath: scratch)),
            )
        }

        func openedStore() throws -> IndexStore { try #require(store, "the package was not checked") }

        /* The name of the record the file's newest unit holds its occurrences in, and where the store keeps it. */
        func record(of path: String) throws -> (name: String, file: URL) {
            let file = root.appendingPathComponent(path).resolvingSymlinksInPath().path
            let newest = IndexStore.newestUnits(in: [try openedStore()])
            let name = try #require(newest[file]?.unit.ownRecords.first, "no unit names a record of \(path)")
            let records = IndexStore.storePath(layout: .check(scratchPath: scratch)).appendingPathComponent(
                "v5/records"
            )
            let walker = try #require(FileManager.default.enumerator(at: records, includingPropertiesForKeys: nil))
            let found = walker.compactMap { $0 as? URL }.first { $0.lastPathComponent == name }
            return (name, try #require(found, "the store holds no record \(name)"))
        }

        /* Each unused import as `<file> <import>`, and the whole report. */
        func imports(unread: [String: String] = [:]) throws -> (found: [String], report: UnusedImports.Result) {
            let report = UnusedImports(stores: [try openedStore()], demangler: try SwiftDemangler.shared())
                .run(files: files, unread: unread)
            return (Self.listed(report.findings), report)
        }

        /* Each unused declaration as `<file> <declaration>`, and the whole report. */
        func declarations(
            owned: OwnedModules = OwnedModules(names: ["Core", "Feature", "FeatureTests"], unknown: nil),
            unread: [String: String] = [:],
        ) throws -> (found: [String], report: UnusedDeclarations.Result) {
            var rule = UnusedDeclarations(stores: [try openedStore()])
            rule.ownedModules = owned
            let report = rule.run(files: files, unread: unread)
            return (Self.listed(report.findings), report)
        }

        private static func listed(_ findings: [(finding: FindingRecord, subject: String)]) -> [String] {
            findings.map { "\(URL(fileURLWithPath: $0.finding.file).lastPathComponent) \($0.subject)" }.sorted()
        }

        /* Why the report left the file at this path unchecked, nil when it was checked. */
        func whyUnchecked(_ path: String, in filesUnchecked: [String: String]) throws -> String? {
            let name = URL(fileURLWithPath: path).lastPathComponent
            let file = try #require(files.first { $0.url.lastPathComponent == name }, "no file \(name) was parsed")
            return filesUnchecked[file.url.path]
        }
    }

    static func plant(_ path: String, _ text: String) -> CheckFixture.Plant {
        CheckFixture.Plant(path: path, text: text, message: "")
    }

    /*
     Two records, each unread in turn. Welcome.swift's own: its references are gone, and `import Core`, which it needs,
     read as unused. Then Shouting.swift's, in Feature: `shouted()` extends Core's Greeting, so without the record its
     symbol reads as Core's, and `import Feature` in the file that calls it read as unused. Plain.swift's Foundation is
     unused throughout, and says the report still judges what it can. Red with either failure read as no occurrences.
     */
    @Test func anImportIsNotReportedOnTheStrengthOfAnUnreadRecord() async throws {
        let root = try CheckFixture.package(plants: [
            Self.plant("Package.swift", Self.manifest),
            Self.plant("Sources/Feature/Plain.swift", "import Foundation\n\nfunc plain() -> Int { 1 }\n"),
            Self.plant(
                "Sources/Feature/Shouting.swift",
                "import Core\n\nextension Greeting {\n    public func shouted() -> Int { 1 }\n}\n",
            ),
            Self.plant(
                "Tests/FeatureTests/Shouts.swift",
                "import Core\nimport Feature\n\nfunc shouts(_ greeting: Greeting) -> Int { greeting.shouted() }\n",
            ),
        ])
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        var package = Checked(root: root, scratch: scratch)
        try await package.check()
        let unusedFoundation = ["Plain.swift import Foundation"]
        /* What the report found in the files this test planted, and in the one it takes a record from. */
        func ours(_ found: [String]) -> [String] {
            found.filter { item in
                ["Plain.swift ", "Shouting.swift ", "Shouts.swift ", "Welcome.swift "].contains(where: item.hasPrefix)
            }
        }

        let whole = try package.imports()
        #expect(ours(whole.found) == unusedFoundation, "\(whole.found) \(whole.report.filesUnchecked)")
        for path in ["Sources/Feature/Welcome.swift", "Tests/FeatureTests/Shouts.swift"] {
            #expect(try package.whyUnchecked(path, in: whole.report.filesUnchecked) == nil)
        }
        #expect(whole.report.importsUnknown.isEmpty)

        let welcome = try package.record(of: "Sources/Feature/Welcome.swift")
        let welcomeBytes = try Data(contentsOf: welcome.file)
        try FileManager.default.removeItem(at: welcome.file)
        let withoutWelcome = try package.imports()
        #expect(ours(withoutWelcome.found) == unusedFoundation, "\(withoutWelcome.found)")
        let why = try package.whyUnchecked("Sources/Feature/Welcome.swift", in: withoutWelcome.report.filesUnchecked)
        #expect(why?.contains(welcome.name) == true, "\(why ?? "checked")")
        #expect(why?.hasSuffix("cannot be read") == true, "\(why ?? "checked")")
        #expect(withoutWelcome.report.filesChecked == whole.report.filesChecked - 1)
        try welcomeBytes.write(to: welcome.file)

        let shouting = try package.record(of: "Sources/Feature/Shouting.swift")
        try Data("not an index record".utf8).write(to: shouting.file)
        let withoutShouting = try package.imports()
        #expect(ours(withoutShouting.found) == unusedFoundation, "\(withoutShouting.found)")
        #expect(
            withoutShouting.report.importsUnknown.contains { reason, count in
                count == 1 && reason.contains("reaches Feature") && reason.contains(shouting.name)
            },
            "\(withoutShouting.report.importsUnknown)",
        )
    }

    /*
     Caller.swift is the only user of `helped()` and holds the extension that makes Stamped encodable. With its record
     gone, `helped()` and Stamped's `hidden` read as unused. `neverCalled()` is unused throughout. Then the text of
     Caller.swift is gone too, as for a file of ours that could not be read: no name in it is known, so nothing another
     file may name is reported, and what is private to its file still is. Red with the failure read as no occurrences,
     with the names left out of the hidden ones, or with the conformances taken as whole.
     */
    @Test func aDeclarationIsNotReportedOnTheStrengthOfAnUnreadRecord() async throws {
        let root = try CheckFixture.package(plants: [
            Self.plant(
                "Sources/Feature/Helper.swift",
                """
                func helped() -> Int { 1 }

                func neverCalled() {}

                private func neverCalledHere() {}

                struct Stamped {
                    private var hidden = 0
                }

                """,
            ),
            Self.plant(
                "Sources/Feature/Caller.swift",
                """
                extension Stamped: Encodable {
                    func encode(to encoder: any Encoder) throws {}
                }

                func caller() -> Int { helped() }

                """,
            ),
            Self.plant(
                "Tests/FeatureTests/Calls.swift",
                "@testable import Feature\n\nprivate let called = [caller(), count([1])]\n\nfunc calls() -> Int { called.count }\n",
            ),
        ])
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        var package = Checked(root: root, scratch: scratch)
        try await package.check()
        let path = "Sources/Feature/Caller.swift"

        let whole = try package.declarations()
        let helper = { (found: [String]) in found.filter { $0.hasPrefix("Helper.swift") } }
        let unused = ["Helper.swift func neverCalled()", "Helper.swift func neverCalledHere()"]
        #expect(helper(whole.found) == unused, "\(whole.found) \(whole.report.filesUnchecked)")
        #expect(try package.whyUnchecked(path, in: whole.report.filesUnchecked) == nil)
        #expect(whole.report.skipped[UnusedDeclarations.reflectedStorage] == 1, "\(whole.report.skipped)")

        let caller = try package.record(of: path)
        try FileManager.default.removeItem(at: caller.file)
        let without = try package.declarations()
        #expect(helper(without.found) == unused, "\(without.found)")
        let why = try package.whyUnchecked(path, in: without.report.filesUnchecked)
        #expect(why?.contains(caller.name) == true, "\(why ?? "checked")")
        #expect(without.report.filesChecked == whole.report.filesChecked - 1)
        #expect(
            without.report.skipped[UnusedDeclarations.hiddenName] == 2,
            "helped() and Stamped: \(without.report.skipped)",
        )
        #expect(
            without.report.skipped[UnusedDeclarations.unreadConformance] == 1,
            "Stamped.hidden: \(without.report.skipped)",
        )

        let file = root.appendingPathComponent(path).path
        package.files.removeAll { $0.url.lastPathComponent == "Caller.swift" }
        let unread = try package.declarations(unread: [file: "no text for this test"])
        #expect(helper(unread.found) == ["Helper.swift func neverCalledHere()"], "\(unread.found)")
        #expect(unread.report.filesUnchecked[file] == "\(file) could not be read: no text for this test")
        #expect(
            unread.report.skipped.keys.contains { $0.contains(file) && $0.contains("no text for this test") },
            "\(unread.report.skipped)",
        )

        /* The file deleted, its unit still in the store: nothing in it uses anything, so `helped()` is unused. */
        try FileManager.default.removeItem(atPath: file)
        let deleted = try package.declarations()
        #expect(deleted.found.contains("Helper.swift func helped()"), "\(deleted.found) \(deleted.report.skipped)")
        #expect(deleted.report.filesUnchecked[file] == nil)
    }

    /*
     Drawer's superclass is Core's. With Core ours, `depth` is judged and reported; with Core another package's, it is
     left alone, since that package may read it by reflection; and while a module of ours is not known, Core may be it, so
     the count says that and why. Red with the reason dropped, which called Core another package's.
     */
    @Test func aPropertyUnderAModuleNobodyCouldPlaceSaysSo() async throws {
        let root = try CheckFixture.package(plants: [
            Self.plant("Sources/Core/Shelf.swift", "open class Shelf {\n    public init() {}\n}\n"),
            Self.plant(
                "Sources/Feature/Drawer.swift",
                "import Core\n\nfinal class Drawer: Shelf {\n    private var depth = 0\n}\n\nfunc drawer() -> Shelf { Drawer() }\n",
            ),
        ])
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        var package = Checked(root: root, scratch: scratch)
        try await package.check()
        let depth = "Drawer.swift var depth"

        let ours = try package.declarations()
        #expect(ours.found.contains(depth), "\(ours.found) \(ours.report.skipped)")

        let foreign = try package.declarations(owned: OwnedModules(names: ["Feature"], unknown: nil))
        #expect(!foreign.found.contains(depth))
        #expect(foreign.report.skipped[UnusedDeclarations.foreignStorage] == 1, "\(foreign.report.skipped)")

        let words = "nothing names the module of Core"
        let unknown = try package.declarations(owned: OwnedModules(names: ["Feature"], unknown: words))
        #expect(!unknown.found.contains(depth))
        #expect(unknown.report.skipped[UnusedDeclarations.foreignStorage] == nil, "\(unknown.report.skipped)")
        #expect(
            unknown.report.skipped.contains { reason, count in count == 1 && reason.hasSuffix(words) },
            "\(unknown.report.skipped)",
        )
    }

    /*
     A protocol of an imported module whose record is gone leads somewhere unknown, never to a clear answer: Tag's
     CustomStringConvertible is clear by the standard library's records and `.unseen` without them.
     */
    @Test func aModuleWhoseRecordIsGoneIsUnseen() async throws {
        let root = try CheckFixture.package(plants: [
            Self.plant(
                "Sources/Feature/Tag.swift",
                "struct Tag: CustomStringConvertible {\n    var description: String { \"tag\" }\n}\n",
            )
        ])
        defer { TemporaryFolder.remove(root) }
        let scratch = CheckFixture.scratch()
        defer { TemporaryFolder.remove(scratch) }
        var package = Checked(root: root, scratch: scratch)
        try await package.check()
        let store = try package.openedStore()
        let occurrences = try store.occurrences(
            inRecord: try package.record(of: "Sources/Feature/Tag.swift").name,
            relations: true,
        )
        let tag = try #require(occurrences.first { $0.isDeclaration && $0.name == "Tag" }?.symbol)
        func reach() -> ConformanceGraph.Reach {
            var graph = ConformanceGraph(stores: [store])
            graph.add(occurrences)
            return graph.reach(of: tag)
        }
        #expect(reach() == .clear, "the premise: the standard library's records are in the store")

        let records = IndexStore.storePath(layout: .check(scratchPath: scratch)).appendingPathComponent("v5/records")
        let named = Set(store.units().filter { $0.isSystem && $0.module == "Swift" }.flatMap(\.allRecords))
        let walker = try #require(FileManager.default.enumerator(at: records, includingPropertiesForKeys: nil))
        for file in walker.compactMap({ $0 as? URL }) where named.contains(file.lastPathComponent) {
            try FileManager.default.removeItem(at: file)
        }
        #expect(reach() == .unseen)
    }
}

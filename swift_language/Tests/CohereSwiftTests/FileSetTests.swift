import Foundation
import Testing

@testable import CohereSwift

/*
 An executable is an app when its entry runs one, decided per target: one file holding the entry makes every file in the
 target app code. Importing a framework makes nothing an app (#bd30r28: Scratchpad's `Checks`, a test runner whose stdout
 is its interface, imports AppKit to drive text views and was read as an app, 635 false prints).
 */
struct FileSetTests {
    /* A target of these files in a fresh temporary folder, its `directory`, which the caller removes. */
    static func target(kind: String, files: [String: String]) throws -> PackageModel.Target {
        let directory = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-target-\(UUID().uuidString)",
            isDirectory: true,
        )
        try FileManager.default.createDirectory(at: directory, withIntermediateDirectories: true)
        var sources: [URL] = []
        for (name, text) in files {
            let url = directory.appendingPathComponent(name)
            try text.write(to: url, atomically: true, encoding: .utf8)
            sources.append(url)
        }
        return PackageModel.Target(
            name: "Subject",
            kind: kind,
            directory: directory,
            sources: sources.sorted { $0.path < $1.path },
            languageMode: "6",
        )
    }

    /*
     The prints `consistency-no-print` reports in one executable target, as `file:line`, through the file set, the parser
     and the rule, the way a run reaches them.
     */
    static func reportedPrints(_ files: [String: String]) async throws -> [String] {
        let target = try Self.target(kind: "executable", files: files)
        defer { TemporaryFolder.remove(target.directory) }
        let package = PackageModel(name: "Subject", root: target.directory, toolsVersion: "6.0", targets: [target])
        let parsed = await SourceParser().parse(try FileSet.build(package: package).owned)
        return parsed.files.filter { ConsistencyNoPrint().applies(to: $0) }
            .flatMap { file in
                ConsistencyNoPrint().findings(in: file).map { "\(file.url.lastPathComponent):\($0.line)" }
            }
            .sorted()
    }

    /* A file that prints, and imports only Foundation, as an app's model files do. */
    static let model = "import Foundation\n\nfunc loaded() {\n    print(\"loaded\")\n}\n"

    @Test func aToolThatImportsAppKitMayPrint() async throws {
        let main = """
            import AppKit
            import Foundation

            let view = NSTextView()
            NSApplication.shared.setActivationPolicy(.prohibited)
            let process = Process()
            try process.run()
            print("ok \\(view.string)")
            """
        #expect(
            try await Self.reportedPrints(["main.swift": main]).isEmpty,
            "importing AppKit makes nothing an app: a command-line tool's stdout is its interface",
        )
    }

    /*
     Each shape of an entry that runs an app, which makes the whole target app code, its model file's print included.
     Each imports its framework the way an import test misses: through Cocoa, which re-exports AppKit, or through a
     module of the app's own (`Interface`) that re-exports SwiftUI or UIKit, so only reading the entry finds the app.
     */
    static let applicationEntries: [(String, String)] = [
        (
            "a @main SwiftUI App",
            "import Interface\n\n@main\nstruct Viewer: App {\n    var body: some Scene { WindowGroup { Text(\"\") } }\n}\n",
        ),
        (
            "a @main App named by its module",
            "import Interface\n\n@main struct Viewer: SwiftUI.App {\n    var body: some Scene { WindowGroup { Text(\"\") } }\n}\n",
        ),
        (
            "a @main type that conforms to App in an extension",
            "import Interface\n\n@main struct Viewer {}\n\nextension Viewer: App {\n    var body: some Scene { WindowGroup { Text(\"\") } }\n}\n",
        ),
        (
            "a @main NSApplicationDelegate",
            "import Cocoa\n\n@main\nfinal class Delegate: NSObject, @preconcurrency NSApplicationDelegate {}\n",
        ),
        (
            "a @main UIApplicationDelegate",
            "import Interface\n\n@main\nfinal class Delegate: UIResponder, UIApplicationDelegate {}\n",
        ),
        (
            "an NSApplicationMain call",
            "import Cocoa\n\n_ = NSApplicationMain(CommandLine.argc, CommandLine.unsafeArgv)\n",
        ),
        (
            "a UIApplicationMain call",
            "import Interface\n\nUIApplicationMain(CommandLine.argc, CommandLine.unsafeArgv, nil, \"Delegate\")\n",
        ),
        (
            "a run of NSApplication.shared",
            "import Cocoa\n\nNSApplication.shared.run()\n",
        ),
        (
            "a run of NSApp",
            "import Cocoa\n\nNSApp.run()\n",
        ),
        (
            "a run of NSApplication.shared through a binding",
            "import Cocoa\n\nlet application = NSApplication.shared\napplication.run()\n",
        ),
        (
            "a run of NSApplication.shared from a @main type's main",
            "import Cocoa\n\n@main\nenum Entry {\n    static func main() {\n        let application = NSApplication.shared\n        application.run()\n    }\n}\n",
        ),
    ]

    @Test(arguments: Self.applicationEntries)
    func anEntryThatRunsAnAppMakesTheWholeTargetAnApp(shape: String, entry: String) async throws {
        let reported = try await Self.reportedPrints(["Entry.swift": entry, "Model.swift": Self.model])
        #expect(reported == ["Model.swift:4"], "\(shape) runs an app, so its target is app code: \(reported)")
    }

    /* An entry that cannot be read fails toward a finding, never toward silence. */
    @Test func anEntryThatCannotBeReadKeepsTheTargetAnApp() throws {
        let unreadable = try Self.target(kind: "executable", files: ["main.swift": "print(\"ok\")\n"])
        defer { TemporaryFolder.remove(unreadable.directory) }
        try Data([0x70, 0xff, 0xfe, 0x0a]).write(to: unreadable.directory.appendingPathComponent("Broken.swift"))
        var withUnreadable = unreadable
        withUnreadable.sources.append(unreadable.directory.appendingPathComponent("Broken.swift"))
        #expect(FileSet.isApplication(withUnreadable), "a file that is no UTF-8 could hold the entry")

        let broken = try Self.target(kind: "executable", files: ["main.swift": "print(\"ok\")\nstruct {\n"])
        defer { TemporaryFolder.remove(broken.directory) }
        #expect(FileSet.isApplication(broken), "a file the parser could not read whole could hold the entry")

        let entryless = try Self.target(kind: "executable", files: ["Model.swift": Self.model])
        defer { TemporaryFolder.remove(entryless.directory) }
        #expect(FileSet.isApplication(entryless), "a target whose entry was not found was not read")
    }

    @Test func aToolWithoutAnApplicationEntryIsNotAnApp() throws {
        let tool = try Self.target(
            kind: "executable",
            files: [
                "main.swift":
                    "import Foundation\n// NSApplication.shared.run() is only mentioned here\nRunLoop.main.run()\n",
                "Command.swift": "@preconcurrency import AppKit\n\nstruct Command {\n    func run() {}\n}\n",
            ],
        )
        defer { TemporaryFolder.remove(tool.directory) }
        #expect(!FileSet.isApplication(tool))
        let entry = try Self.target(
            kind: "executable",
            files: [
                "Tool.swift": "import AppKit\n\n@main\nstruct Tool {\n    static func main() { print(\"ok\") }\n}\n"
            ],
        )
        defer { TemporaryFolder.remove(entry.directory) }
        #expect(!FileSet.isApplication(entry), "a @main type that runs no app is a tool's entry")
    }

    @Test func aLibraryIsNeverAnApp() throws {
        let library = try Self.target(kind: "library", files: ["View.swift": "import SwiftUI\n"])
        defer { TemporaryFolder.remove(library.directory) }
        #expect(!FileSet.isApplication(library))
    }
}

import Foundation
import Testing

@testable import CohereSwift

/*
 A package's own plugins (#19c4rxr): SwiftPM compiles each itself, against `PackagePlugin`, and its build server gives no
 arguments for one, so `PluginTypesPhase` checks them. Without it, a clean package with a plugin exits 1 for want of a
 compiler record.

 The pipeline tests run the whole of cohere-swift over a package. Serialized, because each runs a check, and several at
 once only slow each other.
 */
@Suite(.serialized)
struct PluginTypesPhaseTests {
    /* The settings the toolchain rules require of every target that is not a plugin. */
    static let settings =
        #"swiftSettings: [.enableUpcomingFeature("ExistentialAny"), .enableUpcomingFeature("MemberImportVisibility"), .strictMemorySafety()]"#

    /* A command plugin's entry, which calls its module's other file on line 6. */
    static let commandPlugin = """
        import PackagePlugin

        @main
        struct Make: CommandPlugin {
            func performCommand(context: PluginContext, arguments: [String]) throws {
                Diagnostics.remark(Words.made(arguments))
            }
        }

        """

    static let words = """
        enum Words {
            static func made(_ things: [String]) -> String {
                "made \\(things.joined(separator: ", "))"
            }
        }

        """

    static let buildToolPlugin = """
        import PackagePlugin

        @main
        struct Generate: BuildToolPlugin {
            func createBuildCommands(context: PluginContext, target: any Target) throws -> [Command] {
                []
            }
        }

        """

    /* A target with a command plugin of two files beside it and a build tool plugin applied to it. */
    static let files: [String: String] = [
        "Package.swift": """
        // swift-tools-version:6.2
        import PackageDescription

        let package = Package(
            name: "Control",
            targets: [
                .target(name: "Control", \(settings), plugins: ["Generate"]),
                .plugin(
                    name: "Make",
                    capability: .command(intent: .custom(verb: "make", description: "Makes things."))
                ),
                .plugin(name: "Generate", capability: .buildTool()),
            ]
        )

        """,
        "Sources/Control/Control.swift": PipelineControlTests.cleanSource,
        "Plugins/Make/Make.swift": commandPlugin,
        "Plugins/Make/Words.swift": words,
        "Plugins/Generate/Generate.swift": buildToolPlugin,
    ]

    /* The words that count the plugins checked. */
    static func checkedWords(_ count: String) -> String {
        "\(count) checked with -emit-sib, each in a module of its own against PackagePlugin"
    }

    /*
     The package both kinds of plugin are clean in exits 0, its plugins counted as checked and their index read. Red
     when a plugin's files are left without a record, when a plugin's two files are checked apart, and when no layout
     names the plugins' index, which leaves the unused report nothing to read.
     */
    @Test func aCleanPackageWithBothKindsOfPluginPasses() async throws {
        let root = try CheckProofTests.package(Self.files, named: "plugins")
        defer { TemporaryFolder.remove(root) }

        let run = try await XcodeProjectPipelineTests.run(
            root: root,
            arguments: ["--no-fix", "--no-cache", "--unused"],
        )

        #expect(run.findings.isEmpty, "\(run.of("finding"))")
        #expect(run.filesWithoutRecord.isEmpty, "\(run.typesBuild)")
        #expect(run.exitCode == 0)
        #expect(run.complete == true)
        #expect(run.typesRecord["files"] as? Int == 4)
        #expect(run.typesBuild.contains(Self.checkedWords("2 plugins")), "\(run.typesBuild)")
        #expect(StandaloneScriptTests.excluded(run).isEmpty)
        let coverage = run.unusedCoverage(UnusedDeclarations.ruleName)
        #expect(coverage["filesChecked"] as? Int == 4, "\(coverage)")
        #expect(
            !run.unused.contains { $0.hasPrefix("Make.swift") || $0.hasPrefix("Words.swift") },
            "nothing in the plugin is unused: \(run.unused)",
        )
    }

    /*
     A type error in a plugin is the compiler's finding at its line, in a run after a clean one too, and stops lint as a
     target's does. Red when a plugin is only counted, and when a run after a clean one reads the last one's records.
     */
    @Test func aTypeErrorInAPluginIsReportedAtItsLine() async throws {
        let root = try CheckProofTests.package(Self.files, named: "plugin-error")
        defer { TemporaryFolder.remove(root) }
        let clean = try await XcodeProjectPipelineTests.run(root: root, arguments: ["--no-fix"])
        #expect(clean.exitCode == 0, "the control: \(clean.of("finding")) \(clean.typesBuild)")

        try CheckFixture.write(
            Self.words.replacingOccurrences(of: "\"made \\(things.joined(separator: \", \"))\"", with: "things.count"),
            to: "Plugins/Make/Words.swift",
            in: root,
        )
        let run = try await XcodeProjectPipelineTests.run(root: root, arguments: ["--no-fix"])

        #expect(run.compilerFindings == ["Words.swift:3:error"], "\(run.of("finding"))")
        #expect(run.phase("lint")?.outcome == "notReached")
        #expect(run.exitCode == 1)
    }

    /*
     A typed rule judges a plugin's file, from the index the plugins' check wrote. Red when no layout names that index
     and its compile arguments, which leaves the rule unable to judge the file and says so as a lint crash.
     */
    @Test func aTypedRuleJudgesAPluginsFile() async throws {
        var files = Self.files
        files["Plugins/Make/Words.swift"] = """
            enum Words {
                static func made(_ things: [String]) -> String {
                    if things.count == 0 {
                        return "nothing"
                    }
                    return things.joined(separator: ", ")
                }
            }

            """
        let root = try CheckProofTests.package(files, named: "plugin-typed-rule")
        defer { TemporaryFolder.remove(root) }

        let run = try await XcodeProjectPipelineTests.run(root: root, arguments: ["--no-fix", "--no-cache"])

        #expect(run.findings == ["cohere-swift/empty-count:3"], "\(run.of("finding"))")
        #expect(run.lintCrashes.isEmpty, "\(run.lintCrashes)")
        #expect(run.complete == true)
    }

    /*
     A package of plugins alone, whether or not a product names the plugin, is checked and passes. Red when its build
     server, which has no target of ours to give arguments for, is taken for one that failed.
     */
    @Test(arguments: ["products: [.plugin(name: \"Make\", targets: [\"Make\"])],", ""])
    func aPackageOfPluginsAlonePasses(products: String) async throws {
        let root = try CheckProofTests.package(
            [
                "Package.swift": """
                // swift-tools-version:6.2
                import PackageDescription

                let package = Package(
                    name: "Make",
                    \(products)
                    targets: [
                        .plugin(
                            name: "Make",
                            capability: .command(intent: .custom(verb: "make", description: "Makes things."))
                        )
                    ]
                )

                """,
                "Plugins/Make/Make.swift": Self.commandPlugin,
                "Plugins/Make/Words.swift": Self.words,
            ],
            named: "plugins-alone",
        )
        defer { TemporaryFolder.remove(root) }

        let run = try await XcodeProjectPipelineTests.run(root: root, arguments: ["--no-fix", "--no-cache"])

        #expect(run.findings.isEmpty, "\(run.of("finding"))")
        #expect(run.exitCode == 0)
        #expect(run.typesBuild.contains(Self.checkedWords("1 plugin")), "\(run.typesBuild)")
    }

    /*
     A local package's plugin is ours and is checked, and a vendored one's is not: Third's holds a type error nothing
     reports. Red when the plugins of local packages are passed over, and when a vendored package's are taken in.
     */
    @Test func aLocalPackagesPluginIsCheckedAndAVendoredOnesIsNot() async throws {
        func manifest(_ name: String) -> String {
            """
            // swift-tools-version:6.2
            import PackageDescription

            let package = Package(
                name: "\(name)",
                products: [.library(name: "\(name)", targets: ["\(name)"])],
                targets: [
                    .target(name: "\(name)", \(Self.settings)),
                    .plugin(name: "\(name)Plugin", capability: .buildTool()),
                ]
            )

            """
        }
        func plugin(_ name: String, returning commands: String) -> String {
            Self.buildToolPlugin.replacingOccurrences(of: "Generate", with: name)
                .replacingOccurrences(of: "        []", with: "        \(commands)")
        }
        let root = try CheckProofTests.package(
            [
                "Package.swift": """
                // swift-tools-version:6.2
                import PackageDescription

                let package = Package(
                    name: "Control",
                    dependencies: [.package(path: "Libraries/Kit"), .package(path: "Vendor/Third")],
                    targets: [
                        .target(
                            name: "Control",
                            dependencies: [.product(name: "Kit", package: "Kit"), .product(name: "Third", package: "Third")],
                            \(Self.settings)
                        )
                    ]
                )

                """,
                "Sources/Control/Control.swift": PipelineControlTests.cleanSource,
                "Libraries/Kit/Package.swift": manifest("Kit"),
                "Libraries/Kit/Sources/Kit/Kit.swift": "public struct Kit {}\n",
                "Libraries/Kit/Plugins/KitPlugin/KitPlugin.swift": plugin("KitPlugin", returning: "[]"),
                "Vendor/Third/Package.swift": manifest("Third"),
                "Vendor/Third/Sources/Third/Third.swift": "public struct Third {}\n",
                "Vendor/Third/Plugins/ThirdPlugin/ThirdPlugin.swift": plugin("ThirdPlugin", returning: "\"nope\""),
            ],
            named: "plugins-local",
        )
        defer { TemporaryFolder.remove(root) }

        let run = try await XcodeProjectPipelineTests.run(root: root, arguments: ["--no-fix", "--no-cache"])

        #expect(run.findings.isEmpty, "\(run.of("finding"))")
        #expect(run.exitCode == 0)
        #expect(run.typesBuild.contains(Self.checkedWords("1 plugin")), "\(run.typesBuild)")
        #expect(StandaloneScriptTests.excluded(run).contains("ThirdPlugin.swift: vendored under Vendor/"))
    }

    /* A plugin's file as the file set gives it. */
    static func file(_ path: String, plugin: String, package: String) -> FileSet.OwnedFile {
        FileSet.OwnedFile(
            url: URL(fileURLWithPath: "\(package)/Plugins/\(plugin)/\(path)"),
            targetName: plugin,
            targetKind: PluginTypesPhase.targetKind,
            packageRoot: URL(fileURLWithPath: package),
        )
    }

    /*
     A plugin on a toolchain with no `PluginAPI` keeps no record, which makes the run incomplete, and the words say what
     is missing. Red when such a plugin is dropped, or checked without the module it imports.
     */
    @Test func aPluginWhoseInterfacesAreMissingHasNoRecordAndSaysWhy() throws {
        let folder = CheckFixture.scratch()
        defer { TemporaryFolder.remove(folder) }
        try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        let file = Self.file("Make.swift", plugin: "Make", package: folder.path)
        var phase = PluginTypesPhase(
            plugins: [file],
            package: PackageModel(name: "Control", root: folder, toolsVersion: "6.2.0", targets: []),
            scratchPath: folder.appendingPathComponent("scratch"),
            runner: ProcessRunner(),
        )
        phase.pluginInterfaces = folder.appendingPathComponent("PluginAPI")

        let result = try phase.run()

        #expect(result.filesWithoutRecord == [file.url.path])
        #expect(result.findings.isEmpty)
        #expect(result.words.contains("\(file.url.path) not checked: this toolchain has no"), "\(result.words)")
    }

    /*
     The options SwiftPM compiles a plugin with, its package's tools version choosing the language mode and what of the
     API it sees. Red when either comes from anywhere else.
     */
    @Test func aPluginIsCompiledAsItsToolsVersionSays() {
        let destination = PluginTypesPhase.Destination(
            interfaces: URL(fileURLWithPath: "/toolchain/PluginAPI"),
            target: "arm64-apple-macosx14.0",
            sdk: "/MacOSX.sdk",
        )
        func arguments(_ toolsVersion: String) -> [String] {
            PluginTypesPhase.arguments(
                plugin: "make-things",
                files: [URL(fileURLWithPath: "/package/Plugins/make-things/Make.swift")],
                toolsVersion: toolsVersion,
                destination: destination,
            )
        }
        #expect(
            arguments("6.2.0") == [
                "-module-name", "make_things", "-target", "arm64-apple-macosx14.0", "-swift-version", "6",
                "-package-description-version", "6.2.0", "-I", "/toolchain/PluginAPI", "-sdk", "/MacOSX.sdk",
                "-parse-as-library", "/package/Plugins/make-things/Make.swift",
            ]
        )
        #expect(Array(arguments("5.9.0")[4..<8]) == ["-swift-version", "5", "-package-description-version", "5.9.0"])
    }

    /*
     The version is the `minos` under the first `platform MACOS`, as `vtool -show-build` prints one for each
     architecture. Red when another platform's, or the SDK's version, is read.
     */
    @Test func theDeploymentTargetIsTheLibrarysOwn() {
        let shown = """
            /toolchain/libPackagePlugin.dylib (architecture arm64):
            Load command 9
             platform MACCATALYST
                minos 17.0
            Load command 10
                  cmd LC_BUILD_VERSION
             platform MACOS
                minos 14.0
                  sdk 27.2

            """
        #expect(PluginTypesPhase.deploymentTarget(inBuildVersions: shown) == "14.0")
        #expect(PluginTypesPhase.deploymentTarget(inBuildVersions: "a file with no build version\n") == nil)
    }

    /*
     Two packages' plugins of one name are two modules, each with records of its own, and one plugin's files are one
     module. Red when either package's record could vouch for the other's file.
     */
    @Test func pluginsOfOneNameInTwoPackagesAreKeptApart() {
        let modules = PluginTypesPhase.modules(of: [
            Self.file("Make.swift", plugin: "Make", package: "/package"),
            Self.file("Words.swift", plugin: "Make", package: "/package"),
            Self.file("Make.swift", plugin: "Make", package: "/package/Libraries/Kit"),
        ])
        #expect(modules.map { "\($0.name):\($0.files.count)" } == ["Make:2", "Make_2:1"])
    }
}

import Foundation
import Testing

@testable import CohereSwift

/*
 A target only another platform builds (#19c4rxr): its files are named as not built here, with why, and don't fail the
 run, while a target left out for any other reason still does.

 The first tests read manifests written as SwiftPM's `describe` and `dump-package` write them. The pipeline tests run
 the whole of cohere-swift over a package. Serialized, because each runs a check, and several at once only slow each
 other.
 */
@Suite(.serialized)
struct TargetReachTests {
    /* A package at `path` whose targets, products and dependencies are these, each as `dump-package` writes it. */
    static func package(
        at path: String = "/package",
        targets: [(name: String, kind: String, dependencies: String)],
        products: String = "",
        platforms: String = "",
    ) throws -> PackageModel {
        let described = targets.map {
            #"{"name":"\#($0.name)","type":"\#($0.kind)","path":"Sources/\#($0.name)","sources":["\#($0.name).swift"]}"#
        }
        let dumped = targets.map { #"{"name":"\#($0.name)","settings":[],"dependencies":[\#($0.dependencies)]}"# }
        return try PackageModel(
            root: URL(fileURLWithPath: path, isDirectory: true),
            describeJson: Data(
                #"{"name":"Example","targets":[\#(described.joined(separator: ","))],"products":[\#(products)],"platforms":[\#(platforms)]}"#
                    .utf8
            ),
            dumpPackageJson: Data(
                #"{"toolsVersion":{"_version":"6.2.0"},"swiftLanguageVersions":null,"targets":[\#(dumped.joined(separator: ","))]}"#
                    .utf8
            ),
        )
    }

    /* The targets of the package not built where it is checked, each with why. */
    static func notBuilt(_ package: PackageModel) -> [String: String] {
        let reach = TargetReach(package: package)
        return package.allPackages.reduce(into: [:]) { reasons, member in
            for target in member.targets {
                reasons[target.name] = reach.reasonNotBuilt(target: target.name, of: member)
            }
        }
    }

    static let onlyLinux =
        "not built on macOS, the platform this run checks: every dependency on its target is only for Linux"

    /* Each way a manifest declares a dependency on a target for Linux alone. */
    @Test(arguments: [
        #"{"target":["Other",{"platformNames":["linux"]}]}"#, #"{"byName":["Other",{"platformNames":["linux"]}]}"#,
    ])
    func aTargetLinkedOnlyOnLinuxIsNotBuiltOnAMac(dependency: String) throws {
        let package = try Self.package(targets: [("App", "library", dependency), ("Other", "library", "")])
        #expect(Self.notBuilt(package) == ["Other": Self.onlyLinux])
    }

    /*
     Every way a target is built here after all, one dependency on it being for Linux alone. Red when the first condition
     found is taken for the whole answer.
     */
    @Test func aTargetAnythingHereBuildsIsNotNamed() throws {
        let linux = #"{"byName":["Other",{"platformNames":["linux"]}]}"#
        let shapes: [(why: String, package: PackageModel)] = [
            (
                "another target depends on it everywhere",
                try Self.package(targets: [
                    ("App", "library", linux), ("Tool", "library", #"{"byName":["Other",null]}"#),
                    ("Other", "library", ""),
                ]),
            ),
            (
                "the condition names macOS too",
                try Self.package(targets: [
                    ("App", "library", #"{"byName":["Other",{"platformNames":["linux","macos"]}]}"#),
                    ("Other", "library", ""),
                ]),
            ),
            (
                "a product is built from it",
                try Self.package(
                    targets: [("App", "library", linux), ("Other", "library", "")],
                    products: #"{"name":"Kit","targets":["Other"],"type":{"library":["automatic"]}}"#,
                ),
            ),
            (
                "it is an executable, a product of its own",
                try Self.package(targets: [("App", "library", linux), ("Other", "executable", "")]),
            ),
            (
                "its condition is a trait's, which names no platform",
                try Self.package(targets: [
                    ("App", "library", #"{"byName":["Other",{"platformNames":[],"traits":["Extra"]}]}"#),
                    ("Other", "library", ""),
                ]),
            ),
            (
                "nothing depends on it",
                try Self.package(targets: [("App", "library", ""), ("Other", "library", "")]),
            ),
        ]
        for shape in shapes {
            #expect(Self.notBuilt(shape.package) == [:], "\(shape.why)")
        }
    }

    /*
     SwiftPM leaves out only the target a condition names: one that target alone depends on, everywhere, is built, and one
     both reach is not, once every target that names it is left out or names it for Linux.
     */
    @Test func whatOnlyATargetLeftOutDependsOnIsBuiltUnlessItIsLeftOutItself() throws {
        let linux = { (name: String) in #"{"byName":["\#(name)",{"platformNames":["linux"]}]}"# }
        let base = #"{"byName":["Base",null]}"#
        let built = try Self.package(targets: [
            ("App", "library", linux("Other")), ("Other", "library", base), ("Base", "library", ""),
        ])
        #expect(Self.notBuilt(built) == ["Other": Self.onlyLinux])

        let leftOut = try Self.package(targets: [
            ("App", "library", "\(linux("Other")),\(linux("Base"))"), ("Other", "library", base),
            ("Base", "library", ""),
        ])
        #expect(
            Self.notBuilt(leftOut) == [
                "Other": Self.onlyLinux,
                "Base":
                    "not built on macOS, the platform this run checks: every dependency on its target is for another platform or from a target that isn't built here either",
            ]
        )
    }

    /* The platform is the one the package is checked for. Red when a package for iOS alone is read as a Mac's. */
    @Test func aPackageForIosAloneIsReadForIos() throws {
        func package(_ platform: String) throws -> PackageModel {
            try Self.package(
                targets: [
                    ("App", "library", #"{"byName":["Other",{"platformNames":["\#(platform)"]}]}"#),
                    ("Other", "library", ""),
                ],
                platforms: #"{"name":"ios","version":"18.0"}"#,
            )
        }
        #expect(Self.notBuilt(try package("ios")) == [:])
        #expect(
            Self.notBuilt(try package("macos")) == [
                "Other":
                    "not built on iOS, the platform this run checks: every dependency on its target is only for macOS"
            ]
        )
    }

    /*
     A local package's targets, reached through its products: `Penguin`, whose product the root uses only on Linux, is
     not built, and `Stray`, which no product holds and nothing uses, is not explained. With tests of its own, the local
     package has a build server of its own, which builds its every product. Red when a target nothing reaches is excused.
     */
    @Test func aLocalPackagesTargetsAreReadThroughItsProducts() throws {
        func root(tests: Bool) throws -> PackageModel {
            let shapes = #"{"product":["Shapes","kit",null,null]}"#
            let penguin = #"{"product":["Penguin","kit",null,{"platformNames":["linux"]}]}"#
            var root = try Self.package(targets: [("App", "library", "\(shapes),\(penguin)")])
            root.localPackages = [
                try Self.package(
                    at: "/package/Kit",
                    targets: [("Shapes", "library", ""), ("Penguin", "library", ""), ("Stray", "library", "")]
                        + (tests ? [("ShapesTests", "test", #"{"byName":["Shapes",null]}"#)] : []),
                    products:
                        #"{"name":"Shapes","targets":["Shapes"]},{"name":"Penguin","targets":["Penguin"]}"#,
                )
            ]
            return root
        }
        #expect(Self.notBuilt(try root(tests: false)) == ["Penguin": Self.onlyLinux])
        #expect(Self.notBuilt(try root(tests: true)) == [:])
    }

    /* A dependency nobody could read may be the one that builds a target, so nothing is named. */
    @Test func aDependencyThatCannotBeReadNamesNothing() throws {
        let package = try Self.package(targets: [
            ("App", "library", #"{"byName":["Other",{"platformNames":["linux"]}]},{"later":{"name":"Other"}}"#),
            ("Other", "library", ""),
        ])
        #expect(Self.notBuilt(package) == [:])
    }

    /*
     The build server has the last word: a file named as not built here that it lists is a finding at the file, and one it
     doesn't list is none. Red when the manifest's reading alone decides, which would leave the file unchecked and passed.
     */
    @Test func aFileTheBuildServerListsAfterAllIsAFinding() {
        func file(_ name: String) -> FileSet.OwnedFile {
            FileSet.OwnedFile(
                url: URL(fileURLWithPath: "/package/Sources/\(name)/\(name).swift"),
                targetName: name,
                targetKind: "library",
            )
        }
        var target = BuildServerClient.Target(identifier: "other", displayName: "Other", tags: [], dependencies: [])
        target.sources = [.init(url: file("Other").url, language: "swift", isHeader: false)]
        let description = BuildServerClient.Description(
            outputPath: URL(fileURLWithPath: "/scratch/out"),
            indexStorePath: URL(fileURLWithPath: "/scratch/index-store"),
            targets: [target],
            options: [],
        )
        let findings = TypesPhase.builtAfterAll([file("Other"), file("Penguin")], by: description)
        #expect(findings.map(\.file) == ["/package/Sources/Other/Other.swift"])
        #expect(findings.map(\.severity) == [.error])
    }

    /* Each target of a pipeline test, with the settings the toolchain rules require. */
    static func target(_ name: String, dependencies: String = "") -> String {
        ".target(name: \"\(name)\", dependencies: [\(dependencies)], \(PluginTypesPhaseTests.settings))"
    }

    static func manifest(name: String, others: String = "", targets: [String]) -> String {
        """
        // swift-tools-version:6.2
        import PackageDescription

        let package = Package(
            name: "\(name)",
        \(others)    targets: [
                \(targets.joined(separator: ",\n        "))
            ]
        )

        """
    }

    /*
     `App` links `Other` on Linux alone, and `Other` uses `Base`, which only it depends on, and `Core`'s `shared()`, which
     nothing else calls. SwiftPM on a Mac builds all but `Other`.
     */
    static let linuxFiles: [String: String] = [
        "Package.swift": manifest(
            name: "App",
            targets: [
                target("App", dependencies: #""Core", .target(name: "Other", condition: .when(platforms: [.linux]))"#),
                target("Other", dependencies: #""Base", "Core""#), target("Base"), target("Core"),
            ],
        ),
        "Sources/App/App.swift": "import Core\n\nlet one = core()\n",
        "Sources/Core/Core.swift": "public func core() -> Int { 1 }\n\npublic func shared() -> Int { 2 }\n",
        "Sources/Base/Base.swift": "public func base() -> Int { 3 }\n",
        "Sources/Other/Other.swift": "import Base\nimport Core\n\npublic let two = base() + shared()\n",
    ]

    /*
     The package exits 0, and `Other`'s file is excluded with why, neither checked nor counted, while `Base`, which only
     `Other` uses, is checked. What `Other` uses is not called unused. Red when its files need a record, as they did, when
     `Base` is excused with it, and when the unused report never reads its names.
     */
    @Test func aPackageWithALinuxOnlyTargetPassesAndNamesItsFiles() async throws {
        let root = try CheckProofTests.package(Self.linuxFiles, named: "linux-only")
        defer { TemporaryFolder.remove(root) }

        let run = try await XcodeProjectPipelineTests.run(
            root: root,
            arguments: ["--no-fix", "--no-cache", "--unused"],
        )

        #expect(run.of("finding").isEmpty, "\(run.of("finding"))")
        #expect(run.filesWithoutRecord.isEmpty, "\(run.typesBuild)")
        #expect(run.exitCode == 0)
        #expect(run.complete == true)
        #expect(StandaloneScriptTests.excluded(run) == ["Other.swift: \(Self.onlyLinux)"])
        #expect(run.typesRecord["files"] as? Int == 3)
        #expect(!run.unused.contains { $0.contains("shared") || $0.contains("base") }, "\(run.unused)")
    }

    /*
     A local package's `Stray`, which no product holds and nothing uses, is not in the root's build, and no condition
     says why, so its file has no record and fails the run. Red when every target the build server leaves out is excused.
     */
    @Test func aTargetLeftOutForNoReasonWeCanNameFailsTheRun() async throws {
        let root = try CheckProofTests.package(
            [
                "Package.swift": Self.manifest(
                    name: "App",
                    others: "    dependencies: [.package(path: \"Kit\")],\n",
                    targets: [Self.target("App", dependencies: #".product(name: "Shapes", package: "Kit")"#)],
                ),
                "Sources/App/App.swift": "import Shapes\n\nlet square = Square()\n",
                "Kit/Package.swift": Self.manifest(
                    name: "Kit",
                    others: "    products: [.library(name: \"Shapes\", targets: [\"Shapes\"])],\n",
                    targets: [Self.target("Shapes"), Self.target("Stray")],
                ),
                "Kit/Sources/Shapes/Square.swift": "public struct Square {\n    public init() {}\n}\n",
                "Kit/Sources/Stray/Stray.swift": "struct Stray {}\n",
            ],
            named: "stray",
        )
        defer { TemporaryFolder.remove(root) }

        let run = try await XcodeProjectPipelineTests.run(root: root, arguments: ["--no-fix", "--no-cache"])

        #expect(run.filesWithoutRecord == ["Stray.swift"], "\(run.typesBuild)")
        #expect(StandaloneScriptTests.excluded(run).isEmpty)
        #expect(run.complete == false)
        #expect(run.exitCode == 1)
    }
}

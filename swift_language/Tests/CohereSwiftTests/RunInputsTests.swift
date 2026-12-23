import Foundation
import Testing

@testable import CohereSwift

/*
 The inputs record is the whole of what the driver's replay proves unchanged (#nkk91tv), so each kind of input a
 verdict is read from has a test here: record the inputs, make one change of that kind, and the replay's check, which
 stats every recorded path again, must see something move. A kind the record leaves out is a replay that repeats a
 stale verdict, the one failure cohere exists to end, so each test is the control for one line of `RunInputs.record`.

 `moved(after:)` is the replay's check restated: every recorded file or directory is there with the same size (a
 file's), modification time, change time and identity, and every recorded absent path is still not there, the same
 comparison `program.RunCacheInput.stillMatches` makes in the driver.
 */
struct RunInputsTests {
    /*
     A package inside a repository at `repository/package`, so a `.gitignore` above the package is the repository's
     and not walked, with a path dependency beside it at `repository/Shared`, outside the package's root, and a toolchain
     laid out as an Xcode lays one out.
     */
    struct Project {
        var base: URL
        var repository: URL
        var root: URL
        var shared: URL
        var developer: URL
        var toolchainExecutable: URL
        var pathDirectory: URL
        /* The settings files the driver names, as `CommandOptions.settingsFilesNamed` lists them. */
        var settingsFiles: [URL]

        init() throws {
            base = TemporaryFolder.base.appendingPathComponent(
                "cohere-swift-inputs-\(UUID().uuidString)",
                isDirectory: true,
            )
            repository = base.appendingPathComponent("repository", isDirectory: true)
            root = repository.appendingPathComponent("package", isDirectory: true)
            shared = repository.appendingPathComponent("Shared", isDirectory: true)
            developer = base.appendingPathComponent("Xcode.app/Contents/Developer", isDirectory: true)
            toolchainExecutable = developer.appendingPathComponent(
                "Toolchains/XcodeDefault.xctoolchain/usr/bin/swift"
            )
            pathDirectory = base.appendingPathComponent("bin", isDirectory: true)
            settingsFiles = RunInputsTests.settingsNamed(
                source: root.appendingPathComponent("Cohere.ts"),
                candidates: RunInputsTests.candidates(beside: root),
            )
            try Self.write(
                [
                    ".gitignore": "Ignored.swift\n",
                    ".git/info/exclude": "",
                    "package/Package.swift": "// swift-tools-version:6.2\n",
                    "package/Package.resolved": "{\"pins\":[]}\n",
                    "package/Cohere.ts": "export default { swift: { rules: {} } }\n",
                    "package/Sources/App/App.swift": "struct App {}\n",
                    "package/Sources/App/Second.swift": "struct Second {}\n",
                    "package/project.yml": "name: App\n",
                    "package/Resources/Assets.xcassets/Contents.json": "{}\n",
                    "package/Resources/Assets.xcassets/AppIcon.appiconset/Contents.json": "{}\n",
                    "Shared/Package.swift": "// swift-tools-version:6.2\n",
                    "Shared/Sources/Shared/Shared.swift": "struct Shared {}\n",
                ],
                under: repository,
            )
            try Self.write(
                [
                    "Toolchains/XcodeDefault.xctoolchain/usr/bin/swift": "#!/bin/sh\n",
                    "Toolchains/XcodeDefault.xctoolchain/usr/bin/swift-frontend": "frontend 1\n",
                    "Toolchains/XcodeDefault.xctoolchain/ToolchainInfo.plist": "<plist>1</plist>\n",
                    "Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk/SDKSettings.json": "{\"Version\":\"27.0\"}\n",
                    "../version.plist": "<plist>27.0</plist>\n",
                ],
                under: developer,
            )
            try Self.write(["swift": "#!/bin/sh\nexec swift \"$@\"\n"], under: pathDirectory)
            try FileManager.default.setAttributes(
                [.posixPermissions: 0o755],
                ofItemAtPath: pathDirectory.appendingPathComponent("swift").path,
            )
        }

        static func write(_ files: [String: String], under directory: URL) throws {
            for (path, text) in files {
                let url = directory.appendingPathComponent(path).standardizedFileURL
                try FileManager.default.createDirectory(
                    at: url.deletingLastPathComponent(),
                    withIntermediateDirectories: true,
                )
                try text.write(to: url, atomically: true, encoding: .utf8)
            }
        }

        /*
         The package as SwiftPM describes it: one target of two files, and the path dependency beside it, loaded unless
         `withShared` is false, as a local package or, with `sharedOutside`, as a path dependency outside the package
         described for its inputs alone. `resources` are the target's resource folders as `describe` writes them,
         absolute, `appTarget` is the target's own entry in `dump-package`, to give it settings or a plugin, and
         `extraTargets` are more of `describe`'s target entries, each led by a comma.
         */
        func package(
            projectKind: PackageModel.ProjectKind = .swiftPackage,
            withShared: Bool = true,
            sharedOutside: Bool = false,
            resources: [URL] = [],
            appTarget: String = "",
            extraTargets: String = "",
        ) throws -> PackageModel {
            let dump = #"{"toolsVersion":{"_version":"6.2.0"},"swiftLanguageVersions":null,"targets":[]}"#
            let resourceEntries = resources.map { #"{"path":"\#($0.path)","rule":{"copy":{}}}"# }
                .joined(separator: ",")
            var model = try PackageModel(
                root: root,
                describeJson: Data(
                    #"{"name":"App","targets":[{"name":"App","type":"library","module_type":"SwiftTarget","path":"Sources/App","sources":["App.swift","Second.swift"],"resources":[\#(resourceEntries)]}\#(extraTargets)],"dependencies":[{"identity":"shared","type":"fileSystem","path":"\#(shared.path)"}]}"#
                        .utf8
                ),
                dumpPackageJson: Data(
                    #"{"toolsVersion":{"_version":"6.2.0"},"swiftLanguageVersions":null,"targets":[\#(appTarget)]}"#
                        .utf8
                ),
            )
            let sharedModel = try PackageModel(
                root: shared,
                describeJson: Data(
                    #"{"name":"Shared","targets":[{"name":"Shared","type":"library","module_type":"SwiftTarget","path":"Sources/Shared","sources":["Shared.swift"]}]}"#
                        .utf8
                ),
                dumpPackageJson: Data(dump.utf8),
            )
            model.localPackages = withShared && !sharedOutside ? [sharedModel] : []
            model.outsidePackages = withShared && sharedOutside ? [sharedModel] : []
            model.projectKind = projectKind
            return model
        }

        /* The record a run over the package would write now. */
        func record(
            projectKind: PackageModel.ProjectKind = .swiftPackage,
            withShared: Bool = true,
            resources: [URL] = [],
            appTarget: String = "",
        ) throws -> InputsRecord {
            try record(
                of: package(
                    projectKind: projectKind,
                    withShared: withShared,
                    resources: resources,
                    appTarget: appTarget,
                )
            )
        }

        /* The record a run over `package` would write now. */
        func record(of package: PackageModel) throws -> InputsRecord {
            let fileSet = try FileSet.build(package: package)
            return RunInputs.record(
                package: package,
                fileSet: fileSet,
                boundary: repository,
                settingsFiles: settingsFiles,
                toolchainExecutable: toolchainExecutable.path,
                environment: ["PATH": pathDirectory.path],
            )
        }
    }

    /* The settings files a run handed `source` and `candidates` names in its inputs record. */
    static func settingsNamed(source: URL?, candidates: [URL]) -> [URL] {
        var options = CommandOptions()
        options.settingsSource = source
        options.settingsCandidates = candidates
        return options.settingsFilesNamed
    }

    /* Each name the driver hands as a root's settings file, beside `root`, the first the one a root should hold. */
    static func candidates(beside root: URL) -> [URL] {
        ["Cohere.ts", "Cohere.jsonc"].map { root.appendingPathComponent($0) }
    }

    /* What the replay's check compares for one recorded path, as text, so two readings compare as equal or not. */
    static func signature(of path: String, recordedAbsent: Bool) -> String {
        let url = URL(fileURLWithPath: path).resolvingSymlinksInPath()
        let keys: Set<URLResourceKey> = [
            .isDirectoryKey, .fileSizeKey, .contentModificationDateKey, .attributeModificationDateKey,
            .fileResourceIdentifierKey,
        ]
        guard FileManager.default.fileExists(atPath: url.path), let values = try? url.resourceValues(forKeys: keys)
        else {
            return "absent"
        }
        if recordedAbsent {
            return "there"
        }
        let size = values.isDirectory == true ? "" : "\(values.fileSize ?? -1)"
        let modified = values.contentModificationDate?.timeIntervalSinceReferenceDate ?? -1
        let changed = values.attributeModificationDate?.timeIntervalSinceReferenceDate ?? -1
        return
            "\(values.isDirectory == true)\t\(size)\t\(modified)\t\(changed)\t\(String(describing: values.fileResourceIdentifier))"
    }

    static func signatures(of record: InputsRecord) -> [String: String] {
        var signatures: [String: String] = [:]
        for path in record.files + record.directories {
            signatures[path] = signature(of: path, recordedAbsent: false)
        }
        for path in record.absent {
            signatures[path] = signature(of: path, recordedAbsent: true)
        }
        return signatures
    }

    /*
     The recorded paths whose signature moved across `change`, as the replay would find them: a recorded run, then the
     change, then the check. Empty means the replay would repeat the recorded verdict over the changed tree.
     */
    static func moved(
        in project: Project,
        projectKind: PackageModel.ProjectKind = .swiftPackage,
        resources: [URL] = [],
        appTarget: String = "",
        after change: () throws -> Void,
    ) throws -> Moved {
        try moved(
            in: project,
            of: project.package(projectKind: projectKind, resources: resources, appTarget: appTarget),
            after: change,
        )
    }

    /* `moved(in:after:)` for a run over `package`. */
    static func moved(in project: Project, of package: PackageModel, after change: () throws -> Void) throws -> Moved {
        let record = try project.record(of: package)
        let before = signatures(of: record)
        /* The file systems' clocks are fine-grained, and a change in the same instant as the reading would still move a change time; the pause only keeps a reader of a failure from wondering. */
        Thread.sleep(forTimeInterval: 0.01)
        try change()
        let after = signatures(of: record)
        return Moved(paths: before.keys.filter { before[$0] != after[$0] }.sorted())
    }

    /* Recorded paths, the ones a change moved or the ones a record names absent. */
    struct Moved {
        var paths: [String]

        var isEmpty: Bool { paths.isEmpty }

        func contains(_ path: String) -> Bool { paths.contains(path) }

        /* Whether the path at `url` is among them, however either spells the links on the way. */
        func holds(_ url: URL) -> Bool {
            let wanted = url.resolvingSymlinksInPath().path
            return paths.contains { URL(fileURLWithPath: $0).resolvingSymlinksInPath().path == wanted }
        }
    }

    static func rewrite(_ url: URL, _ text: String) throws {
        try text.write(to: url, atomically: false, encoding: .utf8)
    }

    /* The control: with nothing changed nothing moves, and the record is the same twice, or every test below would pass on noise. */
    @Test func nothingMovesWhenNothingChanges() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let first = try project.record()
        #expect(try Self.moved(in: project) {}.isEmpty)
        #expect(try project.record() == first)
        #expect(!first.files.isEmpty && !first.directories.isEmpty)
    }

    @Test func aSourceEditIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let source = project.root.appendingPathComponent("Sources/App/App.swift")
        #expect(try !Self.moved(in: project) { try Self.rewrite(source, "struct App { let edited = 1 }\n") }.isEmpty)
    }

    /* A file no record names yet: only the listing of the directory it lands in can say it arrived. */
    @Test func aNewFileIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let moved = try Self.moved(in: project) {
            try Self.rewrite(project.root.appendingPathComponent("Sources/App/Third.swift"), "struct Third {}\n")
        }
        #expect(moved.holds(project.root.appendingPathComponent("Sources/App")))
    }

    @Test func aDeletedFileIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        #expect(
            try !Self.moved(in: project) {
                try FileManager.default.removeItem(at: project.root.appendingPathComponent("Sources/App/Second.swift"))
            }
            .isEmpty
        )
    }

    @Test func aChangedResolvedFileIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let resolved = project.root.appendingPathComponent("Package.resolved")
        #expect(
            try !Self.moved(in: project) { try Self.rewrite(resolved, "{\"pins\":[{\"identity\":\"x\"}]}\n") }.isEmpty
        )
        /* One appearing where there was none moves the pins as surely as an edit. */
        try FileManager.default.removeItem(at: resolved)
        #expect(try !Self.moved(in: project) { try Self.rewrite(resolved, "{\"pins\":[]}\n") }.isEmpty)
    }

    @Test func aChangedManifestIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let manifest = project.root.appendingPathComponent("Package.swift")
        #expect(
            try !Self.moved(in: project) { try Self.rewrite(manifest, "// swift-tools-version:6.3\n// edited\n") }
                .isEmpty
        )
    }

    /* The settings named by flag can live anywhere, so it is named by itself and not only by a walk that may not reach it. */
    @Test func aChangedSettingsFileIsNoticed() throws {
        var project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        #expect(
            try !Self.moved(in: project) {
                try Self.rewrite(
                    project.root.appendingPathComponent("Cohere.ts"),
                    "export default { swift: { rules: { 'cohere-swift/force-cast': 'off' } } }\n",
                )
            }
            .isEmpty
        )
        let elsewhere = project.base.appendingPathComponent("Elsewhere/Cohere.ts")
        project.settingsFiles = Self.settingsNamed(source: elsewhere, candidates: [])
        try Project.write(["Elsewhere/Cohere.ts": "export default {}\n"], under: project.base)
        let moved = try Self.moved(in: project) { try Self.rewrite(elsewhere, "export default { swift: {} }\n") }
        #expect(moved.holds(elsewhere))
    }

    /*
     Beside a root no walk reaches, the source the driver read is named as a file and every other candidate as absent,
     so an edit to the one, or another appearing, which changes what the driver hands over, is a replay's miss.
     */
    @Test func everySettingsCandidateIsNamedBesideTheRoot() throws {
        try XcodeTypesPhaseTests.withFolder { folder in
            let project = folder.appendingPathComponent("project", isDirectory: true)
            try FileManager.default.createDirectory(at: project, withIntermediateDirectories: true)
            let candidates = Self.candidates(beside: folder)
            let source = candidates[0]
            let other = candidates[1]
            try Self.rewrite(source, "export default {}\n")
            let record = RunInputs.record(
                package: PackageModel(name: "Fixture", root: project, toolsVersion: "", targets: []),
                fileSet: FileSet(filesInPackage: [], owned: [], excluded: [], note: ""),
                boundary: folder,
                settingsFiles: Self.settingsNamed(source: source, candidates: candidates),
                toolchainExecutable: nil,
                environment: [:],
            )
            #expect(Moved(paths: record.files).holds(source))
            #expect(Moved(paths: record.absent).holds(other))

            let before = Self.signatures(of: record)
            Thread.sleep(forTimeInterval: 0.01)
            try Self.rewrite(other, "{}\n")
            try Self.rewrite(source, "export default { swift: {} }\n")
            let after = Self.signatures(of: record)
            let moved = Moved(paths: before.keys.filter { before[$0] != after[$0] })
            #expect(moved.holds(other), "another candidate appeared and no recorded path moved for it")
            #expect(moved.holds(source))
        }
    }

    /* The repository's `.gitignore` sits above the package, where no walk goes, and decides what is ours all the same, as `info/exclude` does. */
    @Test func aChangedIgnoreFileIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let above = project.repository.appendingPathComponent(".gitignore")
        #expect(try Self.moved(in: project) { try Self.rewrite(above, "Ignored.swift\nApp.swift\n") }.holds(above))
        let exclude = project.repository.appendingPathComponent(".git/info/exclude")
        #expect(try Self.moved(in: project) { try Self.rewrite(exclude, "Second.swift\n") }.holds(exclude))
        #expect(
            try !Self.moved(in: project) {
                try Self.rewrite(project.root.appendingPathComponent("Sources/.gitignore"), "App.swift\n")
            }
            .isEmpty
        )
    }

    /* `git add -f` moves only the index, and the file it tracks is ours from then on, whatever the ignore files say. */
    @Test func aChangedIndexIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let index = project.repository.appendingPathComponent(".git/index")
        #expect(
            try Self.moved(in: project) { try GitIndexTests.indexBytes(paths: ["Ignored.swift"]).write(to: index) }
                .holds(index)
        )
    }

    /*
     The index the file set read whole is named under `trackedIgnored` too (#jem2gsa), so the driver keys it on what
     it decides rather than on bytes every `git status` rewrites: with the repository's root, and the directory the
     file set asked about, the package's own below the root, the root itself for a package at the root, and the root
     again when a path dependency beside the package was asked about too, since a narrower scope would replay stale.
     */
    @Test func theIndexIsNamedWithTheScopeItsAnswersWereAskedFor() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let repository = project.repository.resolvingSymlinksInPath()
        try GitIndexTests.indexBytes(paths: ["package/Package.swift"])
            .write(to: project.repository.appendingPathComponent(".git/index"))
        func named(_ repository: URL, scope: String) -> [InputsRecord.TrackedIgnored] {
            let index = RunInputs.path(repository.appendingPathComponent(".git/index"))
            return [InputsRecord.TrackedIgnored(index: index, root: RunInputs.path(repository), scope: scope)]
        }

        let below = try project.record(withShared: false)
        #expect(below.trackedIgnored == named(repository, scope: "package"))
        #expect(below.files.contains(RunInputs.path(repository.appendingPathComponent(".git/index"))))
        #expect(try project.record().trackedIgnored == named(repository, scope: ""))

        /* A repository of the package's own: its index is read, and the path dependency, outside it, asks nothing. */
        try Project.write([".git/info/exclude": ""], under: project.root)
        try GitIndexTests.indexBytes(paths: ["Package.swift"])
            .write(to: project.root.appendingPathComponent(".git/index"))
        #expect(try project.record().trackedIgnored == named(project.root.resolvingSymlinksInPath(), scope: ""))
    }

    /* An index the reader fell back from stays keyed on its bytes, a plain file among the inputs, as it was. */
    @Test func anIndexReadWithAFallbackIsNotNamedForItsDigest() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let index = project.repository.appendingPathComponent(".git/index")
        try Data("not an index".utf8).write(to: index)
        let record = try project.record(withShared: false)
        #expect(record.trackedIgnored.isEmpty)
        #expect(record.files.contains(RunInputs.path(index.resolvingSymlinksInPath())))
    }

    /* The path dependency sits outside the package's root, so only its own walk sees a file added to it. */
    @Test func aLocalPackagesSourceIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let source = project.shared.appendingPathComponent("Sources/Shared/Shared.swift")
        #expect(
            try Self.moved(in: project) { try Self.rewrite(source, "struct Shared { let edited = 1 }\n") }.holds(source)
        )
        /* Its manifest is no file of ours and no target's source, so only its package's own walk and manifest name it. */
        let manifest = project.shared.appendingPathComponent("Package.swift")
        #expect(
            try Self.moved(in: project) { try Self.rewrite(manifest, "// swift-tools-version:6.3\n// edited\n") }
                .holds(manifest)
        )
        let listing = RunInputs.path(project.shared.appendingPathComponent("Sources/Shared"))
        #expect(
            try Self.moved(in: project) {
                try Self.rewrite(
                    project.shared.appendingPathComponent("Sources/Shared/Another.swift"),
                    "struct Another {}\n",
                )
            }
            .contains(listing)
        )
    }

    /*
     A busy folder beside the targets that no build reads: data a running app rewrites, ignored by git, and another
     language's files. The record names what a build reads, from the package's description (#5ssmnpm), so the folder
     moving replays: ahraos-presence's `Local/`, 431,986 of its 463,720 named paths, rewrote files every few minutes and
     no run of it ever replayed. A target's own file moving still moves the record.
     */
    @Test func aBusyFolderNoTargetReadsMovesNothing() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(
            [
                ".gitignore": "Local/\n",
                "Local/Assets/Body.vrm": "model 1\n",
                "Tools/Presence/Assets.js": "export const assets = 1\n",
            ],
            under: project.root,
        )
        let busy = try Self.moved(in: project) {
            try Self.rewrite(project.root.appendingPathComponent("Local/Assets/Body.vrm"), "model 2, longer\n")
            try Self.rewrite(project.root.appendingPathComponent("Local/Assets/Added.vrm"), "model\n")
            try Self.rewrite(
                project.root.appendingPathComponent("Tools/Presence/Assets.js"),
                "export const assets = 2\n",
            )
        }
        #expect(busy.isEmpty, "a folder no target reads moved the record: \(busy.paths)")
        let source = project.root.appendingPathComponent("Sources/App/Second.swift")
        #expect(
            try Self.moved(in: project) { try Self.rewrite(source, "struct Second { let edited = 1 }\n") }.holds(source)
        )
    }

    /* A target's folder is walked whole, so a file there that is no source, ignored by git, a header its build reads, is named. */
    @Test func anIgnoredFileInATargetsFolderIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(
            [".gitignore": "Sources/App/include/\n", "Sources/App/include/shim.h": "int shim;\n"],
            under: project.root,
        )
        let header = project.root.appendingPathComponent("Sources/App/include/shim.h")
        #expect(try Self.moved(in: project) { try Self.rewrite(header, "int shim, more;\n") }.holds(header))
    }

    /*
     A resource folder that is a link to a folder elsewhere, as a model kept under an ignored `Local/` would be, is walked
     through its link: an edit there moves the record, since the build copies what the link points at.
     */
    @Test func aResourceFolderLinkedElsewhereIsWalkedThroughItsLink() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let elsewhere = project.root.appendingPathComponent("Local/Models", isDirectory: true)
        try Project.write(["Local/Models/weights.bin": "weights 1\n"], under: project.root)
        let link = project.root.appendingPathComponent("Sources/App/Models")
        try FileManager.default.createSymbolicLink(at: link, withDestinationURL: elsewhere)
        let weights = elsewhere.appendingPathComponent("weights.bin")
        let moved = try Self.moved(in: project, resources: [link]) {
            try Self.rewrite(weights, "weights 2, longer\n")
        }
        #expect(moved.holds(weights), "an edit behind a resource's link moved nothing: \(moved.paths)")
    }

    /* A root target that applies a build tool plugin of its own package may read any file, so its package keeps the whole walk and says why. */
    @Test func aTargetApplyingAPluginKeepsTheWholeWalk() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(["Local/Data/input.json": "{}\n"], under: project.root)
        let plugin = #"{"name":"App","pluginUsages":[{"plugin":["Generate",null]}],"settings":[]}"#
        let input = project.root.appendingPathComponent("Local/Data/input.json")
        #expect(
            try Self.moved(in: project, appTarget: plugin) { try Self.rewrite(input, "{\"edited\":true}\n") }
                .holds(input)
        )
        let roots = BuildInputRoots(package: try project.package(appTarget: plugin))
        #expect(
            roots.wholeWalks == [
                "App keeps the whole walk of its folder: target App applies the build plugin Generate, which can read any file"
            ]
        )
    }

    /*
     The rule's other side: a remote dependency's plugin, applied to that package's own targets, never forces the whole
     walk, since its checkout is in the scratch and pinned by `Package.resolved`, where no walk ever reached. The root
     here depends on a remote package and applies no plugin, so its folder is not walked whole and it says nothing. A
     root target applying that same remote package's plugin is the first side, and keeps the whole walk.
     */
    @Test func aRemoteDependencysPluginDoesNotForceTheWholeWalk() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let package = try PackageModel(
            root: project.root,
            describeJson: Data(
                #"{"name":"App","targets":[{"name":"App","type":"library","module_type":"SwiftTarget","path":"Sources/App","sources":["App.swift","Second.swift"]}],"dependencies":[{"identity":"mlx-swift","type":"sourceControl"}]}"#
                    .utf8
            ),
            dumpPackageJson: Data(
                #"{"toolsVersion":{"_version":"6.2.0"},"swiftLanguageVersions":null,"targets":[{"name":"App","settings":[]}]}"#
                    .utf8
            ),
        )
        let roots = BuildInputRoots(package: package)
        #expect(roots.wholeWalks.isEmpty, "\(roots.wholeWalks)")
        #expect(!roots.roots.contains { RunInputs.path($0) == RunInputs.path(project.root) })
        let applied = #"{"name":"App","pluginUsages":[{"plugin":["CudaBuild","mlx-swift"]}],"settings":[]}"#
        #expect(
            BuildInputRoots(package: try project.package(appTarget: applied)).wholeWalks == [
                "App keeps the whole walk of its folder: target App applies the build plugin CudaBuild, which can read any file"
            ]
        )
    }

    /*
     A compile flag naming a path reads what the description cannot bound, so its package keeps the whole walk; one that
     names none, an optimization level, does not.
     */
    @Test func anUnsafeFlagNamingAPathKeepsTheWholeWalk() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(["Local/Headers/shim.h": "int shim;\n"], under: project.root)
        let header = project.root.appendingPathComponent("Local/Headers/shim.h")
        let naming =
            #"{"name":"App","settings":[{"kind":{"unsafeFlags":{"_0":["-Xcc","-I../../Local/Headers"]}},"tool":"swift"}]}"#
        #expect(
            try Self.moved(in: project, appTarget: naming) { try Self.rewrite(header, "int shim, more;\n") }.holds(
                header
            )
        )
        #expect(
            BuildInputRoots(package: try project.package(appTarget: naming)).wholeWalks == [
                "App keeps the whole walk of its folder: target App's unsafe flag -Xcc may read any file"
            ]
        )
        let optimizing =
            #"{"name":"App","settings":[{"kind":{"unsafeFlags":{"_0":["-O"]}},"tool":"swift"},{"kind":{"unsafeFlags":{"_0":["-Xlinker","-rpath","-Xlinker","@executable_path/../Frameworks"]}},"tool":"linker"}]}"#
        #expect(
            try Self.moved(in: project, appTarget: optimizing) { try Self.rewrite(header, "int shim;\n") }.isEmpty
        )
        #expect(BuildInputRoots(package: try project.package(appTarget: optimizing)).wholeWalks.isEmpty)
        /* A bare word is a value only after a flag that takes one; after any other it is an input the compiler reads (cache's review). */
        let extraInput =
            #"{"name":"App","settings":[{"kind":{"unsafeFlags":{"_0":["-O","Extra.swift"]}},"tool":"swift"}]}"#
        #expect(
            BuildInputRoots(package: try project.package(appTarget: extraInput)).wholeWalks == [
                "App keeps the whole walk of its folder: target App's unsafe flag Extra.swift may read any file"
            ]
        )
        #expect(BuildInputRoots.firstFlagThatMayRead(["-working-directory", "Elsewhere"]) == "-working-directory")
        #expect(
            BuildInputRoots.firstFlagThatMayRead([
                "-enable-experimental-feature", "Lifetimes", "-D", "DEBUG", "-w", "-Onone",
            ])
                == nil
        )
    }

    /*
     A path dependency outside the package that SwiftPM described is walked by its own description, as the root is
     (#5ssmnpm): ahraos-presence's tools each depend on `../../Libraries`, which a whole walk never reached anyway, and said
     so on every run. A busy folder beside its target moves nothing, an edit in its target still moves the record, and
     the run has nothing to say.
     */
    @Test func aDescribedPathDependencyOutsideThePackageIsWalkedByItsDescription() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(["Notes/data.txt": "one\n"], under: project.shared)
        let package = try project.package(sharedOutside: true)
        #expect(BuildInputRoots(package: package).wholeWalks.isEmpty)
        let busy = try Self.moved(in: project, of: package) {
            try Self.rewrite(project.shared.appendingPathComponent("Notes/data.txt"), "one and two\n")
        }
        #expect(busy.isEmpty, "a folder no target of the dependency reads moved the record: \(busy.paths)")
        let source = project.shared.appendingPathComponent("Sources/Shared/Shared.swift")
        #expect(
            try Self.moved(in: project, of: package) { try Self.rewrite(source, "struct Shared { let edited = 1 }\n") }
                .holds(source)
        )
    }

    /* A binary target's artifact is its folder, so a replaced framework, whose interface the check reads, moves the record. */
    @Test func aBinaryTargetsArtifactIsWalked() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(["Frameworks/Bin.xcframework/Info.plist": "<plist>1</plist>\n"], under: project.root)
        let binary =
            #",{"name":"Bin","type":"binary","module_type":"BinaryTarget","path":"Frameworks/Bin.xcframework"}"#
        let plist = project.root.appendingPathComponent("Frameworks/Bin.xcframework/Info.plist")
        let moved = try Self.moved(in: project, of: project.package(extraTargets: binary)) {
            try Self.rewrite(plist, "<plist>2, replaced</plist>\n")
        }
        #expect(moved.holds(plist))
    }

    /* A C target as `describe` writes one, at `Sources/CLib`. */
    static let cTarget =
        #",{"name":"CLib","type":"library","module_type":"ClangTarget","path":"Sources/CLib","sources":["shim.c"]}"#

    /*
     A C target's source including a header in a sibling folder no target names, with no flag (cache's review): the scan
     names the header, so an edit there moves the record, and a module map's `header` line does the same.
     */
    @Test func aCIncludeOutsideItsTargetIsNamed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(
            [
                "Sources/CLib/shim.c": "#include \"../../shared/config.h\"\nint shim(void) { return CONFIG; }\n",
                "Sources/CLib/include/module.modulemap": "module CLib { header \"../../../shared/exported.h\" }\n",
                "shared/config.h": "#define CONFIG 1\n",
                "shared/exported.h": "int shim(void);\n",
            ],
            under: project.root,
        )
        let package = try project.package(extraTargets: Self.cTarget)
        #expect(BuildInputRoots(package: package).wholeWalks.isEmpty)
        for header in ["shared/config.h", "shared/exported.h"] {
            let url = project.root.appendingPathComponent(header)
            #expect(
                try Self.moved(in: project, of: package) { try Self.rewrite(url, "#define CONFIG 2 /* edited */\n") }
                    .holds(url),
                "an edit to \(header), which the C target reads, moved nothing",
            )
        }
    }

    /*
     An include the scan cannot place keeps the whole walk and says why: one by a macro the build defines, and one
     climbing with `..` to nothing. One by a macro defined nowhere is never compiled, as Eigen's plugin hooks are not in
     ahraos-presence, so it reads nothing.
     */
    @Test func aCIncludeTheScanCannotPlaceKeepsTheWholeWalk() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let shim = project.root.appendingPathComponent("Sources/CLib/shim.c")
        try Project.write(
            ["Sources/CLib/shim.c": "#ifdef HOOK\n#include HOOK\n#endif\nint shim(void) { return 1; }\n"],
            under: project.root,
        )
        #expect(BuildInputRoots(package: try project.package(extraTargets: Self.cTarget)).wholeWalks.isEmpty)
        let scanned = RunInputs.path(shim.resolvingSymlinksInPath())
        try Self.rewrite(shim, "#define HOOK \"../elsewhere.h\"\n#include HOOK\nint shim(void) { return 1; }\n")
        #expect(
            BuildInputRoots(package: try project.package(extraTargets: Self.cTarget)).wholeWalks == [
                "App keeps the whole walk of its folder: target CLib: \(scanned) includes the macro HOOK, which this build defines, so what it reads cannot be placed"
            ]
        )
        try Self.rewrite(shim, "#include \"../../gone/config.h\"\nint shim(void) { return 1; }\n")
        #expect(
            BuildInputRoots(package: try project.package(extraTargets: Self.cTarget)).wholeWalks == [
                "App keeps the whole walk of its folder: target CLib: \(scanned) reads \"../../gone/config.h\", which nothing here can place"
            ]
        )
    }

    /*
     A target whose kind the description does not give, or gives as one not known here, may be a C one, so the package
     keeps the whole walk and says why, and an edit to a header its source includes from a sibling folder moves the
     record. Red with such a target taken for Swift, which is never scanned: the header is not named.
     */
    @Test func aTargetOfNoKnownKindKeepsTheWholeWalk() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(
            [
                "Sources/CLib/shim.c": "#include \"../../shared/config.h\"\nint shim(void) { return CONFIG; }\n",
                "shared/config.h": "#define CONFIG 1\n",
            ],
            under: project.root,
        )
        let header = project.root.appendingPathComponent("shared/config.h")
        for (kind, said) in [("", "SwiftPM names none"), (#""module_type":"ClangModule","#, "ClangModule")] {
            let target =
                #",{"name":"CLib","type":"library",\#(kind)"path":"Sources/CLib","sources":["shim.c"]}"#
            let package = try project.package(extraTargets: target)
            #expect(
                BuildInputRoots(package: package).wholeWalks == [
                    "App keeps the whole walk of its folder: target CLib is of a kind not known here (\(said)), so what it may read outside its folder is not known"
                ]
            )
            #expect(
                try Self.moved(in: project, of: package) {
                    try Self.rewrite(header, "#define CONFIG 22 /* \(said) */\n")
                }
                .holds(header)
            )
        }
        #expect(BuildInputRoots(package: try project.package(extraTargets: Self.cTarget)).wholeWalks.isEmpty)
    }

    /* A path dependency no description here reads, outside the package, keeps its whole walk, as before, and says why. */
    @Test func aPathDependencyNothingDescribesKeepsItsWholeWalk() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write(["Notes/data.txt": "one\n"], under: project.shared)
        let notes = project.shared.appendingPathComponent("Notes/data.txt")
        let record = try project.record(withShared: false)
        let before = Self.signatures(of: record)
        Thread.sleep(forTimeInterval: 0.01)
        try Self.rewrite(notes, "one and two\n")
        let after = Self.signatures(of: record)
        #expect(Moved(paths: before.keys.filter { before[$0] != after[$0] }).holds(notes))
        #expect(
            BuildInputRoots(package: try project.package(withShared: false)).wholeWalks == [
                "\(RunInputs.path(project.shared)) keeps the whole walk of its folder: a path dependency SwiftPM could not describe"
            ]
        )
    }

    @Test func aChangedSpecificationIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let specification = project.root.appendingPathComponent("project.yml")
        #expect(
            try Self.moved(in: project, projectKind: .xcodeGen) {
                try Self.rewrite(specification, "name: App\ntargets: {}\n")
            }
            .holds(specification)
        )
    }

    /* An asset catalog generates symbols the type-checker reads, so a color added to one is a new input. */
    @Test func anAssetInAnXcodeRootIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let catalog = project.root.appendingPathComponent("Resources/Assets.xcassets")
        let moved = try Self.moved(in: project, projectKind: .xcodeGen) {
            try Project.write(["Accent.colorset/Contents.json": "{\"colors\":[]}\n"], under: catalog)
        }
        #expect(moved.holds(catalog))
        let icon = catalog.appendingPathComponent("AppIcon.appiconset/Contents.json")
        #expect(
            try Self.moved(in: project, projectKind: .xcodeGen) { try Self.rewrite(icon, "{\"images\":[]}\n") }.holds(
                icon
            )
        )
    }

    /*
     An Xcode root's build reads pins that may live only in cohere-swift's scratch (cache's review): a spec's bundle is
     generated afresh, so its build starts from the copy the last build kept, and a committed bundle under `--no-fix`
     builds through the scratch's workspace. The pins named are the ones the build starts from in each case, and a
     pin changed there moves the record.
     */
    @Test func anXcodeRootNamesThePinsItsBuildRead() throws {
        try XcodeTypesPhaseTests.withFolder { folder in
            let app = [XcodeTypesPhaseTests.target("App", "application", sdkRoot: "iphoneos")]
            let generated = XcodeTypesPhaseTests.phase(app, in: folder)
            #expect(RunInputs.pinsRead(by: generated) == [generated.keptResolved])
            try XcodeTypesPhaseTests.write("{\"pins\":[\"kept\"]}", to: generated.keptResolved)
            generated.restoreResolved()
            #expect(
                try Data(contentsOf: generated.resolvedInBuild) == Data(contentsOf: generated.keptResolved),
                "the generated bundle's build did not start from the kept pins, so naming them proves nothing",
            )
            /* A root of its own: the fixture's scratch is not hidden as cohere-swift's is, and a walk of it would name the pins whatever `pins` says. */
            let project = folder.appendingPathComponent("project", isDirectory: true)
            try FileManager.default.createDirectory(at: project, withIntermediateDirectories: true)
            let record = RunInputs.record(
                package: PackageModel(name: "Fixture", root: project, toolsVersion: "", targets: []),
                fileSet: FileSet(filesInPackage: [], owned: [], excluded: [], note: ""),
                pins: RunInputs.pinsRead(by: generated),
                boundary: folder,
                settingsFiles: [],
                toolchainExecutable: nil,
                environment: [:],
            )
            let before = Self.signatures(of: record)
            Thread.sleep(forTimeInterval: 0.01)
            try XcodeTypesPhaseTests.write("{\"pins\":[\"moved\"]}", to: generated.keptResolved)
            let after = Self.signatures(of: record)
            #expect(Moved(paths: before.keys.filter { before[$0] != after[$0] }).holds(generated.keptResolved))

            let throughWorkspace = XcodeTypesPhaseTests.phase(
                app,
                in: folder,
                resolutionAllowed: false,
                kind: .xcodeProject,
            )
            #expect(RunInputs.pinsRead(by: throughWorkspace) == [throughWorkspace.resolvedInBuild])
            #expect(
                throughWorkspace.resolvedInBuild != throughWorkspace.resolvedInBundle,
                "the build reads the workspace's",
            )
            let inPlace = XcodeTypesPhaseTests.phase(app, in: folder, kind: .xcodeProject)
            #expect(RunInputs.pinsRead(by: inPlace) == [inPlace.resolvedInBundle])

            /* Pins the repository commits replace whatever the build holds, so they are the ones named. */
            try XcodeTypesPhaseTests.write("{}", to: throughWorkspace.resolvedInBundle)
            let committed = try #require(throughWorkspace.committedResolved)
            #expect(RunInputs.pinsRead(by: throughWorkspace) == [committed])
            throughWorkspace.restoreResolved()
            #expect(try Data(contentsOf: throughWorkspace.resolvedInBuild) == Data(contentsOf: committed))
        }
    }

    /*
     A toolchain is named by its files, so a new one in the same place moves them: the compiler beside the `swift` xcrun
     names, the toolchain's own description, the Xcode around it, an SDK, and the `swift` that `PATH` finds.
     */
    @Test func aNewToolchainIsNoticed() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        let changed = [
            project.toolchainExecutable.deletingLastPathComponent().appendingPathComponent("swift-frontend"),
            project.developer.appendingPathComponent("Toolchains/XcodeDefault.xctoolchain/ToolchainInfo.plist"),
            project.developer.deletingLastPathComponent().appendingPathComponent("version.plist"),
            project.developer.appendingPathComponent(
                "Platforms/MacOSX.platform/Developer/SDKs/MacOSX.sdk/SDKSettings.json"
            ),
            project.pathDirectory.appendingPathComponent("swift"),
        ]
        for file in changed {
            #expect(
                try Self.moved(in: project) { try Self.rewrite(file, "a new toolchain's \(file.lastPathComponent)\n") }
                    .holds(file),
                "rewriting \(file.path) moved no input",
            )
        }
    }

    /*
     What a walk must not name: a git directory, which moves with every git command (only its `info/exclude`, config and
     index are named, as files the ignore rules read), cohere's own cache, which the run writes after its record is
     taken, and Finder's notes.
     */
    @Test func theWalkLeavesOutWhatMovesOnItsOwn() throws {
        let project = try Project()
        defer { TemporaryFolder.remove(project.base) }
        try Project.write([".git/HEAD": "ref: refs/heads/main\n", ".git/index": "index"], under: project.repository)
        try Project.write([".cache/cohere/swift/build-inputs.json": "{}\n", ".DS_Store": "x"], under: project.root)
        let record = try project.record()
        let gitDirectory = RunInputs.path(project.repository.appendingPathComponent(".git")) + "/"
        let cache = RunInputs.path(project.root.appendingPathComponent(".cache/cohere"))
        for path in record.files + record.directories + record.absent {
            #expect(!path.hasPrefix(cache), "the record named \(path), in the cache the run writes")
            #expect(!path.hasSuffix("/.DS_Store"), "the record named \(path)")
            if path.hasPrefix(gitDirectory) {
                #expect(
                    ["info/exclude", "config", "index"].contains(String(path.dropFirst(gitDirectory.count))),
                    "the record named \(path), in the git directory",
                )
            }
        }
        #expect(Moved(paths: record.absent).holds(project.root.appendingPathComponent(".swift-format")))
        #expect(Moved(paths: record.absent).holds(project.repository.appendingPathComponent(".swift-format")))
    }

    /* A run of the whole pipeline ends on its inputs record, then its summary, and the record names what it checked. */
    @Test func aCheckRunNamesItsInputsJustBeforeItsSummary() async throws {
        let run = try await PipelineControlTests.run(source: PipelineControlTests.cleanSource)
        let kinds = run.records.compactMap { $0["kind"] as? String }
        #expect(Array(kinds.suffix(2)) == ["inputs", "summary"])
        let files = try #require(run.of("inputs").first?["files"] as? [String])
        #expect(files.contains { $0.hasSuffix("/Sources/Control/Control.swift") })
        #expect(files.contains { $0.hasSuffix("/Package.swift") })
    }

    /*
     A run at an Xcode root whose package state cannot be read writes no inputs record, since a package that build linked
     would go unnamed and an edit to it would replay the verdict; the driver records nothing without one. With the state
     readable the same run writes it. Red with the unreadable state read as no packages: the record is written.
     */
    @Test func anXcodeRunThatCannotSayWhatItReadWritesNoInputs() async throws {
        let folder = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-package-state-\(UUID().uuidString)",
            isDirectory: true,
        )
        .resolvingSymlinksInPath()
        defer { TemporaryFolder.remove(folder) }
        try Project.write(
            [
                "Plain.xcodeproj/project.pbxproj": XcodeProjectFileTests.plainProject,
                "Sources/App/Main.swift": "", "Sources/App/Nested/Model.swift": "",
            ],
            under: folder,
        )
        let state = Pipeline.scratchPath(for: folder).appendingPathComponent("xcode-packages/workspace-state.json")
        for (text, written) in [(#"{"object":{"dependencies":[]},"version":7}"#, 1), ("{}", 0)] {
            try XcodeTypesPhaseTests.write(text, to: state)
            let run = try await XcodeProjectPipelineTests.run(root: folder, arguments: ["--no-fix", "--format-only"])
            #expect(run.of("inputs").count == written, "\(text)")
            #expect(run.of("summary").count == 1)
        }
    }

    /*
     A run handed settings names the source and every candidate, and never the JSON the driver handed them over in,
     which it may write again with the same settings. All three sit outside the package, where no walk names them.
     Red under: a record that names the JSON in the source's place.
     */
    @Test func aRunNamesItsSettingsSourceAndCandidatesAndNeverTheJson() async throws {
        let folder = TemporaryFolder.base.appendingPathComponent(
            "cohere-swift-handed-\(UUID().uuidString)",
            isDirectory: true,
        )
        .resolvingSymlinksInPath()
        defer { TemporaryFolder.remove(folder) }
        let candidates = Self.candidates(beside: folder)
        let source = candidates[0]
        let json = folder.appendingPathComponent("Settings.json")
        try Project.write(
            ["Cohere.ts": "export default { swift: { rules: {} } }\n", "Settings.json": #"{"swift":{"rules":{}}}"#],
            under: folder,
        )
        let run = try await PipelineControlTests.run(
            source: PipelineControlTests.cleanSource,
            arguments: ["--lint", "--settings-source", source.path, "--settings-json", json.path]
                + candidates.flatMap { ["--settings-candidate", $0.path] },
        )
        let inputs = try #require(run.of("inputs").first)
        let files = Moved(paths: inputs["files"] as? [String] ?? [])
        let absent = Moved(paths: inputs["absent"] as? [String] ?? [])
        let directories = Moved(paths: inputs["directories"] as? [String] ?? [])
        #expect(files.holds(source), "the source is not named: \(files.paths)")
        #expect(absent.holds(candidates[1]), "the other candidate is not named absent: \(absent.paths)")
        #expect(!files.holds(json) && !absent.holds(json) && !directories.holds(json), "the JSON was named")
    }
}

import Foundation

/*
 Which of the package's Swift files this run treats as ours, and why each of the others is not.

 A file is ours when a target of the package, or of a local package inside it that is not vendored,
 compiles it, and git does not ignore it. A generated file is ours too: Kirk's convention (2026-10-03,
 shared with TypeScript) names it `*.generated.swift` and gives it every rule and the formatter, exempting
 it only from file-length, by that name. What git ignores is read from the ignore files and the index themselves
 (`IgnoreRules`, `GitIndex`), with no git process: a tracked file is never ignored, and an untracked file that is
 not ignored is ours too. A new file someone is still writing is exactly the one a gate must see, and TypeScript's
 program already includes it, because a tsconfig reads the disk rather than the index.

 Every file a target compiles and this run does not check is listed with a reason, so the coverage line
 can say what was left out rather than letting a smaller number pass for a complete one.
 */
public struct FileSet: Equatable, Sendable {
    /* A file this run checks, with the target that compiles it. */
    public struct OwnedFile: Equatable, Sendable {
        public var url: URL
        public var targetName: String
        public var targetKind: String
        /* The root of the package whose target compiles it. */
        public var packageRoot: URL?
        /*
         The platform a standalone script is checked for, nil for a file a target compiles. A script's target is its own,
         named for the module `swift <file>` compiles it into (`StandaloneScript`).
         */
        var scriptPlatform: StandaloneScript.Platform?

        public init(url: URL, targetName: String, targetKind: String, packageRoot: URL? = nil) {
            self.packageRoot = packageRoot
            self.url = url
            self.targetName = targetName
            self.targetKind = targetKind
        }
    }

    public var filesInPackage: [URL]
    public var owned: [OwnedFile]
    public var excluded: [ProjectRecord.ExcludedFile]
    /*
     Empty inside a git repository whose index was read. Outside one, why every target source was treated as ours;
     inside one whose index was not, why, and that a tracked file an ignore pattern matches was taken as ignored.
     */
    public var note: String
    /*
     What deciding the set read beyond the targets' files, for the run's inputs record (`RunInputs`): every ignore file
     and git config file consulted, there or not, and every directory the walk for files no target compiles listed.
     Outside a git repository that walk reads the package's own ignore files, so these are its.
     */
    public var ignoreFilesConsulted: [String] = []
    public var directoriesListed: [String] = []
    /*
     The git index the set was decided with, read whole, and the directory of the repository its answers were asked
     for, which the inputs record names under `trackedIgnored` (`IgnoreRules.trackedIgnored`). Nil outside a
     repository, and when the index was not read whole, which then stays keyed on its bytes.
     */
    var trackedIgnored: InputsRecord.TrackedIgnored?
    /*
     Every Swift file no target compiles that the walk read to tell whether it is a script, a file of declarations among
     them, since an edit that gives one top-level code makes it a script the next run checks.
     */
    public var filesRead: [String] = []

    /*
     The files of targets the platform this run checks for never builds (`TargetReach`), each excluded with that reason:
     neither checked nor linted, since no build here compiles them. The types phase holds the reading to what the build
     server lists (`TypesPhase.filesNotBuilt`), and the unused report reads their names, since they may use what a file
     of ours declares.
     */
    var filesNotBuilt: [OwnedFile] = []

    /* The files of ours a target other than a plugin compiles, which the package's or the Xcode project's types phase checks. */
    public var targetFiles: [OwnedFile] {
        owned.filter { $0.scriptPlatform == nil && $0.targetKind != PluginTypesPhase.targetKind }
    }

    /* The package's plugins' files, each plugin checked as SwiftPM compiles it (`PluginTypesPhase`). */
    var plugins: [OwnedFile] { owned.filter { $0.targetKind == PluginTypesPhase.targetKind } }

    /* The standalone scripts of ours, each checked alone (`ScriptTypesPhase`). */
    public var scripts: [OwnedFile] { owned.filter { $0.scriptPlatform != nil } }

    public init(filesInPackage: [URL], owned: [OwnedFile], excluded: [ProjectRecord.ExcludedFile], note: String) {
        self.filesInPackage = filesInPackage
        self.owned = owned
        self.excluded = excluded
        self.note = note
    }

    /*
     `ignored` are the Swift files the root's `ignorePatterns` match, as the driver hands a scripts-only root them
     (`ProjectYield`), each absolute with symbolic links resolved. The walk leaves them out before it reads any.
     */
    public static func build(package: PackageModel, ignored: Set<String> = []) throws -> FileSet {
        /* Nil outside a git repository, which is an answer ("there are no ignore rules to apply") rather than an empty set. */
        let ignoreRules = IgnoreRules.Repository.containing(package.root).map { IgnoreRules(repository: $0) }
        var filesInPackage: [URL] = []
        var owned: [OwnedFile] = []
        var excluded: [ProjectRecord.ExcludedFile] = []
        var filesNotBuilt: [OwnedFile] = []
        var seen = Set<String>()
        let reach = TargetReach(package: package)

        for member in package.allPackages {
            let vendored = member.root != package.root && package.isVendored(member)
            for target in member.targets {
                let kind = Self.isApplication(target) ? "application" : target.kind
                for source in target.sources where seen.insert(source.path).inserted {
                    filesInPackage.append(source)
                    if vendored {
                        excluded.append(.init(file: source.path, reason: "vendored under Vendor/"))
                        continue
                    }
                    /* Resolved, as the repository root is: a root reached through a symlink (`/tmp` is `/private/tmp`) would otherwise sit outside the repository and exclude everything. */
                    if let ignoreRules,
                        case .excluded(let line) = ignoreRules.listing(of: source.resolvingSymlinksInPath().path)
                    {
                        excluded.append(
                            .init(
                                file: source.path,
                                reason: "ignored by git",
                                source: line.map {
                                    ignoreRules.describe($0, relativeTo: package.root.resolvingSymlinksInPath().path)
                                },
                            )
                        )
                        continue
                    }
                    let file = OwnedFile(
                        url: source,
                        targetName: target.name,
                        targetKind: kind,
                        packageRoot: member.root,
                    )
                    if let reason = reach.reasonNotBuilt(target: target.name, of: member) {
                        excluded.append(.init(file: source.path, reason: reason))
                        filesNotBuilt.append(file)
                        continue
                    }
                    owned.append(file)
                }
            }
        }

        /*
         Swift files git would list under the package that no target compiles: standalone scripts, the manifests, an
         app built by an Xcode project, a separate package beside this one. Measured on Presence: 20 such files,
         holding 56 force unwraps the target files do not. A script whose nearest project is this run's is ours,
         checked alone (`StandaloneScript`, #13nbb1s). Every other is named, so a clean verdict over the targets cannot
         read as a clean verdict over the directory, and a file below a project of its own is left to that project's run.

         Outside a git repository, a `git archive` copy say, the walk reads the package's own ignore files as git would
         were the package's root a repository's, which is what keeps its build output and dependencies out: before
         this, no walk ran there, and a copy of ahraos-presence checked neither Glyph script nor named it, 1,342 files
         where its checkout checks 1,343 (the presence Circle, 2026-11-07). A file a target compiles is still ours there,
         ignored or not, as the note says.

         A file the root's `ignorePatterns` match, which the walk's ignore files know nothing of, is left out before it
         is read, so it is neither checked nor named, as discovery never counts it (#75p367n).

         A folder the walk could not list may hold any of these, so it is named itself.
         */
        let walkRules =
            ignoreRules
            ?? IgnoreRules(
                repository: IgnoreRules.Repository(root: package.root.resolvingSymlinksInPath(), commonDirectory: nil)
            )
        var filesRead: [String] = []
        do {
            let resolvedRoot = package.root.resolvingSymlinksInPath().path
            let rootPath = resolvedRoot + "/"
            let compiled = Set(filesInPackage.map { $0.resolvingSymlinksInPath().path })
            /* A scripts-only root walks what discovery walks, which never enters these by name (`neverDescended` in command/cohere). */
            let scriptsOnly = package.projectKind == .scripts
            let walk = walkRules.visibleFiles(
                under: resolvedRoot,
                skipping: Self.buildScratches(of: package),
                skippingWhere: { directory in
                    Self.isCohereCache(directory)
                        || (scriptsOnly
                            && Self.neverEnteredAtScriptsRoot.contains((directory as NSString).lastPathComponent))
                },
            )
            let visible = Set(walk.files)
            let coveredRoots = Dictionary(
                package.allPackages.filter { member in
                    member.root == package.root
                        || (PackageModel.isInside(member.root, package.root) && !package.isVendored(member))
                }
                .map { ($0.root.resolvingSymlinksInPath().path, $0.root) },
                uniquingKeysWith: { first, _ in first },
            )
            var projectDirectories: [String: Bool] = [:]
            for folder in walk.unlisted.sorted(by: { $0.path < $1.path }) {
                /* At a scripts-only root a folder below a project is that project's, as a file there is. */
                if scriptsOnly, folder.path != resolvedRoot,
                    Self.coveringRoot(
                        of: folder.path,
                        resolvedRoot: resolvedRoot,
                        coveredRoots: coveredRoots,
                        projectDirectories: &projectDirectories,
                    ) == nil
                {
                    continue
                }
                let underVendor = folder.path.dropFirst(rootPath.count).split(separator: "/").contains("Vendor")
                excluded.append(
                    .init(
                        file: folder.path,
                        reason: underVendor ? "vendored under Vendor/" : Self.unlistedReason(folder.error),
                    )
                )
            }
            var scriptModules = Set<String>()
            for path in visible.sorted()
            where path.hasPrefix(rootPath) && path.hasSuffix(".swift") && !compiled.contains(path)
                && !ignored.contains(path)
            {
                let packageRoot = Self.coveringRoot(
                    of: path,
                    resolvedRoot: resolvedRoot,
                    coveredRoots: coveredRoots,
                    projectDirectories: &projectDirectories,
                )
                /*
                 At a scripts-only root a file below a project is that project's, by the rule discovery claims by, and that
                 project runs on its own or is covered by one that does, so it is not this run's to name.
                 */
                if scriptsOnly && packageRoot == nil {
                    continue
                }
                let underVendor = path.dropFirst(rootPath.count).split(separator: "/").dropLast().contains("Vendor")
                if underVendor || path.hasSuffix("/Package.swift") {
                    excluded.append(
                        .init(file: path, reason: underVendor ? "vendored under Vendor/" : "a package manifest")
                    )
                    continue
                }
                let url = URL(fileURLWithPath: path)
                guard let packageRoot else {
                    excluded.append(.init(file: path, reason: Self.notCompiledReason))
                    continue
                }
                filesRead.append(path)
                guard let source = try? String(contentsOf: url, encoding: .utf8) else {
                    excluded.append(.init(file: path, reason: Self.unreadableReason))
                    continue
                }
                switch StandaloneScript.read(source: source) {
                    case .declarationsOnly:
                        excluded.append(.init(file: path, reason: Self.declarationsOnlyReason))
                    case .platformsDisagree(let words):
                        excluded.append(.init(file: path, reason: Self.platformsDisagreeReason(words)))
                    case .script(let platform):
                        /* Two scripts of one name would share a module's records and index units, so a later one takes a number. */
                        let base = StandaloneScript.moduleName(of: url)
                        var module = base
                        var suffix = 2
                        while !scriptModules.insert(module).inserted {
                            module = "\(base)_\(suffix)"
                            suffix += 1
                        }
                        var script = OwnedFile(
                            url: url,
                            targetName: module,
                            targetKind: StandaloneScript.targetKind,
                            packageRoot: packageRoot,
                        )
                        script.scriptPlatform = platform
                        owned.append(script)
                }
            }
        }

        let note: String
        if let ignoreRules {
            note =
                ignoreRules.indexFallbackReason.map {
                    "git's index was not read, since \($0), "
                        + "so a tracked file an ignore pattern matches was taken as ignored by git"
                } ?? ""
        }
        else {
            note =
                "not a git repository, so every file a target compiles was treated as ours, and the Swift files no target compiles were found by the package's own ignore files"
        }
        var fileSet = FileSet(filesInPackage: filesInPackage, owned: owned, excluded: excluded, note: note)
        fileSet.ignoreFilesConsulted = walkRules.filesConsulted.sorted()
        fileSet.directoriesListed = walkRules.directoriesListed
        fileSet.trackedIgnored = walkRules.trackedIgnored.map {
            InputsRecord.TrackedIgnored(index: $0.index, root: walkRules.repository.root.path, scope: $0.scope)
        }
        fileSet.filesRead = filesRead
        fileSet.filesNotBuilt = filesNotBuilt
        return fileSet
    }

    /*
     Why a file no target compiles is not checked, in the words the project record gives. The driver expects none
     of them (`ExpectedExclusionReasons` in command/cohere), so each is the run's gap but the first, which only a file
     below a project of its own is given, and that project's run accounts for it.
     */
    static let notCompiledReason = "no target of this package compiles it"

    /* The directories discovery never enters, whatever any ignore file says, which a scripts-only root's walk skips too. */
    static let neverEnteredAtScriptsRoot: Set<String> = ["node_modules", ".build", ".cache", ".git", "testdata"]
    static let unreadableReason =
        "no target of this package compiles it, and it could not be read as UTF-8 to tell whether it is a script"
    static let declarationsOnlyReason =
        "no target of this package compiles it, and it holds only declarations, so it is no script to check alone"

    static func unlistedReason(_ error: String) -> String {
        "a folder that could not be listed, so whether it holds Swift files nothing checked is not known: \(error)"
    }

    static func platformsDisagreeReason(_ words: String) -> String {
        "a script whose imports do not settle its platform: \(words), so neither SDK was guessed at"
    }

    /*
     The root of the package whose directory is the nearest project above the file at `path`, when that is this run's
     root or a local package inside it the run covers; nil when a project of its own is nearer, whose run checks the
     file. A project is what a run would check at a directory (`XcodeProject.rootProject`): a Package.swift, a
     project.yml or one .xcodeproj, and a directory a run would refuse counts too, since its files are not this run's
     either. Each directory is asked once, in `projectDirectories`.
     */
    static func coveringRoot(
        of path: String,
        resolvedRoot: String,
        coveredRoots: [String: URL],
        projectDirectories: inout [String: Bool],
    ) -> URL? {
        var directory = (path as NSString).deletingLastPathComponent
        while directory == resolvedRoot || directory.hasPrefix(resolvedRoot + "/") {
            if let covered = coveredRoots[directory] {
                return covered
            }
            let isProject =
                projectDirectories[directory]
                ?? {
                    do {
                        return try XcodeProject.rootProject(at: URL(fileURLWithPath: directory, isDirectory: true))
                            != nil
                    }
                    catch {
                        return true
                    }
                }()
            projectDirectories[directory] = isProject
            if isProject {
                return nil
            }
            directory = (directory as NSString).deletingLastPathComponent
        }
        return nil
    }

    /*
     The build scratches under each package's root that the walk for files no target compiles never enters, as
     absolute paths with symlinks resolved, the way the walk spells them. Each is told by structure, never by a
     directory's name:

     - the package's own cache directory, `.cache/cohere` (`CacheDirectory.own(root:)`), which holds cohere-swift's
       scratch, `Pipeline.scratchPath(for:)`, beside the driver's table, for a run handed no folder: a person's run
       inside the package, and a run at a repository's root, whose folder is the root's own. A project below a run's
       root keeps its cache in the root's folder, outside its walk (#f2dnhaz); a nested project's own `.cache/cohere`,
       written by a run inside it or left from before, is skipped by `isCohereCache`. A repository whose `.gitignore`
       does not list `.cache` otherwise had every run after
       the first build name the build's generated sources as Swift files nothing checked (ahraos-macos, 2026-11-06:
       six under `DerivedSources`) and walk some 9,800 entries of the scratch for them. The whole directory rather than
       the scratch alone, since the walk's listings are inputs of the run (`RunInputs`), and the table the driver
       writes there after every run would make the next one miss;
     - SwiftPM's own default scratch, the root's `.build`, only when it holds what SwiftPM writes into every scratch:
       the cache directory tag (`CACHEDIR.TAG`, with the signature the tag's specification fixes), or its record of the
       packages it resolved (`isSwiftPackageScratch`), since SwiftPM 6.3 writes no tag (#esapaab). So a `.build` that
       SwiftPM did not make is walked as before.
     */
    static func buildScratches(of package: PackageModel) -> Set<String> {
        var scratches: Set<String> = []
        for member in package.allPackages {
            let root = member.root.resolvingSymlinksInPath()
            scratches.insert(CacheDirectory.own(root: root).standardizedFileURL.path)
            let swiftPackageScratch = root.appendingPathComponent(".build", isDirectory: true)
            if Self.isTaggedCache(swiftPackageScratch) || Self.isSwiftPackageScratch(swiftPackageScratch) {
                scratches.insert(swiftPackageScratch.standardizedFileURL.path)
            }
        }
        return scratches
    }

    /*
     Whether `directory` is cohere's cache directory for another project below the root: a `.cache/cohere` beside a
     project definition cohere checks. A run from the root keeps that project's cache in the root's folder
     (#f2dnhaz), but a person's run inside the project still writes its own there, as did every run before, with
     cohere-swift's scratch in it. It is never source, so a walk that listed it would name a build's generated sources
     as files nothing checked and hold a listing every one of that project's runs moves (ahraos-macos's
     `tools/scroll-probe`).
     */
    static func isCohereCache(_ directory: String) -> Bool {
        guard directory.hasSuffix("/.cache/cohere") else { return false }
        let project = URL(fileURLWithPath: directory).deletingLastPathComponent().deletingLastPathComponent()
        return ["Package.swift", "tsconfig.json", "go.mod", "go.work", "project.yml"].contains {
            FileManager.default.fileExists(atPath: project.appendingPathComponent($0).path)
        }
    }

    /* The first line every cache directory tag begins with, from its specification (bford.info/cachedir). */
    static let cacheDirectoryTagSignature = "Signature: 8a477f597d28d172789f06886806bc55"

    /* Whether a directory holds a cache directory tag: a `CACHEDIR.TAG` that begins with the signature. */
    static func isTaggedCache(_ directory: URL) -> Bool {
        guard let contents = FileManager.default.contents(atPath: directory.appendingPathComponent("CACHEDIR.TAG").path)
        else {
            return false
        }
        return contents.starts(with: Data(cacheDirectoryTagSignature.utf8))
    }

    /*
     Whether SwiftPM keeps a package's state in this directory: a `workspace-state.json` that holds a version and the
     dependencies and artifacts it resolved, empty lists for a package with none, as it writes on every resolve or build.
     */
    static func isSwiftPackageScratch(_ directory: URL) -> Bool {
        struct State: Decodable {
            struct Resolved: Decodable {
                struct Entry: Decodable {}

                var artifacts: [Entry]
                var dependencies: [Entry]
            }

            var version: Int
            var object: Resolved
        }
        guard
            let contents = FileManager.default.contents(
                atPath: directory.appendingPathComponent("workspace-state.json").path
            )
        else { return false }
        return (try? JSONDecoder().decode(State.self, from: contents)) != nil
    }

    /*
     Whether an executable target is an app rather than a command-line tool. SwiftPM spells both
     `executableTarget`, and the rules that care (print, where stdout means something) need to know which.
     An app is a target whose entry runs one (`ApplicationEntry`), not one that imports a UI framework. Decided per
     target, not per file: an app's model files import only Foundation and are still app code, and a per-file test
     would call their prints tool output.
     */
    static func isApplication(_ target: PackageModel.Target) -> Bool {
        guard target.kind == "executable" else { return false }
        return ApplicationEntry.runsApplication(target.sources)
    }
}

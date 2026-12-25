import Foundation

/*
 What a check run's verdict was read from, as the inputs record names it (#nkk91tv), so the driver can replay
 an unchanged project's verdict without starting cohere-swift. A path left out is a replay that goes stale without a
 word, which is the one failure cohere exists to end, and a path too many only costs a replay. So every doubt here
 is settled by naming the path.

 What is named, and why each is enough:

 - every file and every directory under each root a build reads (`BuildInputRoots`: each target's folder, resource
   and header search path, each package's manifests and `Packages/`, or a package's whole folder when its description
   cannot bound what its build reads, and at an Xcode root its whole folder and the packages its project links),
   walked as `BuildInputSnapshot` walks them to decide a build is unchanged: a directory whose name starts with `.` is
   not entered, so neither `.git`, `.build` nor cohere's own `.cache` is, and everything else is, git-ignored or not,
   since a target compiles a file in its directory whatever git says. A folder no build reads is not named: a
   git-ignored folder the running app rewrites kept every run from replaying (#5ssmnpm). Each directory's listing is
   what makes a new file, a deleted one or a renamed one a miss. Hidden files in a walked directory are named too,
   `.gitignore` and `.swift-format` among them; only `.DS_Store` is left out, which Finder rewrites as it browses and
   nothing a run does reads;
 - every source of every target, vendored packages' too, and the directory holding each, which catches a target
   whose directory is a link the walk does not follow, or that sits outside every root;
 - each package's `Package.swift` and `Package.resolved`, there or absent. A remote dependency's checkout lives in
   cohere-swift's scratch and is pinned by the resolved file, so the file stands for it;
 - every directory the file set's walk listed (`FileSet.directoriesListed`), hidden ones it entered among them, and
   every ignore file, the repository's git config and the git index it consulted, there or absent, since a line in
   any of them, or a file added to the index, moves files in or out of the run. A `.git` in each directory from a
   package up to its repository is named absent, since one appearing moves the repository's boundary, and a `.git`
   file a worktree points through is named as a file;
 - the index again, under `trackedIgnored`, when the file set read it whole (#jem2gsa). What the walk asked of it is
   narrow, which of the paths the ignore rules exclude are tracked, and git rewrites it on every `git status`, so the
   driver keys it on `gitignore.TrackedIgnoredDigest` rather than on its bytes, over the scope the file set
   asked: the nearest directory holding the walk's start and every target source, `""` when they lie in different
   subtrees of the repository. A scope too wide only costs a miss, one too narrow is a stale replay, so it is never
   narrower than what was asked. The file set reads the rules the digest reads, the repository's alone and case
   sensitively (#jgk8ppa), a worktree's shared `info/exclude` among them;
 - every Swift file no target compiles that the walk read to tell whether it is a script (`FileSet.filesRead`), a file
   of declarations among them, since an edit can make it one. At a scripts-only root, where no root is walked, these,
   the scripts and the walk's listings are the whole of what decides which files it checks and what it finds there;
 - a `.swift-format` in each directory from each file of ours up to the repository, there or absent, since one
   appearing is a finding and skips formatting, and one deleted lets formatting run;
 - the settings files the driver names (`CommandOptions.settingsFilesNamed`), there or absent: the one it read the
   settings from (`--settings-source`) and each name the root's settings file may have (`--settings-candidate`), since
   an edit to the one, or another appearing, changes what the driver hands over. Never the JSON it hands them over in
   (`--settings-json`), which it may write again with the same settings, so its time moving would stop a replay that
   nothing real moved;
 - the toolchain: the `swift` that `/usr/bin/env` runs (the first on `PATH`), the `swift` xcrun names with the
   compiler and package tools beside it, the toolchain's `ToolchainInfo.plist`, the Xcode around it by its
   `version.plist`, and each SDK's `SDKSettings.json`, so a new Xcode, toolchain or SDK is a miss. Which toolchain
   xcrun picks is the driver's to key (its environment and `xcode-select`), since a replay never asks xcrun;
 - `xcrun` and `xcodebuild` as `PATH` finds them, and `xcodegen` at a spec's root, which generates the project.

 cohere-swift's own identity is not here: the driver names the binary it ran and keys how it chose it.
 */
struct RunInputs {
    private(set) var files: Set<String> = []
    private(set) var directories: Set<String> = []
    private(set) var absent: Set<String> = []

    /*
     The record for a run over `package`, whose file set is `fileSet`. What each package's build reads is walked
     (`BuildInputRoots`), and `linkedPackageRoots` whole, the packages an Xcode root's project links;
     `pins` are the package pins an Xcode root's build read (`pinsRead(by:)`), named there or absent wherever they live;
     `boundary` is the top of the repository holding the root, or the root outside one; `settingsFiles` are the settings
     files the driver read or looked for; `toolchainExecutable` is the `swift` xcrun names, or nil when it could not be
     asked.
     */
    static func record(
        package: PackageModel,
        fileSet: FileSet,
        linkedPackageRoots: [URL] = [],
        pins: [URL] = [],
        boundary: URL,
        settingsFiles: [URL],
        toolchainExecutable: String?,
        environment: [String: String] = ProcessInfo.processInfo.environment,
    ) -> InputsRecord {
        var inputs = RunInputs()
        /*
         A scripts-only root has no build to walk the inputs of: each script is checked alone, from its own bytes, which
         `owned` names, and the file set's listings name every directory whose contents decide which files are scripts.
         Walked whole, the root of a repository that also holds TypeScript would name every file under it,
         `node_modules` included.
         */
        let walkedRoots =
            package.projectKind == .scripts
            ? [] : BuildInputRoots(package: package).roots + linkedPackageRoots
        for root in walkedRoots {
            /* A manifest is a root named alone; a folder, or nothing there, is walked, which names it absent. */
            if FileManager.default.fileExists(atPath: Self.path(root)) && !Self.isDirectory(root) {
                inputs.fileOrAbsent(root)
                continue
            }
            /* A root that is a link, a resource folder kept elsewhere, is walked where it points, and the link named as a file. */
            if (try? root.resourceValues(forKeys: [.isSymbolicLinkKey]))?.isSymbolicLink == true {
                inputs.fileOrAbsent(root)
                inputs.walk(Self.path(root.resolvingSymlinksInPath()))
                continue
            }
            inputs.walk(Self.path(root))
        }
        for directory in fileSet.directoriesListed {
            inputs.directories.insert(Self.path(URL(fileURLWithPath: directory)))
        }
        for member in package.allPackages {
            inputs.fileOrAbsent(member.root.appendingPathComponent("Package.swift"))
            inputs.fileOrAbsent(member.root.appendingPathComponent("Package.resolved"))
            for source in member.targets.flatMap(\.sources) {
                inputs.fileOrAbsent(source)
                inputs.listing(source.deletingLastPathComponent())
            }
            inputs.repositoryMarkers(above: member.root)
        }
        for pinned in pins {
            inputs.fileOrAbsent(pinned)
        }
        for owned in fileSet.owned {
            inputs.fileOrAbsent(owned.url)
            inputs.listing(owned.url.deletingLastPathComponent())
        }
        /* At a scripts-only root, which walks no root, these are what say which files are its scripts. */
        for read in fileSet.filesRead {
            inputs.fileOrAbsent(URL(fileURLWithPath: read))
        }
        for consulted in fileSet.ignoreFilesConsulted {
            inputs.fileOrAbsent(URL(fileURLWithPath: consulted))
        }
        /* Named only beside the index's own name among the files: the driver keys an input it records. */
        var trackedIgnored: [InputsRecord.TrackedIgnored] = []
        if let named = fileSet.trackedIgnored {
            let index = Self.path(URL(fileURLWithPath: named.index))
            if inputs.files.contains(index) {
                trackedIgnored.append(
                    InputsRecord.TrackedIgnored(
                        index: index,
                        root: Self.path(URL(fileURLWithPath: named.root)),
                        scope: named.scope,
                    )
                )
            }
        }
        inputs.formatConfigurations(above: fileSet.owned.map(\.url), boundary: boundary)
        for settingsFile in settingsFiles {
            inputs.fileOrAbsent(settingsFile)
        }
        if let toolchainExecutable {
            inputs.toolchain(executable: URL(fileURLWithPath: toolchainExecutable))
        }
        var tools = ["swift", "xcrun", "xcodebuild"]
        if package.projectKind == .xcodeGen {
            tools.append("xcodegen")
        }
        for tool in tools {
            if let found = Self.onPath(tool, environment: environment) {
                inputs.fileOrAbsent(found)
            }
        }
        return InputsRecord(
            files: inputs.files.sorted(),
            directories: inputs.directories.sorted(),
            absent: inputs.absent.sorted(),
            trackedIgnored: trackedIgnored.sorted(),
        )
    }

    /*
     The pins an Xcode root's build read, chosen as `XcodeTypesPhase.restoreResolved` chooses what the build starts
     from (#nkk91tv, cache's review). The pins the repository commits, when it does: they replace whatever the build
     holds. Otherwise a spec's: its bundle is generated afresh into the scratch every run, so the build starts from the
     copy the last build kept there (`keptResolved`), the one file that decides which versions it builds. Otherwise a
     committed bundle's: the bundle's own for a plain run, which the walk names too, and under `--no-fix` the scratch
     workspace's, which keeps what its last build resolved. A copy in the scratch moves only when a build resolves
     again, and then during that run, which is therefore never recorded, so naming it costs a miss only when the pins
     really moved.
     */
    static func pinsRead(by phase: XcodeTypesPhase) -> [URL] {
        if let committed = phase.committedResolved {
            return [committed]
        }
        switch phase.package.projectKind {
            case .xcodeGen:
                return [phase.keptResolved]
            case .xcodeProject:
                return [phase.resolvedInBuild]
            case .swiftPackage, .scripts:
                return []
        }
    }

    /* A path as the record spells it: absolute and standardized, symlinks left as they are, since the driver stats them as named. */
    static func path(_ url: URL) -> String {
        url.standardizedFileURL.path
    }

    /* Named as a file when something is there, a link whose target is there included, and as absent otherwise: a link to nothing reads as nothing, as the driver's stat reads it. */
    mutating func fileOrAbsent(_ url: URL) {
        let path = Self.path(url)
        if FileManager.default.fileExists(atPath: path) {
            files.insert(path)
        }
        else {
            absent.insert(path)
        }
    }

    /* A directory whose listing the run read, when it is one. */
    mutating func listing(_ url: URL) {
        if Self.isDirectory(url) {
            directories.insert(Self.path(url))
        }
    }

    /* Whether a directory is at `url`, through any links, as the driver's stat follows them. */
    static func isDirectory(_ url: URL) -> Bool {
        IgnoreRules.isDirectory(url.resolvingSymlinksInPath())
    }

    /* Every directory below `directory` that is not hidden, and every file in them. See the header for what is left out and why. */
    mutating func walk(_ directory: String) {
        guard Self.isDirectory(URL(fileURLWithPath: directory)) else {
            absent.insert(directory)
            return
        }
        guard directories.insert(directory).inserted else { return }
        let entries: [URL]
        do {
            entries = try FileManager.default.contentsOfDirectory(
                at: URL(fileURLWithPath: directory, isDirectory: true),
                includingPropertiesForKeys: [.isDirectoryKey, .isSymbolicLinkKey],
            )
        }
        catch {
            /* A directory that cannot be listed is still named above, by its own signature; nothing below it can be walked. */
            return
        }
        for entry in entries {
            let name = entry.lastPathComponent
            let values = try? entry.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
            if values?.isDirectory == true && values?.isSymbolicLink != true {
                if !name.hasPrefix(".") {
                    walk(directory + "/" + name)
                }
                continue
            }
            if name != ".DS_Store" {
                fileOrAbsent(URL(fileURLWithPath: directory + "/" + name))
            }
        }
    }

    /*
     A `.git` in each directory from `root` up to the repository holding it, absent, and that repository's `.git` when it
     is a file, a worktree's or a submodule's pointer, with the `commondir` its git directory names the shared one by.
     A `.git` directory is not named: its config and `info/exclude` are, among the files the ignore rules consulted, and
     the directory itself moves with every lock file git writes there. Outside any repository, every ancestor's `.git`
     is absent, since one appearing would make the file set read ignore rules it did not.
     */
    mutating func repositoryMarkers(above root: URL) {
        var candidate = root.resolvingSymlinksInPath().path
        while true {
            let marker = (candidate as NSString).appendingPathComponent(".git")
            if FileManager.default.fileExists(atPath: marker) {
                if !Self.isDirectory(URL(fileURLWithPath: marker)) {
                    files.insert(marker)
                    if let gitDirectory = IgnoreRules.Repository.linkedGitDirectory(URL(fileURLWithPath: marker)) {
                        fileOrAbsent(gitDirectory.appendingPathComponent("commondir"))
                    }
                }
                return
            }
            absent.insert(marker)
            let parent = (candidate as NSString).deletingLastPathComponent
            if parent == candidate || parent.isEmpty {
                return
            }
            candidate = parent
        }
    }

    /* A `.swift-format` in each directory from each file up to `boundary`, as `StandardSwiftFormat.leftoverConfigurationFiles` looks for one. */
    mutating func formatConfigurations(above files: [URL], boundary: URL) {
        let boundaryPath = boundary.resolvingSymlinksInPath().path
        var visited: Set<String> = []
        for file in files {
            var directory = file.resolvingSymlinksInPath().deletingLastPathComponent()
            while directory.path == boundaryPath || directory.path.hasPrefix(boundaryPath + "/"),
                visited.insert(directory.path).inserted
            {
                fileOrAbsent(directory.appendingPathComponent(".swift-format"))
                if directory.path == boundaryPath || directory.path == "/" {
                    break
                }
                directory.deleteLastPathComponent()
            }
        }
    }

    /*
     The toolchain around `executable`, the `swift` xcrun names (`<toolchain>/usr/bin/swift`): it and the tools beside it
     that a run starts, the toolchain's `ToolchainInfo.plist`, the `version.plist` of the Xcode holding it, and every
     SDK's `SDKSettings.json`, an Xcode's under `Platforms` and a Command Line Tools' under `SDKs`. Each is named only
     when it is there: a layout without one has nothing of it to change.
     */
    mutating func toolchain(executable: URL) {
        let resolved = executable.resolvingSymlinksInPath()
        let binaries = resolved.deletingLastPathComponent()
        for tool in [resolved.lastPathComponent, "swift-frontend", "swift-build", "swift-package"] {
            namedWhenThere(binaries.appendingPathComponent(tool))
        }
        let toolchainRoot = binaries.deletingLastPathComponent().deletingLastPathComponent()
        namedWhenThere(toolchainRoot.appendingPathComponent("ToolchainInfo.plist"))
        var sdkDirectories = [toolchainRoot.appendingPathComponent("SDKs")]
        let components = resolved.pathComponents
        if let developerIndex = components.lastIndex(of: "Developer") {
            let developer = URL(fileURLWithPath: NSString.path(withComponents: Array(components[...developerIndex])))
            namedWhenThere(developer.deletingLastPathComponent().appendingPathComponent("version.plist"))
            let platforms = developer.appendingPathComponent("Platforms")
            for platform in Self.entries(of: platforms) {
                sdkDirectories.append(platform.appendingPathComponent("Developer/SDKs"))
            }
        }
        for sdkDirectory in sdkDirectories {
            for sdk in Self.entries(of: sdkDirectory) {
                namedWhenThere(sdk.appendingPathComponent("SDKSettings.json").resolvingSymlinksInPath())
            }
        }
    }

    private mutating func namedWhenThere(_ url: URL) {
        if FileManager.default.fileExists(atPath: url.path) {
            files.insert(Self.path(url))
        }
    }

    private static func entries(of directory: URL) -> [URL] {
        (try? FileManager.default.contentsOfDirectory(at: directory, includingPropertiesForKeys: nil)) ?? []
    }

    /* The first executable named `tool` on `PATH`, as `/usr/bin/env` finds it, or nil. */
    static func onPath(_ tool: String, environment: [String: String]) -> URL? {
        for directory in (environment["PATH"] ?? "").split(separator: ":") where directory.hasPrefix("/") {
            let candidate = URL(fileURLWithPath: String(directory)).appendingPathComponent(tool)
            if FileManager.default.isExecutableFile(atPath: candidate.path) {
                return candidate
            }
        }
        return nil
    }

    /*
     The `swift` xcrun names, recovered from the libclang path the diagnostics reader resolved from it
     (`<toolchain>/usr/lib/libclang.dylib`), so a run that already asked xcrun does not ask again.
     */
    static func toolchainExecutable(libraryPath: String) -> String {
        URL(fileURLWithPath: libraryPath)
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("bin/swift")
            .path
    }
}

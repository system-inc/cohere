import Foundation

/*
 The compiler's own errors and warnings for every file an Xcode project's targets compile, read from what an
 xcodebuild build recorded, the way `TypesPhase` reads a SwiftPM build's.

 Each native target that owns a file of ours is built through the scheme Xcode makes for it, named for the
 target, for the generic device of the platform its `SDKROOT` names: `build`, or `build-for-testing` for a test
 bundle, whose files compile only for testing. Every write goes to cohere-swift's scratch, measured 2026-11-05 on
 copies of a large project: `-derivedDataPath` holds the build, its records and its index, and
 `-clonedSourcePackagesDirPath` the packages it fetched. Two other ways of asking wrote into
 `~/Library/Developer/Xcode/DerivedData` (`-list`, and `-target` with `SYMROOT` and `OBJROOT`), which is why the
 schemes are named rather than listed. The device platform, never the simulator: a generic simulator build adds
 x86_64, and a binary package with an arm64-only simulator slice (MediaPipe) then fails to link.

 A check writes nothing into the developer's tree but the empty folders xcodebuild makes in the packages it links
 (`foldersLeftInLinkedPackages`, #8f8vy1n), the one exception beside the build itself, which the types record
 names on every run that builds. See `removeFoldersMadeInLocalPackages`.

 A check runs no project code on the developer's machine. Signing is off (`CODE_SIGNING_ALLOWED=NO`), and
 `ENABLE_USER_SCRIPT_SANDBOXING=YES` holds every run-script phase to the inputs and outputs it declares. Inside a
 job's sandbox, where no sandbox of xcodebuild's own can start, its package manifests and the compiler's macro
 plugins run without one (`InstalledResolvedSet.xcodebuildSandboxOptions`, #k13mq0x), and its home is a folder in the
 scratch (`xcodebuildHome`), since the job's account may not write its own.

 Packages resolve into the scratch, `--no-fix` too (#s8p20fe), since a scratch that may hold no resolution
 yet would otherwise fail the read-only gate until someone ran a mutating check. xcodebuild keeps a project's
 pins in the workspace it builds, so where they land follows the bundle: a generated bundle is in the scratch
 already, and a committed one is built under `--no-fix` through a workspace in the scratch that names it
 (`workspace`), measured 2026-11-05 to leave the bundle byte-identical while the pins went to the workspace.
 A resolution the repository commits (`committedResolved`) is preferred to any, and under `--no-fix` the build
 is held to it as it stands (`-disableAutomaticPackageResolution`), which on a fresh scratch still clones the
 pinned revisions into `clonedPackages`. A resolve that fails is a finding at the project's definition.

 What the records say is judged by `CompilerRecords`, as for a package: a record older than its file vouches for
 nothing, and an owned file without a fresh record is named in `filesWithoutRecord`, which makes the run
 incomplete. A target this phase could not build (its `SDKROOT` names no platform it knows) is read from no
 record at all, so its files are named the same way and the words say why.
 */
struct XcodeTypesPhase {
    let package: PackageModel
    let project: XcodeProject.Loaded
    let files: [FileSet.OwnedFile]
    let scratchPath: URL
    let resolutionAllowed: Bool
    /* The toolchain `swift --version` named; an unknown one never reuses a build, as for a package. */
    let toolchain: String
    let runner: ProcessRunner
    /* Whether the run is inside a job's sandbox, where every xcodebuild runs without the sandboxes of its own. */
    var installedResolvedSet = InstalledResolvedSet.process

    /* `SDKROOT` to the platform `-destination generic/platform=` names. */
    static let platforms = [
        "iphoneos": "iOS", "macosx": "macOS", "appletvos": "tvOS", "watchos": "watchOS", "xros": "visionOS",
    ]

    /* One xcodebuild of one target's scheme. */
    struct Build {
        var target: String
        var sdkRoot: String
        var platform: String
        var action: String
    }

    /* A target of ours this phase does not build, with why, in the words the types record prints. */
    struct Unbuilt {
        var target: String
        var reason: String
    }

    var derivedData: URL {
        Self.derivedData(scratchPath: scratchPath)
    }

    /* Where a build into this scratch keeps its derived data, so the typed rules can read the build this phase made. */
    static func derivedData(scratchPath: URL) -> URL {
        scratchPath.appendingPathComponent("xcode-build", isDirectory: true)
    }

    /*
     How long an xcodebuild and everything it started may do nothing at all before it is ended (#0cqew22), in seconds.
     Three minutes: some of a build's work is done by a service outside its own tree, an asset catalog's by the
     simulator's, and that is over in less.
     */
    var stillnessLimit = 180.0

    var clonedPackages: URL {
        scratchPath.appendingPathComponent("xcode-packages", isDirectory: true)
    }

    /*
     The home folder every xcodebuild runs with inside a job's sandbox, where its caches and state go
     (`InstalledResolvedSet.xcodebuildEnvironment`). One path per scratch, and never part of a build's fingerprint,
     which the arguments already set apart in a job.
     */
    var xcodebuildHome: URL {
        scratchPath.appendingPathComponent("xcode-home", isDirectory: true)
    }

    /*
     What every xcodebuild adds to the environment it inherits: the home in the scratch in a job, and everywhere the
     setting that has its build description on disk before it ends (#fqr4fex). `CompileCommands` reads how to compile a
     file edited since the build from that description's `task-store.msgpack`. Without the setting the file is written on
     a queue of the lowest priority and a build can end first, on a slow disk above all (swift-build a2ea4c728 waits for
     it before archiving, for that reason), which leaves the edited file unjudged. Seen once, on a GitHub Mac with Xcode
     26.6. On a house Mac with Xcode 27.2 the file was written up to 0.13s after the plan, and in 0.002s with the setting.
     */
    var xcodebuildEnvironment: [String: String] {
        installedResolvedSet.xcodebuildEnvironment(home: xcodebuildHome)
            .merging(BuildServerClient.descriptionsWrittenAtOnce) { home, _ in home }
    }

    /*
     Runs one xcodebuild, a build or the settings asked of it (`XcodeBuildSettings`), in the project's folder with
     `xcodebuildEnvironment`, the home it names made first. One that stands still is ended (`stillnessLimit`).
     */
    func runXcodebuild(_ arguments: [String]) throws -> ProcessRunner.Result {
        if !installedResolvedSet.xcodebuildEnvironment(home: xcodebuildHome).isEmpty {
            try FileManager.default.createDirectory(at: xcodebuildHome, withIntermediateDirectories: true)
        }
        return try runner.run(
            "xcodebuild",
            arguments,
            in: package.root,
            adding: xcodebuildEnvironment,
            stillnessLimit: stillnessLimit,
        )
    }

    /*
     The pins inside the bundle, where xcodebuild keeps them when it builds the bundle as a project. A generated project's bundle is made afresh on
     every run (`XcodeGeneration`), so its pins are kept beside the build (`keptResolved`) and put back before
     building: without them a plain run resolves every package again, which may move a version a range allows,
     and the build-input snapshot below would have no pins to compare.
     */
    var resolvedInBundle: URL {
        project.bundle.appendingPathComponent("project.xcworkspace/xcshareddata/swiftpm/Package.resolved")
    }

    var keptResolved: URL {
        scratchPath.appendingPathComponent("xcode-Package.resolved")
    }

    /*
     A committed bundle under `--no-fix` is never handed to xcodebuild, because building it as a project writes its
     pins, and the empty folders for them, into the bundle. This workspace in the scratch names it instead.
     */
    var buildsThroughWorkspace: Bool {
        package.projectKind == .xcodeProject && !resolutionAllowed
    }

    var workspace: URL {
        scratchPath.appendingPathComponent(
            "xcode-workspace/\(project.bundle.deletingPathExtension().lastPathComponent).xcworkspace",
            isDirectory: true,
        )
    }

    /* The pins the build reads and writes: the workspace's when it builds through one, else the bundle's. */
    var resolvedInBuild: URL {
        buildsThroughWorkspace
            ? workspace.appendingPathComponent("xcshareddata/swiftpm/Package.resolved") : resolvedInBundle
    }

    /*
     The pins the repository commits for this project, or nil. A committed bundle's are its own; an xcodegen
     project's can only be the ones a repository keeps in the bundle beside the spec, which it otherwise ignores.
     Committed means git would list the file: an ignored one is a developer's own resolution, or the output of
     their last generation, and neither is the repository's word. Outside any repository a committed bundle's pins
     are part of the project as it stands, and a bundle beside a spec is the spec's output, so it is never read.
     */
    var committedResolved: URL? {
        let candidate: URL
        switch package.projectKind {
            case .xcodeProject:
                candidate = resolvedInBundle
            case .xcodeGen:
                candidate = package.root.appendingPathComponent(
                    "\(project.bundle.lastPathComponent)/project.xcworkspace/xcshareddata/swiftpm/Package.resolved"
                )
            case .swiftPackage, .scripts:
                return nil
        }
        guard FileManager.default.fileExists(atPath: candidate.path) else { return nil }
        let resolved = candidate.resolvingSymlinksInPath()
        guard let repository = IgnoreRules.Repository.containing(resolved.deletingLastPathComponent()) else {
            return package.projectKind == .xcodeProject ? candidate : nil
        }
        return IgnoreRules(repository: repository).isVisible(resolved.path) ? candidate : nil
    }

    /* The targets to build, application and library targets before the test bundles that host in them, and the ones that cannot be. */
    var buildPlan: (builds: [Build], unbuilt: [Unbuilt]) {
        let owned = Set(files.map(\.targetName))
        var builds: [Build] = []
        var unbuilt: [Unbuilt] = []
        for target in project.projectFile.targets where owned.contains(target.name) {
            guard let sdkRoot = target.sdkRoot, !sdkRoot.isEmpty else {
                unbuilt.append(
                    Unbuilt(target: target.name, reason: "it sets no SDKROOT, so there is no platform to build it for")
                )
                continue
            }
            guard let platform = Self.platforms[sdkRoot] else {
                unbuilt.append(
                    Unbuilt(
                        target: target.name,
                        reason: "its SDKROOT \(sdkRoot) names no platform cohere-swift builds for",
                    )
                )
                continue
            }
            let isTest = XcodeProject.kind(of: target.productType) == "test"
            builds.append(
                Build(
                    target: target.name,
                    sdkRoot: sdkRoot,
                    platform: platform,
                    action: isTest ? "build-for-testing" : "build",
                )
            )
        }
        let ordered = builds.sorted {
            ($0.action == "build" ? 0 : 1, $0.target) < ($1.action == "build" ? 0 : 1, $1.target)
        }
        return (ordered, unbuilt)
    }

    func arguments(for build: Build) -> [String] {
        invocation(of: build, configuration: "Debug") + [build.action]
    }

    /*
     One xcodebuild of a target's scheme in one configuration, everything but what it is asked to do: the build's
     action, or `-showBuildSettings` when `XcodeBuildSettings` asks what the build would compile with, which this
     shares so the settings read goes through the same project or workspace, scratch and resolution as the build.

     The SDK's stat cache is off (#910srza). Xcode checks a kept one with `clang-stat-cache`, which asks the system's file
     events service what changed in the SDK and waits for the answer with no limit, so a build stood still for minutes
     whenever that service was behind. Set here it reaches package targets too, which read no setting of the project's.
     */
    func invocation(of build: Build, configuration: String) -> [String] {
        var arguments = buildsThroughWorkspace ? ["-workspace", workspace.path] : ["-project", project.bundle.path]
        arguments += [
            "-scheme", build.target, "-destination", "generic/platform=\(build.platform)", "-derivedDataPath",
            derivedData.path, "-clonedSourcePackagesDirPath", clonedPackages.path, "-configuration", configuration,
        ]
        if !resolutionAllowed && committedResolved != nil {
            arguments.append("-disableAutomaticPackageResolution")
        }
        return arguments
            + ["CODE_SIGNING_ALLOWED=NO", "ENABLE_USER_SCRIPT_SANDBOXING=YES", "SDK_STAT_CACHE_ENABLE=NO"]
            + installedResolvedSet.xcodebuildSandboxOptions
    }

    /*
     The project's folder and every local package a build of it reads: the ones its project file links, and the
     ones those link in turn, which only the last build's package state names (an app links one package, and
     that package another). A package first seen by a build is walked from the run after it, which then builds
     once more, since the walk it compares against did not hold it.
     */
    var inputRoots: [URL] {
        get throws(UnreadPackageState) {
            let roots =
                try [package.root] + project.projectFile.localPackages + Self.localPackages(stateIn: clonedPackages)
            var seen = Set<String>()
            return roots.filter { root in
                !roots.contains { other in PackageModel.isInside(root, other) }
                    && seen.insert(root.resolvingSymlinksInPath().path).inserted
            }
        }
    }

    /*
     The package state is there and cannot be read, or holds what this reader does not know. The packages a build reads
     are then not all known, so no answer kept against them may be read again.
     */
    struct UnreadPackageState: Error, CustomStringConvertible {
        var description: String
    }

    /* What is read of the package state: each package the last build resolved, by its kind and where it is. */
    private struct PackageState: Decodable {
        struct Contents: Decodable {
            var dependencies: [Dependency]
        }

        struct Dependency: Decodable {
            var packageReference: Reference

            enum CodingKeys: String, CodingKey {
                case packageReference = "packageRef"
            }
        }

        struct Reference: Decodable {
            var kind: String
            var location: String
        }

        var object: Contents
    }

    /* The file-system packages in the package state xcodebuild keeps beside the packages it cloned. None when it has not written one. */
    static func localPackages(stateIn clonedPackages: URL) throws(UnreadPackageState) -> [URL] {
        let file = clonedPackages.appendingPathComponent("workspace-state.json")
        func unread(_ problem: String) -> UnreadPackageState {
            UnreadPackageState(
                description: "\(file.path), which names the packages the last build read, could not be read: \(problem)"
            )
        }
        let state: PackageState
        do {
            state = try JSONDecoder().decode(PackageState.self, from: Data(contentsOf: file))
        }
        catch CocoaError.fileReadNoSuchFile {
            return []
        }
        catch {
            throw unread("\(error)")
        }
        var local: [URL] = []
        for reference in state.object.dependencies.map(\.packageReference) {
            switch reference.kind {
                case "fileSystem", "local":
                    local.append(URL(fileURLWithPath: reference.location, isDirectory: true).standardizedFileURL)
                case "root", "localSourceControl", "remoteSourceControl", "remote", "registry":
                    /* Read at a pinned revision, which the resolution names. */
                    break
                default:
                    throw unread(
                        "it names \(reference.location) as a package of a kind not known here, \(reference.kind)"
                    )
            }
        }
        return local
    }

    func run() throws -> TypesPhase.Result {
        let start = Date()
        let plan = buildPlan
        let unbuiltFiles = Set(
            files.filter { file in plan.unbuilt.contains { $0.target == file.targetName } }.map(\.url.path)
        )
        if buildsThroughWorkspace {
            try writeWorkspace()
        }
        restoreResolved()
        var snapshot: BuildInputSnapshot?
        var unreadState = ""
        if !toolchain.hasPrefix("unknown") {
            do {
                snapshot = BuildInputSnapshot.take(
                    roots: try inputRoots,
                    resolved: resolvedInBuild,
                    toolchain: toolchain,
                    arguments: plan.builds.flatMap(arguments(for:)),
                    contents: [project.bundle.appendingPathComponent("project.pbxproj")],
                )
            }
            catch {
                /* No snapshot, so this run builds, and so does the next, and the words say why. */
                unreadState = "; \(error), so its records are not kept for the next run"
            }
        }

        /*
         Nothing a build reads changed since the last build that succeeded, so its records are this build's records,
         kept only if every file it built has one newer than its source, as for a package.
         */
        if let snapshot, BuildInputSnapshot.stored(scratchPath: derivedData) == snapshot {
            let reused = try read(
                builds: plan.builds,
                unbuilt: plan.unbuilt,
                failures: [],
                start: start,
                build:
                    "no input changed since the last successful xcodebuild, so its compiler records were read without building",
            )
            if Set(reused.record.filesWithoutRecord).isSubset(of: unbuiltFiles) {
                return reused
            }
        }

        let buildStart = Date()
        var failures: [(build: Build, result: ProcessRunner.Result)] = []
        for build in plan.builds {
            let result = try runXcodebuild(arguments(for: build))
            if !result.succeeded {
                failures.append((build, result))
            }
            /* The next one would wait on the same thing for as long again. */
            guard result.stoodStill == nil else { break }
        }
        removeFoldersMadeInLocalPackages(since: buildStart)
        if package.projectKind == .xcodeGen {
            keepResolved()
        }
        if let snapshot, failures.isEmpty {
            snapshot.store(scratchPath: derivedData)
        }
        else {
            BuildInputSnapshot.forget(scratchPath: derivedData)
        }
        let platforms = Set(plan.builds.map(\.platform)).sorted().joined(separator: " and ")
        /*
         The build an Xcode root is allowed (ruled on #nkk91tv 2026-11-06): xcodebuild has no prepare or index action,
         and Xcode 27.2 refuses `-dry-run`, so a project is built until Apple ships one. Counted on every run that
         builds, with how long it took, so the exception is never invisible, and so is the one write it leaves in the
         developer's tree, the empty folders it makes in the packages the project links (#8f8vy1n).
         */
        let seconds = TypesPhase.CheckRun.seconds(Date().timeIntervalSince(buildStart))
        let holding = Self.packagesHoldingFoldersLeft(in: linkedLocalPackages).count
        let foldersLeft =
            holding == 0
            ? ""
            : "; it leaves the empty .swiftpm/xcode and .swiftpm/configuration xcodebuild makes in each local package the project links, in \(holding == 1 ? "1 package" : "\(holding) packages") here, the one write into the tree a check allows"
        return try read(
            builds: plan.builds,
            unbuilt: plan.unbuilt,
            failures: failures,
            start: start,
            build:
                "xcodebuild of \(plan.builds.count) targets for \(platforms.isEmpty ? "no platform" : platforms), derived data \(derivedData.path); built in \(seconds), the build an Xcode root is allowed, since xcodebuild has no action that checks without building\(foldersLeft)\(unreadState)",
        )
    }

    /* Each built target's build directory: `Build/Intermediates.noindex/<Project>.build/Debug-<sdk>/<Target>.build`, where macOS has no suffix. */
    func targetDirectories(builds: [Build]) -> [(String, URL)] {
        let projectDirectory = derivedData.appendingPathComponent(
            "Build/Intermediates.noindex/\(project.bundle.deletingPathExtension().lastPathComponent).build",
            isDirectory: true,
        )
        var seen = Set<String>()
        return builds.compactMap { build in
            guard seen.insert(build.target).inserted else { return nil }
            let configuration = build.sdkRoot == "macosx" ? "Debug" : "Debug-\(build.sdkRoot)"
            let directory = projectDirectory.appendingPathComponent(
                "\(configuration)/\(build.target).build",
                isDirectory: true,
            )
            return FileManager.default.fileExists(atPath: directory.path) ? (build.target, directory) : nil
        }
    }

    /*
     The findings and the types record. A failed build is judged like a package's: every file with a fresh record
     is read, and a failure no file of ours carries an error for (linking, signing, a resource, the packages) is a
     finding at the project's definition, with the failed step in the record's words. A build that left no record
     is never read as clean: its files are without one, and the words say what xcodebuild said.
     */
    func read(
        builds: [Build],
        unbuilt: [Unbuilt],
        failures: [(build: Build, result: ProcessRunner.Result)],
        start: Date,
        build: String,
    ) throws -> TypesPhase.Result {
        let directories = targetDirectories(builds: builds)
        let reading = try CompilerRecords(files: files, runner: runner).read(targetDirectories: directories)
        var findings = reading.findings
        var words = build
        for failure in failures {
            words += "; the build of \(failure.build.target) failed: \(failedStep(of: failure.result))"
        }
        if let failure = failures.first, !findings.contains(where: { $0.severity == .error }) {
            let step = failedStep(of: failure.result)
            findings.append(
                FindingRecord(
                    source: .compiler,
                    file: project.definition.path,
                    line: 1,
                    column: 1,
                    severity: .error,
                    rule: "",
                    messageId: "buildFailed",
                    message: Self.isResolutionFailure(step)
                        ? "xcodebuild could not resolve the packages this project names, so nothing was built and no file's types are known: \(step)"
                        : "xcodebuild of \(failure.build.target) failed outside any file this run checks, so the project does not build: \(step)",
                )
            )
        }
        if directories.isEmpty && !builds.isEmpty {
            words +=
                "; no build left a compiler record under \(derivedData.appendingPathComponent("Build/Intermediates.noindex").path), so no file's diagnostics are known"
        }
        for target in unbuilt {
            words += "; \(target.target) was not built, because \(target.reason)"
        }
        findings.sort { ($0.file, $0.line, $0.column) < ($1.file, $1.line, $1.column) }
        let record = TypesRecord(
            diagnostics: findings.count,
            files: files.count,
            elapsedMilliseconds: Pipeline.milliseconds(since: start),
            filesWithoutRecord: reading.filesWithoutRecord.sorted(),
            build: words,
        )
        return TypesPhase.Result(
            findings: findings,
            record: record,
            hasErrors: findings.contains { $0.severity == .error },
            checked: reading.recordedSince(start),
        )
    }

    /*
     What failed, in xcodebuild's words: the build commands it lists as failed, or, when it stopped before building
     (a scheme it could not find, packages it could not resolve), its error and the lines that explain it. Under
     `--no-fix` a committed resolution the project no longer matches is named, since the build was held to it.
     */
    func failedStep(of result: ProcessRunner.Result) -> String {
        Self.failedStep(of: result, heldTo: resolutionAllowed ? nil : committedResolved)
    }

    /*
     What failed, in xcodebuild's words, for any xcodebuild cohere-swift runs: a project's build (above), or the build
     settings asked of it (`XcodeBuildSettings`). `heldTo` is the resolution a `--no-fix` build was held to, if any.
     How xcodebuild ended always follows, its exit status or the signal that ended it, since a build ended from outside
     prints no failure of its own. When it said no error at all, its last output says how far it got.
     */
    static func failedStep(of result: ProcessRunner.Result, heldTo committed: URL?) -> String {
        if let said = said(by: result, heldTo: committed) {
            return "\(said); \(ending(of: result))"
        }
        return "\(ending(of: result)) and printed no error; \(lastOutput(of: result))"
    }

    /*
     xcodebuild's own account of what failed: the build commands it lists as failed, its error with the lines that
     explain it, or else the `error:` lines and failure lines (`** BUILD FAILED **`) it printed, the simulator's
     lines left out (`simulatorNoise`). Nil when it printed none of them.
     */
    static func said(by result: ProcessRunner.Result, heldTo committed: URL?) -> String? {
        let text = String(decoding: result.standardOutput, as: UTF8.self) + "\n" + result.standardError
        let lines = text.split(separator: "\n", omittingEmptySubsequences: false).map(String.init)
        if let header = lines.firstIndex(where: { $0.hasPrefix("The following build commands failed:") }) {
            let commands = lines[(header + 1)...].prefix { $0.hasPrefix("\t") }
                .map { $0.trimmingCharacters(in: .whitespaces) }
            if !commands.isEmpty {
                return commands.prefix(5).joined(separator: " / ")
            }
        }
        if let error = lines.firstIndex(where: { $0.hasPrefix("xcodebuild: error:") }) {
            let explained = [lines[error]] + lines[(error + 1)...].prefix { $0.hasPrefix(" ") }
            let said = explained.map { $0.trimmingCharacters(in: .whitespaces) }.joined(separator: " ")
            guard isResolutionFailure(said) else { return said }
            if let committed {
                return
                    "\(said) (under --no-fix the build is held to the resolution the repository commits, \(committed.path), and a check never moves it)"
            }
            /* Its error may name only a cache folder (measured for a host that does not resolve), so the packages it was fetching are named too. */
            var fetched: [String] = []
            for line in lines where line.hasPrefix("Fetching from ") {
                let location = String(line.dropFirst("Fetching from ".count)).trimmingCharacters(in: .whitespaces)
                if !fetched.contains(location) {
                    fetched.append(location)
                }
            }
            return fetched.isEmpty ? said : "\(said) (while fetching \(fetched.joined(separator: ", ")))"
        }
        let printed =
            (plainLines(String(decoding: result.standardOutput, as: UTF8.self))
            + plainLines(result.standardError)).filter { !isSimulatorNoise($0) }
        let errors = printed.filter { $0.contains("error:") }.prefix(5)
        let failures = printed.filter(isFailureLine).prefix(2)
        guard !errors.isEmpty || !failures.isEmpty else { return nil }
        return (errors + failures).joined(separator: " / ")
    }

    /*
     How xcodebuild ended: the signal that ended it, named, or its exit status, with how long it ran when the run was
     measured. A signal is said apart from a status, since a build killed from outside (out of memory, a job's bound)
     exits with no failure of its own to quote. The pid is named when the run recorded one, since the system log names
     a signal's target only by pid, and matching it there is how a reader finds who sent the signal (J-pxnz33z).
     */
    static func ending(of result: ProcessRunner.Result) -> String {
        let tool = result.processIdentifier.map { "xcodebuild (pid \($0))" } ?? "xcodebuild"
        let after = result.elapsedSeconds.map { " after \(TypesPhase.CheckRun.seconds($0))" } ?? ""
        if let stillness = result.stoodStill {
            return
                "\(tool) stood still for \(TypesPhase.CheckRun.seconds(stillness.seconds)), with no processor time used, no disk read or written and nothing printed, so cohere ended it\(after), while it waited on \(stillness.waitingOn.joined(separator: ", ")),"
        }
        if let signal = result.terminatingSignal {
            let name = signalNames[signal].map { " (\($0))" } ?? ""
            return "\(tool) was ended by signal \(signal)\(name)\(after)"
        }
        return "\(tool) exited with status \(result.exitCode)\(after)"
    }

    /* The signals a process is commonly ended by, in the words a reader knows them by. */
    static let signalNames: [Int32: String] = [
        SIGHUP: "hangup", SIGINT: "interrupt", SIGQUIT: "quit", SIGILL: "illegal instruction", SIGTRAP: "trace trap",
        SIGABRT: "abort", SIGFPE: "floating point exception", SIGKILL: "killed", SIGBUS: "bus error",
        SIGSEGV: "segmentation fault", SIGPIPE: "broken pipe", SIGALRM: "alarm", SIGTERM: "terminated",
        SIGXCPU: "CPU time limit exceeded", SIGXFSZ: "file size limit exceeded",
    ]

    /*
     How far a build that said no error got, read from standard output: the last step xcodebuild began, a line it
     prints flush left (`Build settings from command line:`, `Resolve Package Graph`, `CompileSwift ...`), and the last
     line under it. Standard error is quoted only for what is left of it once the simulator's lines are gone.
     */
    static func lastOutput(of result: ProcessRunner.Result) -> String {
        let output = plainLines(String(decoding: result.standardOutput, as: UTF8.self))
            .filter { !$0.trimmingCharacters(in: .whitespaces).isEmpty }
        var words: String
        if let last = output.last {
            let step = output.last { !($0.first?.isWhitespace ?? true) } ?? last
            let stepName = step.hasSuffix(":") ? String(step.dropLast()) : step
            words = "its last output: \(stepName.trimmingCharacters(in: .whitespaces))"
            if last != step {
                words += ", its last line \(last.trimmingCharacters(in: .whitespaces))"
            }
        }
        else {
            words = "it printed nothing on standard output"
        }
        let errors = plainLines(result.standardError).filter {
            !isSimulatorNoise($0) && !$0.trimmingCharacters(in: .whitespaces).isEmpty
        }
        if !errors.isEmpty {
            words +=
                "; on standard error: \(errors.suffix(3).map { $0.trimmingCharacters(in: .whitespaces) }.joined(separator: " / "))"
        }
        return words
    }

    /*
     What xcodebuild writes to standard error on every run whose account's home holds no simulator device set, a job's
     at `/var/empty` among them. They say the simulator service could not start, which no device build needs: Machines'
     probe built a generic iOS app under that home through them, and J-w70172q printed 23 of them on a build of the
     Xcode fixture that succeeded (#e0nbrqs). Quoted, they crowd out whatever did fail.
     */
    static let simulatorNoise = [
        "com.apple.CoreSimulator", "IDESimulatorAvailability", "iOSSimulator:", "Simulator device support disabled",
    ]

    static func isSimulatorNoise(_ line: String) -> Bool {
        simulatorNoise.contains { line.contains($0) }
    }

    /* xcodebuild's own last word on an action that failed: `** BUILD FAILED **`, `** ARCHIVE FAILED **` and the like. */
    static func isFailureLine(_ line: String) -> Bool {
        let trimmed = line.trimmingCharacters(in: .whitespaces)
        return trimmed.hasPrefix("** ") && trimmed.hasSuffix(" **")
            && (trimmed.contains(" FAILED") || trimmed.contains(" INTERRUPTED"))
    }

    /* The lines of a tool's output, its colours and links stripped. */
    static func plainLines(_ text: String) -> [String] {
        text.replacingOccurrences(
            of: #"\u{1B}\[[0-9;]*m|\u{1B}\]8;;[^\u{1B}]*\u{1B}\\"#,
            with: "",
            options: .regularExpression,
        )
        .split(separator: "\n").map(String.init)
    }

    /* xcodebuild's words when it stopped before building because the packages would not resolve. */
    static func isResolutionFailure(_ said: String) -> Bool {
        said.contains("Could not resolve package dependencies")
    }

    /*
     The pins the build starts from. The repository's own replace whatever the build holds, so the build pins what
     the repository pins. Without them a generated bundle gets the last build's copy back unless it has pins
     already, a workspace keeps what its last build wrote, and a committed bundle built as a project holds its own.
     */
    func restoreResolved() {
        let source: URL
        if let committed = committedResolved {
            source = committed
        }
        else if package.projectKind == .xcodeGen && !FileManager.default.fileExists(atPath: resolvedInBuild.path) {
            source = keptResolved
        }
        else {
            return
        }
        guard source.standardizedFileURL != resolvedInBuild.standardizedFileURL,
            let pins = try? Data(contentsOf: source)
        else { return }
        do {
            try FileManager.default.createDirectory(
                at: resolvedInBuild.deletingLastPathComponent(),
                withIntermediateDirectories: true,
            )
            try Self.write(pins, unlessAlreadyAt: resolvedInBuild)
        }
        catch {
            /* Without them the build resolves, or under `--no-fix` says it could not; either way the run says what happened. */
        }
    }

    /* The workspace naming the committed bundle by its absolute path, rewritten only when that changed, so a build's reuse is not disturbed. */
    func writeWorkspace() throws {
        let location = project.bundle.path.replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "\"", with: "&quot;").replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
        let contents = Data(
            """
            <?xml version="1.0" encoding="UTF-8"?>
            <Workspace
               version = "1.0">
               <FileRef
                  location = "absolute:\(location)">
               </FileRef>
            </Workspace>

            """.utf8
        )
        let file = workspace.appendingPathComponent("contents.xcworkspacedata")
        guard (try? Data(contentsOf: file)) != contents else { return }
        try FileManager.default.createDirectory(at: workspace, withIntermediateDirectories: true)
        try FileWrite.atomically(contents, to: file)
    }

    /*
     The local packages a build reads: the ones its project file links, and the ones the last build's package state names.
     Only what a build's empty folders are tidied and counted by, so with a state that cannot be read the first stand
     alone: `inputRoots` is what an answer is kept against.
     */
    var linkedLocalPackages: [URL] {
        project.projectFile.localPackages + ((try? Self.localPackages(stateIn: clonedPackages)) ?? [])
    }

    /*
     The folders xcodebuild makes in a local package a build links, by their path in the package, which a check leaves
     there when they hold nothing (#8f8vy1n, ruled 2026-11-07). It makes an empty `.swiftpm/xcode` in every one,
     whether it resolves or not (measured 2026-11-05, on a path package beside an app), and `.swiftpm/configuration`
     beside it (measured 2026-11-06, in a package xcodebuild built as the root), and no flag or setting stops it.
     They used to be removed after each build, which left the package's listing as it was and moved its directory's
     times, and the inputs record names that directory: every build, a `--no-cache` one included, cost each project
     naming the package its next replay (measured 2026-11-07, where an app's builds cost its nested package theirs, and
     every tool linking a package the app links). Left there, they move each package's directory once, at the first
     build, and never after, and git lists no empty folder.
     */
    static let foldersLeftInLinkedPackages = [".swiftpm/xcode", ".swiftpm/configuration"]

    /*
     Every other empty folder this build made inside a linked package's `.swiftpm` is removed again
     (`removeFoldersMade`). The local packages are read after the build, so the ones its package state names for the
     first time are cleaned as well.
     */
    func removeFoldersMadeInLocalPackages(since buildStart: Date) {
        Self.removeFoldersMade(in: linkedLocalPackages, since: buildStart)
    }

    /*
     The folders an xcodebuild made inside the `.swiftpm` of each of these roots, removed when empty and created since
     the build started, innermost first and `.swiftpm` itself last, but the ones a check leaves
     (`foldersLeftInLinkedPackages`). A folder holding anything, a file at any depth or a folder left, or one older
     than the build, is not ours to judge and stays, so no file is ever deleted from the tree.
     */
    static func removeFoldersMade(in roots: [URL], since buildStart: Date) {
        for root in roots {
            let swiftpm = root.appendingPathComponent(".swiftpm", isDirectory: true)
            let left = Set(foldersLeftInLinkedPackages.map { root.appendingPathComponent($0).standardizedFileURL.path })
            for directory in folders(under: swiftpm).reversed() + [swiftpm]
            where !left.contains(directory.standardizedFileURL.path) {
                guard let entries = try? FileManager.default.contentsOfDirectory(atPath: directory.path),
                    entries.isEmpty,
                    let created = try? FileManager.default.attributesOfItem(atPath: directory.path)[.creationDate]
                        as? Date,
                    created >= buildStart
                else { continue }
                do {
                    try FileManager.default.removeItem(at: directory)
                }
                catch {
                    /* An empty folder left behind holds no file; the run's answer stands. */
                }
            }
        }
    }

    /* Every folder below `directory`, parents before what they hold, never through a link. */
    static func folders(under directory: URL) -> [URL] {
        guard
            let walker = FileManager.default.enumerator(
                at: directory,
                includingPropertiesForKeys: [.isDirectoryKey, .isSymbolicLinkKey],
            )
        else { return [] }
        var found: [URL] = []
        for case let entry as URL in walker {
            let values = try? entry.resourceValues(forKeys: [.isDirectoryKey, .isSymbolicLinkKey])
            if values?.isDirectory == true && values?.isSymbolicLink != true {
                found.append(entry)
            }
        }
        return found
    }

    /* The roots holding a folder a check leaves (`foldersLeftInLinkedPackages`), which the types record counts. */
    static func packagesHoldingFoldersLeft(in roots: [URL]) -> [URL] {
        var seen = Set<String>()
        return roots.filter { root in
            foldersLeftInLinkedPackages.contains { IgnoreRules.isDirectory(root.appendingPathComponent($0)) }
                && seen.insert(root.standardizedFileURL.path).inserted
        }
    }

    /* The pins the build just used, kept for the next run's freshly generated bundle. */
    func keepResolved() {
        guard let pins = try? Data(contentsOf: resolvedInBundle) else { return }
        do {
            try Self.write(pins, unlessAlreadyAt: keptResolved)
        }
        catch {
            /* Not kept, so the next run resolves again: slower, and still right. */
        }
    }

    /*
     Pins written only when the file does not hold them already. The kept copy and the workspace's are inputs of the
     run's record (`RunInputs.pinsRead`), and a write moves a file's change time and, atomic, its identity, whatever it
     writes: a run that rewrote the same pins would be refused its record, and an Xcode root whose every run did so
     would never replay again, with nothing saying why.
     */
    static func write(_ pins: Data, unlessAlreadyAt file: URL) throws {
        guard (try? Data(contentsOf: file)) != pins else { return }
        try FileWrite.atomically(pins, to: file)
    }
}

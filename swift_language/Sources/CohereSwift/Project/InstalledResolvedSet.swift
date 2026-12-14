import Foundation

/*
 SwiftPM's resolved dependencies, installed ahead of a run that has no network, named by `COHERE_SWIFT_RESOLVED`
 (#je1r32a). The integrate job runs cohere inside `sandbox-exec` with the network denied, and names a read-only
 directory holding `Package.resolved` (the bytes the set was resolved from), `scratch/` (SwiftPM's scratch path after
 `swift package resolve`: `checkouts/`, `repositories/`, `workspace-state.json` and the rest) and `cache/`.

 Every `swift package` call cohere-swift makes (`PackageModel`'s describe and dump-package, `BuildServerClient`'s
 server) asks this for the global options it adds before its subcommand:
 - unset, none, so every call is exactly what it was before the set existed;
 - set, `--disable-sandbox`, since SwiftPM starts a sandbox of its own for manifests and plugins and a sandbox cannot
   start inside the job's ("sandbox-exec: sandbox_apply: Operation not permitted");
 - set, and the package root's own `Package.resolved` holds the set's bytes exactly, `--skip-update` as well, after the
   set's scratch is cloned into the engine's scratch for that root, so SwiftPM finds every pin checked out and fetches
   nothing. A root that resolves to other versions, or has no Package.resolved, is never handed the set's checkouts,
   which would check it against dependencies it does not pin.

 A set named but not there, or holding no Package.resolved, fails every call that asks, naming the path: a run told to
 work offline that quietly went online would fail later and further from the cause, or pass where the job cannot.

 A set named means the run is inside the job's sandbox, so the compiler's own sandbox is off there too
 (`compilerSandboxOptions`), and so are xcodebuild's (`xcodebuildSandboxOptions`, #k13mq0x), whose home is then a
 folder in the scratch (`xcodebuildEnvironment`), and a test that starts SwiftPM on a fixture of its own asks this for
 its option (`swiftPackageSandboxOptions`), never the variable again (#gcnmps2).

 The variable is read once for the process (`process`); a test hands its own environment to `init(environment:)`, and
 its own `cloning` when it needs a clone refused.
 */
struct InstalledResolvedSet: Sendable {
    static let variable = "COHERE_SWIFT_RESOLVED"

    /* The file in a scratch whose `flock` a seed holds, so two never clone into it at once. */
    static let lockName = "installed-resolved-set.lock"

    /* Clones `source` to `target`, answering 0 when it did, or the `errno` that refused it. */
    typealias Cloning = @Sendable (_ source: URL, _ target: URL) -> Int32

    /* The real one: `clonefile`, the clone owned by this process's user (`CLONE_NOOWNERCOPY`). */
    static let cloneFile: Cloning = { source, target in
        unsafe clonefile(source.path, target.path, UInt32(CLONE_NOOWNERCOPY)) == 0 ? 0 : errno
    }

    /* Why the set named cannot be used, or could not be cloned in, with the path that says where. */
    struct Failure: Error, CustomStringConvertible, Equatable {
        var description: String
    }

    /* A set the variable named, read: its directory and the bytes of its Package.resolved. */
    private struct Installed: Sendable {
        var directory: URL
        var packageResolved: Data
    }

    /* Nil when the variable is unset or empty. */
    private let reading: Swift.Result<Installed?, Failure>

    private let cloning: Cloning

    /* This process's set, read from its environment the first time any SwiftPM call asks. */
    static let process = InstalledResolvedSet(environment: ProcessInfo.processInfo.environment)

    init(environment: [String: String], cloning: @escaping Cloning = InstalledResolvedSet.cloneFile) {
        reading = Swift.Result { () throws(Failure) -> Installed? in try Self.read(environment) }
        self.cloning = cloning
    }

    private static func read(_ environment: [String: String]) throws(Failure) -> Installed? {
        let named = (environment[variable] ?? "").trimmingCharacters(in: .whitespacesAndNewlines)
        guard !named.isEmpty else { return nil }
        /* A relative path would be read against wherever SwiftPM happens to run, which is a different folder per call. */
        guard named.hasPrefix("/") else {
            throw Failure(
                description: "\(variable)=\(named) is not an absolute path, so no installed set could be read"
            )
        }
        let directory = URL(fileURLWithPath: named, isDirectory: true)
        guard (try? directory.resourceValues(forKeys: [.isDirectoryKey]))?.isDirectory == true else {
            throw Failure(
                description: "\(variable) names \(directory.path), which is not a directory, so nothing was checked"
            )
        }
        let resolved = directory.appendingPathComponent("Package.resolved")
        guard let bytes = FileManager.default.contents(atPath: resolved.path) else {
            throw Failure(
                description:
                    "\(variable) names \(directory.path), which holds no readable Package.resolved at \(resolved.path), so nothing was checked"
            )
        }
        return Installed(directory: directory, packageResolved: bytes)
    }

    /*
     The global options a `swift package` call on `packageRoot`, writing into `scratchPath`, adds before its subcommand,
     having first cloned the set's scratch into `scratchPath` when the root pins exactly the set's versions.
     */
    func swiftPackageOptions(packageRoot: URL, scratchPath: URL) throws(Failure) -> [String] {
        guard let installed = try reading.get() else { return [] }
        let rootResolved = FileManager.default.contents(
            atPath: packageRoot.appendingPathComponent("Package.resolved").path
        )
        guard rootResolved == installed.packageResolved else { return swiftPackageSandboxOptions }
        try seed(scratchPath, from: installed.directory.appendingPathComponent("scratch", isDirectory: true))
        return swiftPackageSandboxOptions + ["--skip-update"]
    }

    /* Whether the variable names a set at all, read or not: a run it names runs inside the job's sandbox. */
    private var isNamed: Bool {
        if case .success(.none) = reading {
            return false
        }
        return true
    }

    /*
     SwiftPM's option for any call it makes, on the installed set's package or any other: `--disable-sandbox` when a
     set is named, none when not. A package that pins nothing of the set's, as a test's fixture does, takes this alone.
     */
    var swiftPackageSandboxOptions: [String] {
        isNamed ? ["--disable-sandbox"] : []
    }

    /*
     The compiler's, `-disable-sandbox` when a set is named, none when not, which the driver hands every frontend job
     it plans. A frontend expands a macro through `swift-plugin-server`, which it starts in a sandbox of its own, and
     inside the job's that sandbox cannot start. Measured 2026-12-01 on Xcode's MacOSX27.2 SDK, under `sandbox-exec`
     with a profile allowing everything: `swiftc -typecheck` of an `@Observable` class failed with "external macro
     implementation type 'ObservationMacros.ObservableMacro' could not be found ... swift-plugin-server produced
     malformed response", and passed with `-disable-sandbox`.
     */
    var compilerSandboxOptions: [String] {
        isNamed ? ["-disable-sandbox"] : []
    }

    /*
     xcodebuild's, when a set is named, none when not, which every xcodebuild an Xcode root's check runs carries
     (`XcodeTypesPhase.invocation`), its build and the settings it asks. Measured 2026-12-02 on Xcode 27.2, under
     `sandbox-exec` with the job's profile, everything allowed but the network and cloning, on fresh derived data:
     - xcodebuild resolving a project's packages stopped with "Could not resolve package dependencies: sandbox-exec:
       sandbox_apply: Operation not permitted", since it starts a sandbox of its own for each manifest, and resolved
       with `-IDEPackageSupportDisableManifestSandbox=1`. `-IDEPackageSupportDisablePackageSandbox=1` and
       `-IDEPackageSupportUseBuiltinSCM=YES` did not help;
     - an app with an `@Observable` class and SwiftUI `@State` then failed on each macro, "swift-plugin-server produced
       malformed response", as `compilerSandboxOptions` says, and built with the compiler's `-disable-sandbox` in
       `OTHER_SWIFT_FLAGS`. Set on the command line, `$(inherited)` there still reads the flags the target sets itself.
     */
    var xcodebuildSandboxOptions: [String] {
        isNamed
            ? ["-IDEPackageSupportDisableManifestSandbox=1", "OTHER_SWIFT_FLAGS=$(inherited) -disable-sandbox"] : []
    }

    /*
     What every xcodebuild an Xcode root's check runs adds to its environment, when a set is named, none when not:
     `CFFIXED_USER_HOME` naming `home`, a folder in the scratch, so the caches and state xcodebuild keeps under the
     home folder are written there. A job's account may not write its own home: on Shackler (J-3rbhj7b, 2026-12-02)
     xcodebuild stopped with "Could not resolve package dependencies: You don't have permission to save the file
     'ManifestLoading' in the folder 'manifests'", SwiftPM's manifest cache in `~/Library/Caches/org.swift.swiftpm`.
     Measured the same day on Xcode 27.2, under `sandbox-exec` with the job's profile and writes there denied:
     `-packageCachePath`, `HOME` and `XDG_CACHE_HOME` each left the manifest cache in the real home, which xcodebuild
     finds without them. `CFFIXED_USER_HOME` is the home Foundation answers with when it is set, and with it
     `Library/Caches` and `.swiftpm` were made in the folder it named, and the build succeeded.
     */
    func xcodebuildEnvironment(home: URL) -> [String: String] {
        isNamed ? ["CFFIXED_USER_HOME": home.path] : [:]
    }

    /*
     Clones the set's scratch into `scratchPath` unless its `checkouts/`, the folder SwiftPM reads a pin's sources from,
     already holds every package the set's does. That folder is cloned last, so a whole one means the rest is there. A
     folder alone says nothing. A cache trimmed file by file, oldest first, kept a scratch's `checkouts/` without
     swift-format's checkout in it (J-kkjp3js), and SwiftPM went for the network. The same trim left all five checkout
     folders in place with no file in any of them, each `.git` an empty folder tree (Machines' read of Shackler's
     scratch, J-mzqnb9e), and SwiftPM fetched every package again. So a package counts as checked out only by the files
     SwiftPM reads, its `Package.swift` and its `.git/HEAD` (`isCheckedOut`).

     A scratch missing any package is emptied whole (`empty`) and seeded as on a first run, at the cost of one cold
     build. Emptying whole is a safety, not the fix for J-mzqnb9e: J-0b55nd3 built a scratch whose `out` and
     `prebuilts` were half trimmed offline both with only the set's own entries cloned again and emptied whole. A
     scratch a trim reached is trusted for none of its contents, since what else a trim can break there is not known.

     Under an exclusive `flock` on a file in the scratch, which the kernel holds per open file, so the describe and the
     build server of one run, or two runs on one root, never clone at once, and the second finds the first's checkouts
     and leaves them.

     Cloned, never moved: the set is read-only, and its checkouts' `.git/objects/info/alternates` name its
     `repositories/` by absolute path, which a clone keeps pointing at the set. `clonefile` clones a whole tree on APFS
     in one call, sharing every block; where it cannot or may not, `clone(_:to:)` copies instead. Either keeps each
     file's mode, so a set installed without write permission would clone into a scratch SwiftPM cannot write. Measured
     2026-11-26 with the set's modes made read-only: the build server's SwiftPM failed with "invalid access to
     <scratch>/workspace-state.json" and listed no target. So the clone is owned by this process's user
     (`CLONE_NOOWNERCOPY`) and made writable by it, file by file. A scratch holding no `checkouts/` is emptied too, so
     an entry from a run before the set (a `workspace-state.json` that pins nothing) is replaced, and SwiftPM reads the
     set's state beside the set's checkouts.
     */
    private func seed(_ scratchPath: URL, from installedScratch: URL) throws(Failure) {
        let checkouts = scratchPath.appendingPathComponent("checkouts", isDirectory: true)
        let installedCheckouts = installedScratch.appendingPathComponent("checkouts", isDirectory: true)
        guard FileManager.default.fileExists(atPath: installedCheckouts.path) else {
            throw Failure(
                description:
                    "the installed set's scratch holds no checkouts at \(installedCheckouts.path), so SwiftPM would fetch them, and the network is not there"
            )
        }
        do {
            try FileManager.default.createDirectory(at: scratchPath, withIntermediateDirectories: true)
        }
        catch {
            throw Failure(
                description: "the scratch \(scratchPath.path) could not be made for the installed set: \(error)"
            )
        }
        let lockPath = scratchPath.appendingPathComponent(Self.lockName).path
        let lock = unsafe open(lockPath, O_CREAT | O_RDWR, 0o644)
        guard lock >= 0 else {
            throw Failure(description: "the lock \(lockPath) could not be opened: \(Self.lastSystemError())")
        }
        defer { close(lock) }
        guard flock(lock, LOCK_EX) == 0 else {
            throw Failure(description: "the lock \(lockPath) could not be taken: \(Self.lastSystemError())")
        }
        let missing = Self.packagesMissing(from: checkouts, installedCheckouts: installedCheckouts)
        guard !missing.isEmpty || !FileManager.default.fileExists(atPath: checkouts.path) else { return }
        try Self.empty(scratchPath, lacking: "\(checkouts.path) holds no \(missing.joined(separator: ", "))")
        do {
            let entries = try FileManager.default.contentsOfDirectory(atPath: installedScratch.path)
            for name in entries.sorted() where name != "checkouts" {
                let target = scratchPath.appendingPathComponent(name)
                try clone(installedScratch.appendingPathComponent(name), to: target)
                try Self.makeWritable(target)
            }
            /* Under a name of its own and renamed in whole, so a run killed mid-clone leaves no half `checkouts/` that reads as seeded. */
            let staged = scratchPath.appendingPathComponent(".checkouts-\(UUID().uuidString)", isDirectory: true)
            try clone(installedCheckouts, to: staged)
            try Self.makeWritable(staged)
            guard unsafe rename(staged.path, checkouts.path) == 0 else {
                throw Failure(
                    description:
                        "the installed checkouts cloned to \(staged.path) could not be renamed to \(checkouts.path): \(Self.lastSystemError())"
                )
            }
        }
        catch let failure as Failure {
            throw failure
        }
        catch {
            throw Failure(
                description:
                    "the installed set's scratch \(installedScratch.path) could not be cloned into \(scratchPath.path): \(error)"
            )
        }
    }

    /*
     Empties `scratchPath` for a seed, `lacking` saying why, of every entry but the three files runs on it hold open:
     this seed's lock, and `ScratchRelocation`'s lock and stamp. A lock file removed while another run holds it would
     let the next run lock a new file of the same name, and the two would no longer wait for each other. Each entry is
     renamed into one folder SwiftPM never reads, which is cheap and leaves nothing half removed beside the seed, and
     that folder is then removed. One that can't be renamed fails the seed, since SwiftPM would build on it.
     */
    private static func empty(_ scratchPath: URL, lacking: String) throws(Failure) {
        let names: [String]
        do {
            names = try FileManager.default.contentsOfDirectory(atPath: scratchPath.path)
        }
        catch {
            throw Failure(description: "\(lacking), and \(scratchPath.path) could not be read to empty it: \(error)")
        }
        let kept: Set<String> = [lockName, ScratchRelocation.lockName, ScratchRelocation.stampName]
        let moving = names.filter { !kept.contains($0) }.sorted()
        guard !moving.isEmpty else { return }
        let aside = scratchPath.appendingPathComponent(".emptied-\(UUID().uuidString)", isDirectory: true)
        do {
            try FileManager.default.createDirectory(at: aside, withIntermediateDirectories: false)
        }
        catch {
            throw Failure(description: "\(lacking), and \(aside.path) could not be made to empty it into: \(error)")
        }
        for name in moving {
            let entry = scratchPath.appendingPathComponent(name)
            guard unsafe rename(entry.path, aside.appendingPathComponent(name).path) == 0 else {
                let refused = lastSystemError()
                throw Failure(
                    description: "\(lacking), and \(entry.path) could not be moved aside to seed it again: \(refused)"
                )
            }
        }
        do {
            try makeWritable(aside)
            try FileManager.default.removeItem(at: aside)
        }
        catch {
            /* Left in the scratch under a name SwiftPM never reads: space taken, and the seed still whole. */
        }
    }

    /*
     The packages the set's `checkouts/` holds that `checkouts` does not hold checked out (`isCheckedOut`), by name,
     every one when it is not there. One listing and two or three stats a package, so a scratch that holds them all
     costs next to nothing to confirm.
     */
    static func packagesMissing(from checkouts: URL, installedCheckouts: URL) -> [String] {
        let installed = (try? FileManager.default.contentsOfDirectory(atPath: installedCheckouts.path)) ?? []
        return installed.filter { name in
            !name.hasPrefix(".") && !isCheckedOut(checkouts.appendingPathComponent(name, isDirectory: true))
        }
        .sorted()
    }

    /*
     Whether `checkout`, one package's folder in a scratch's `checkouts/`, holds the files SwiftPM reads of it:
     `Package.swift` as a regular file, and git's `.git/HEAD` as one, or `.git` itself when it is a file, as a
     worktree's is. A folder holding only folders, as a trim left them (J-mzqnb9e), is not checked out. Read without
     following a link, so a link where a file should be counts as missing.
     */
    static func isCheckedOut(_ checkout: URL) -> Bool {
        func type(_ relativePath: String) -> FileAttributeType? {
            let path = checkout.appendingPathComponent(relativePath).path
            return (try? FileManager.default.attributesOfItem(atPath: path))?[.type] as? FileAttributeType
        }
        guard type("Package.swift") == .typeRegular else { return false }
        switch type(".git") {
            case .typeRegular?:
                return true
            case .typeDirectory?:
                return type(".git/HEAD") == .typeRegular
            default:
                return false
        }
    }

    /* What the system call that just failed said, by its `errno`. */
    private static func lastSystemError() -> String {
        systemError(errno)
    }

    /* What an `errno` of `code` says. */
    private static func systemError(_ code: Int32) -> String {
        POSIXErrorCode(rawValue: code).map { POSIXError($0).localizedDescription } ?? "errno \(code)"
    }

    /*
     Clones `source` to `target` with `cloning`, or copies it where the clone is refused: across volumes, and inside a
     sandbox that denies cloning, as Shackler's job sandbox does ("clonefile failed: Operation not permitted", J-pjh3d4h).
     A refused clone may leave part of a tree at `target` (`cp -cR` left a partial file there on J-pjh3d4h), which a
     copy would then run into, so whatever is at that exact path is made writable and removed first.

     The copy (`copyPlainly`) never asks to clone. `FileManager.copyItem` would clone first itself: measured 2026-11-27
     on APFS, its copy of a 64 MiB file held no blocks of its own, and under a sandbox profile denying `file-clone` it
     fell back to writing every block. Copying plainly leaves nothing resting on how a sandbox's refusal reads to that
     fallback.
     */
    private func clone(_ source: URL, to target: URL) throws {
        let refusal = cloning(source, target)
        guard refusal != 0 else { return }
        if (try? FileManager.default.attributesOfItem(atPath: target.path)) != nil {
            try Self.makeWritable(target)
            try FileManager.default.removeItem(at: target)
        }
        do {
            try Self.copyPlainly(source, to: target)
        }
        catch {
            throw Failure(
                description:
                    "\(source.path) could not be cloned to \(target.path) (\(Self.systemError(refusal))), nor copied there: \(error)"
            )
        }
    }

    /*
     Copies `source` to `target` entry by entry, never cloning: a folder is made writable by its owner as it is made, a
     symbolic link is made again pointing where it did, and a file is copied by `copyfile` without `COPYFILE_CLONE`,
     keeping its mode. Not one recursive `copyfile`, which gives a folder its read-only mode before filling it: measured
     2026-11-27, it failed with "Permission denied" making a link inside a folder installed without write permission.
     */
    private static func copyPlainly(_ source: URL, to target: URL) throws {
        let attributes = try FileManager.default.attributesOfItem(atPath: source.path)
        switch attributes[.type] as? FileAttributeType {
            case .typeDirectory?:
                let mode = (attributes[.posixPermissions] as? NSNumber)?.intValue ?? 0o755
                try FileManager.default.createDirectory(
                    at: target,
                    withIntermediateDirectories: false,
                    attributes: [.posixPermissions: mode | 0o200],
                )
                for name in try FileManager.default.contentsOfDirectory(atPath: source.path) {
                    try copyPlainly(source.appendingPathComponent(name), to: target.appendingPathComponent(name))
                }
            case .typeSymbolicLink?:
                try FileManager.default.createSymbolicLink(
                    atPath: target.path,
                    withDestinationPath: FileManager.default.destinationOfSymbolicLink(atPath: source.path),
                )
            default:
                guard unsafe copyfile(source.path, target.path, nil, copyfile_flags_t(COPYFILE_ALL)) == 0 else {
                    throw Failure(description: "\(source.path) could not be copied: \(lastSystemError())")
                }
        }
    }

    /* Gives this process's user write permission on `root` and everything under it; a symbolic link is left, since a mode change would follow it. */
    private static func makeWritable(_ root: URL) throws {
        var paths = [root.path]
        if let walk = FileManager.default.enumerator(atPath: root.path) {
            for case let relative as String in walk {
                paths.append(root.appendingPathComponent(relative).path)
            }
        }
        for path in paths {
            let attributes = try FileManager.default.attributesOfItem(atPath: path)
            guard attributes[.type] as? FileAttributeType != .typeSymbolicLink,
                let mode = (attributes[.posixPermissions] as? NSNumber)?.intValue,
                mode & 0o200 == 0
            else { continue }
            try FileManager.default.setAttributes([.posixPermissions: mode | 0o200], ofItemAtPath: path)
        }
    }
}

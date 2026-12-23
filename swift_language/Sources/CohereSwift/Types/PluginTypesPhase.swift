import Foundation

/*
 The compiler's own errors and warnings for each SwiftPM plugin of ours, a command plugin or a build tool plugin, each
 plugin's files checked together as one module (#19c4rxr).

 A plugin is a program SwiftPM compiles itself and runs on the host, so its build server lists no compiler arguments
 for one, and the package's check (`TypesPhase`) cannot hold it. The arguments here are the ones SwiftPM's
 `DefaultPluginScriptRunner` compiles a plugin with, in `Sources/SPMBuildCore/Plugins` on its branches release/6.3 and
 release/6.4.x, which give the same ones:
 - `-target` at the host's architecture and the deployment target of the toolchain's `PackagePlugin` library, read from
   the library with `xcrun vtool -show-build` as SwiftPM's `MinimumDeploymentTarget` reads it, never the package's own
   platforms;
 - `-swift-version` as the package's tools version implies it, never the package's or a target's own language mode;
 - `-package-description-version`, the tools version whole, which decides what of `PackagePlugin` the plugin sees;
 - `-I` the toolchain's `PluginAPI`, `lib/swift/pm/PluginAPI` beside the compiler, and `-sdk` the macOS SDK;
 - `-parse-as-library`, so `@main` stands in a plugin of one file.
 Left out are the ones that say nothing about what the plugin means: the library to link and its search paths, `-g`,
 `-j`, and the output and diagnostics paths, which the check gives its own. Left out too is the search path SwiftPM's
 toolchain adds for Swift Testing, which no plugin runs. SwiftPM names no module, so the compiler takes the
 executable's name, the plugin's own made an identifier; the check names it so.

 The check is `SeparateCheck`, a package's frontend check into a scratch of the plugins' own, whose records, index and
 compile arguments are read as a package's are. A plugin whose arguments cannot be found has no record, which makes the
 run incomplete, and the words say why.
 */
struct PluginTypesPhase {
    /* The plugins' files, each with the plugin that compiles it and that plugin's package. */
    let plugins: [FileSet.OwnedFile]
    /* The run's package, which holds each plugin's own package and so its tools version. */
    let package: PackageModel
    /* The run's scratch, which the plugins' own is under (`scratchPath(in:)`). */
    let scratchPath: URL
    let runner: ProcessRunner
    /* The folder holding the `PackagePlugin` module, nil for the toolchain's own: a test points it at one that is not there. */
    var pluginInterfaces: URL?

    typealias Result = SeparateCheck.Result

    /* SwiftPM's word for a plugin target. */
    static let targetKind = "plugin"

    /* The kinds of target that hold nothing a build server could check, as `describe` names them. */
    static let kindsWithoutArguments: Set<String> = [targetKind, "binary", "system-target"]

    /* The words of a package whose every target is a plugin, or holds nothing to compile. */
    static let noTargets = "a package whose only targets with source are plugins, so no other target was checked"

    /* The plugins' scratch under a run's, beside `plugins`, where SwiftPM keeps the plugins it compiled to run. */
    static func scratchPath(in scratch: URL) -> URL {
        scratch.appendingPathComponent("package-plugins", isDirectory: true)
    }

    /* The host's architecture, as a triple spells it. */
    #if arch(x86_64)
        static let hostArchitecture = "x86_64"
    #else
        static let hostArchitecture = "arm64"
    #endif

    /* What every plugin of a run is compiled against. */
    struct Destination {
        var interfaces: URL
        var target: String
        var sdk: String
    }

    func run() throws -> Result {
        let start = Date()
        var modules: [FrontendCheck.Module] = []
        var checked: [FileSet.OwnedFile] = []
        var unchecked: [(file: String, reason: String)] = []
        let toolsVersions = Dictionary(
            package.allPackages.map { ($0.root, $0.toolsVersion) },
            uniquingKeysWith: { first, _ in first },
        )
        switch try destination() {
            case .success(let destination):
                for (name, files) in Self.modules(of: plugins) {
                    guard let first = files.first, let root = first.packageRoot, let toolsVersion = toolsVersions[root]
                    else {
                        unchecked += files.map { ($0.url.path, "the package holding this plugin is not known") }
                        continue
                    }
                    modules.append(
                        FrontendCheck.Module(
                            name: name,
                            arguments: Self.arguments(
                                plugin: first.targetName,
                                files: files.map(\.url),
                                toolsVersion: toolsVersion,
                                destination: destination,
                            ),
                        )
                    )
                    checked += files.map { file in
                        var recorded = file
                        recorded.targetName = name
                        return recorded
                    }
                }
            case .failure(let reason):
                unchecked = plugins.map { ($0.url.path, reason.description) }
        }
        return try SeparateCheck(
            noun: "plugin",
            modules: modules,
            files: checked,
            scratchPath: Self.scratchPath(in: scratchPath),
            workingDirectory: package.root,
            runner: runner,
        )
        .run(
            since: start,
            words:
                "\(modules.count == 1 ? "1 plugin" : "\(modules.count) plugins") checked with -emit-sib, each in a module of its own against PackagePlugin, as SwiftPM compiles it to run it",
            unchecked: unchecked,
        )
    }

    /*
     The files of each plugin, in the order given, under the name its records are kept by: the plugin's own, numbered past
     the first when two packages each have a plugin of one name, so neither one's record vouches for the other's file.
     */
    static func modules(of plugins: [FileSet.OwnedFile]) -> [(name: String, files: [FileSet.OwnedFile])] {
        var modules: [(name: String, files: [FileSet.OwnedFile])] = []
        for file in plugins {
            let same = modules.firstIndex {
                $0.files.first?.targetName == file.targetName && $0.files.first?.packageRoot == file.packageRoot
            }
            if let same {
                modules[same].files.append(file)
                continue
            }
            var name = file.targetName
            var suffix = 2
            while modules.contains(where: { $0.name == name }) {
                name = "\(file.targetName)_\(suffix)"
                suffix += 1
            }
            modules.append((name, [file]))
        }
        return modules
    }

    /* The arguments one plugin is checked with, as the driver takes them. See the header for each and where it is from. */
    static func arguments(plugin: String, files: [URL], toolsVersion: String, destination: Destination) -> [String] {
        [
            "-module-name", TypesPhase.moduleName(of: plugin), "-target", destination.target,
            "-swift-version", PackageModel.defaultLanguageMode(toolsVersion: toolsVersion),
            "-package-description-version", toolsVersion, "-I", destination.interfaces.path, "-sdk", destination.sdk,
            "-parse-as-library",
        ] + files.map { $0.resolvingSymlinksInPath().path }
    }

    /* What this toolchain compiles a plugin against, or what of it is missing. */
    private func destination() throws -> Swift.Result<Destination, SeparateCheck.Unchecked> {
        let interfaces =
            try pluginInterfaces
            ?? URL(fileURLWithPath: FrontendCheck.toolchainExecutable(named: "swiftc", runner: runner))
            .deletingLastPathComponent()
            .deletingLastPathComponent()
            .appendingPathComponent("lib/swift/pm/PluginAPI", isDirectory: true)
        guard FileManager.default.fileExists(atPath: interfaces.path) else {
            return .failure(
                SeparateCheck.Unchecked(
                    description:
                        "this toolchain has no \(interfaces.path), which holds the PackagePlugin module a plugin is compiled against"
                )
            )
        }
        let library = interfaces.appendingPathComponent("libPackagePlugin.dylib")
        guard let shown = try? runner.run("xcrun", ["vtool", "-show-build", library.path], in: package.root),
            shown.succeeded,
            let version = Self.deploymentTarget(
                inBuildVersions: String(decoding: shown.standardOutput, as: UTF8.self)
            )
        else {
            return .failure(
                SeparateCheck.Unchecked(
                    description:
                        "\(library.path) names no macOS version it runs on, which a plugin is compiled for"
                )
            )
        }
        guard let sdk = SeparateCheck.sdkPath(named: "macosx", runner: runner, in: package.root) else {
            return .failure(
                SeparateCheck.Unchecked(description: "this Xcode has no macosx SDK to compile a plugin against")
            )
        }
        return .success(
            Destination(
                interfaces: interfaces,
                target: "\(Self.hostArchitecture)-apple-macosx\(version)",
                sdk: sdk,
            )
        )
    }

    /*
     The macOS version a library runs on from, as `vtool -show-build` prints it: the `minos` line after the first
     `platform MACOS`, the one SwiftPM reads. Nil when it prints none.
     */
    static func deploymentTarget(inBuildVersions shown: String) -> String? {
        let lines = shown.split(whereSeparator: \.isNewline)
        return zip(lines, lines.dropFirst()).lazy.compactMap { platform, minimum -> String? in
            guard platform.contains("platform MACOS"), minimum.contains("minos") else { return nil }
            return minimum.split(separator: " ").last.map(String.init)
        }
        .first
    }
}

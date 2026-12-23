import Foundation

/*
 The compiler's own errors and warnings for each standalone script of ours (`StandaloneScript`), each checked alone, as
 `swift <file>` runs it, in a module of its own (#13nbb1s).

 The check is `SeparateCheck`, a package's frontend check into the scripts' own scratch, `<scratch>/scripts`, whose
 records, index and compile arguments are read as a package's are.

 An error in a script says it was checked alone, since a script that needs companion files fails exactly that way and
 the fix is a package. A script whose SDK this Xcode does not have has no record, which makes the run incomplete, and
 the words say why.
 */
struct ScriptTypesPhase {
    let scripts: [FileSet.OwnedFile]
    /* The run's scratch, which the scripts' own is under (`scratchPath(in:)`). */
    let scratchPath: URL
    /* Where the driver and the frontends run, the run's root: every path they are given is absolute. */
    let workingDirectory: URL
    let runner: ProcessRunner
    /* Where the SDK index seeds live (`SDKIndexSeed`), nil for none: the user's caches, unless a proof points it elsewhere. */
    var sdkIndexSeedRoot: URL? = SDKIndexSeed.root()

    typealias Result = SeparateCheck.Result

    /* The scripts' scratch under a run's: a check layout of its own, `.check(scratchPath:)`, beside the package's. */
    static func scratchPath(in scratch: URL) -> URL {
        scratch.appendingPathComponent("scripts", isDirectory: true)
    }

    /* Said after the compiler's own message on each error in a script. */
    static func checkedAloneWords(_ script: URL) -> String {
        " (checked alone, as `swift \(script.lastPathComponent)` runs it: a script that needs other files to compile belongs in a package with them)"
    }

    /* The SDK each platform is checked against, as xcrun names it. */
    static let sdkNames: [StandaloneScript.Platform: String] = [.macOS: "macosx", .iOS: "iphoneos"]

    /* Where a platform's scripts are checked: its SDK, and the triple when it is not the host's. */
    struct Destination {
        var sdk: String
        var target: String?
    }

    func run() throws -> Result {
        let start = Date()
        /* Each platform's destination found once, and only for a platform a script is checked for. */
        var destinations: [StandaloneScript.Platform: Swift.Result<Destination, SeparateCheck.Unchecked>] = [:]
        for platform in Set(scripts.compactMap(\.scriptPlatform)) {
            destinations[platform] = destination(for: platform)
        }
        var modules: [FrontendCheck.Module] = []
        var checked: [FileSet.OwnedFile] = []
        var unchecked: [(file: String, reason: String)] = []
        for script in scripts {
            guard let platform = script.scriptPlatform, let found = destinations[platform] else { continue }
            let destination: Destination
            switch found {
                case .success(let ready):
                    destination = ready
                case .failure(let reason):
                    unchecked.append((script.url.path, reason.description))
                    continue
            }
            modules.append(
                FrontendCheck.Module(
                    name: script.targetName,
                    arguments: StandaloneScript.arguments(
                        module: script.targetName,
                        file: script.url,
                        sdk: destination.sdk,
                        target: destination.target,
                    ),
                )
            )
            checked.append(script)
        }

        let counts = Dictionary(grouping: checked, by: { $0.scriptPlatform.map { "\($0)" } ?? "" }).mapValues(\.count)
        var words =
            "\(checked.count == 1 ? "1 script" : "\(checked.count) scripts") checked alone with -emit-sib, each in a module of its own, as `swift <file>` runs it"
        let platforms = counts.keys.sorted().map { "\(counts[$0] ?? 0) for \($0)" }
        if !platforms.isEmpty {
            words += " (\(platforms.joined(separator: ", ")))"
        }
        return try SeparateCheck(
            noun: "script",
            modules: modules,
            files: checked,
            scratchPath: Self.scratchPath(in: scratchPath),
            workingDirectory: workingDirectory,
            runner: runner,
            sdkIndexSeedRoot: sdkIndexSeedRoot,
            wordsAfterError: Self.checkedAloneWords,
        )
        .run(since: start, words: words, unchecked: unchecked)
    }

    /*
     Where a platform's scripts are checked. macOS is the host, which the driver targets at its own version, as it does
     for `swift <file>`. iOS is the iOS SDK with an arm64 device triple at the SDK's own default deployment target, its
     `SDKSettings.json`'s `DefaultDeploymentTarget`, what Xcode gives a new target: a triple with no version is iOS's
     oldest, and measured 2026-11-06 on Swift 6.4.2 it called `UIColor.systemBackground` "only available in iOS 13.0 or
     newer", a false error no script's author would ever see.
     */
    private func destination(
        for platform: StandaloneScript.Platform
    ) -> Swift.Result<Destination, SeparateCheck.Unchecked> {
        let sdkName = Self.sdkNames[platform] ?? ""
        guard let sdk = SeparateCheck.sdkPath(named: sdkName, runner: runner, in: workingDirectory) else {
            return .failure(
                SeparateCheck.Unchecked(description: "this Xcode has no \(sdkName) SDK to check it for \(platform)")
            )
        }
        guard platform == .iOS else { return .success(Destination(sdk: sdk, target: nil)) }
        let settings = URL(fileURLWithPath: sdk).appendingPathComponent("SDKSettings.json")
        guard let data = FileManager.default.contents(atPath: settings.path),
            let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
            let deployment = object["DefaultDeploymentTarget"] as? String, !deployment.isEmpty
        else {
            return .failure(
                SeparateCheck.Unchecked(
                    description: "\(settings.path) names no DefaultDeploymentTarget to check it for \(platform) at"
                )
            )
        }
        return .success(Destination(sdk: sdk, target: "arm64-apple-ios\(deployment)"))
    }

    /* Why a scripts-only root has no target checked before its scripts are added. */
    static let noTargets = "a scripts-only root, which no package or Xcode project holds, so no target was checked"
}

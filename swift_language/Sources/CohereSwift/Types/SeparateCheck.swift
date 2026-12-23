import Foundation

/*
 A check of files of ours that the package's build server gives no compiler arguments for, run apart from the
 package's own check: each standalone script (`ScriptTypesPhase`) and each of the package's plugins
 (`PluginTypesPhase`). The two differ in the arguments they compile with and in their words; everything after that is
 one check, and it is here.

 The check is a package's (`FrontendCheck`), so a file is judged as a target's file is: the driver plans the jobs as
 `-typecheck`, which run as `-emit-sib` to /dev/null, so the passes after type checking (missing returns, overflow,
 use before initialization, data races) report as a build would, with a serialized diagnostics record and an index
 unit for each file. Both go under a scratch of the check's own, laid out as a package's check lays its out, so
 `CompilerRecords` reads the records, and the typed rules and `--unused` read the index and the compile arguments
 (`CompileCommands`) as they read a package's (`Pipeline.symbolLayouts`). Nothing is reused from an earlier run: the
 jobs are few, checked again every run, and the driver replays a whole verdict while nothing the run read has moved.
 */
struct SeparateCheck {
    /* What a checked file is, `script` or `plugin`, for the words of a failure nothing in the file carries. */
    let noun: String
    let modules: [FrontendCheck.Module]
    /* The modules' files, each file's target named as its module is, which is how its record is found. */
    let files: [FileSet.OwnedFile]
    /* The check's own scratch, under the run's. */
    let scratchPath: URL
    /* Where the driver and the frontends run: every path they are given is absolute. */
    let workingDirectory: URL
    let runner: ProcessRunner
    /* Where the SDK index seeds live (`SDKIndexSeed`), nil for none. */
    var sdkIndexSeedRoot: URL?
    /* Said after the compiler's own message on each error in a file, nothing by default. */
    var wordsAfterError: (URL) -> String = { _ in "" }

    /* What a check found, which files it could not vouch for, and the words for the types record. */
    struct Result {
        var findings: [FindingRecord]
        var filesWithoutRecord: [String]
        var words: String
        var elapsedMilliseconds: Int
        /* What the check did with the SDK index seed, nil when its store was not empty or it had none to use. */
        var sdkIndexSeed: SDKIndexSeed.Use? = nil
        /* The files whose record this check wrote, by resolved path: every one it checked, since nothing is reused. */
        var checked: Set<String> = []
    }

    /* Why files could not be checked at all. */
    struct Unchecked: Error, CustomStringConvertible {
        var description: String
    }

    /*
     The check run, with the files the caller could not check, `unchecked`, counted beside it. `words` say what was
     checked, and what could not be is said after them.
     */
    func run(since start: Date, words: String, unchecked: [(file: String, reason: String)]) throws -> Result {
        var result = Result(
            findings: [],
            filesWithoutRecord: unchecked.map(\.file),
            words: words,
            elapsedMilliseconds: 0,
        )
        if !modules.isEmpty {
            try check(since: start, into: &result)
        }
        result.findings.sort { ($0.file, $0.line, $0.column) < ($1.file, $1.line, $1.column) }
        for (file, reason) in unchecked {
            result.words += "; \(file) not checked: \(reason)"
        }
        result.elapsedMilliseconds = Pipeline.milliseconds(since: start)
        return result
    }

    private func check(since start: Date, into result: inout Result) throws {
        let storePath = IndexStore.storePath(layout: .check(scratchPath: scratchPath))
        let seed = sdkIndexSeedRoot.map {
            SDKIndexSeed(root: $0, swiftVersion: ProgramVersion.versionOutput(runner: runner), runner: runner)
        }
        var frontend = FrontendCheck(
            swiftc: try FrontendCheck.toolchainExecutable(named: "swiftc", runner: runner),
            diagnosticsRoot: TypesPhase.checkDirectory(scratchPath: scratchPath),
            indexStorePath: storePath,
            workingDirectory: workingDirectory,
            runner: runner,
        )
        frontend.sdkIndexSeed = seed
        let outcome: FrontendCheck.Outcome
        do throws(FrontendCheck.Failure) {
            outcome = try frontend.check(modules)
        }
        catch {
            result.words += "; not checked, since \(error)"
            result.filesWithoutRecord += files.map(\.url.path)
            return
        }
        result.sdkIndexSeed = outcome.sdkIndexSeed
        /* Only a check that missed, started from an empty store and finished every job makes a seed of what it indexed. */
        if let seed, let used = outcome.sdkIndexSeed, !used.hit, outcome.failedJobs.isEmpty, outcome.crashes.isEmpty {
            seed.publish(from: storePath, key: used.key)
        }
        CompileCommands(commands: modules.compactMap(CompileCommands.command(checking:)))
            .store(scratchPath: scratchPath)
        let reading = try CompilerRecords(files: files, runner: runner).read(
            targetDirectories: outcome.targetDirectories
        )
        result.findings = reading.findings.map { finding in
            guard finding.severity == .error else { return finding }
            var worded = finding
            worded.message += wordsAfterError(URL(fileURLWithPath: finding.file))
            return worded
        }
        result.findings += outcome.crashes.map(TypesPhase.finding(for:))
        result.findings += unplacedFailures(outcome.failedJobs, findings: result.findings)
        result.filesWithoutRecord += reading.filesWithoutRecord
        result.checked = reading.recordedSince(start)
    }

    /*
     A finding at each file of a job that failed with no error in any file of its module: it failed somewhere no file of
     ours carries, which is said at the file, never swallowed.
     */
    private func unplacedFailures(
        _ failedJobs: [FrontendCheck.FailedJob],
        findings: [FindingRecord],
    ) -> [FindingRecord] {
        func resolved(_ path: String) -> String { URL(fileURLWithPath: path).resolvingSymlinksInPath().path }
        let filesWithErrors = Set(findings.filter { $0.severity == .error }.map(\.file))
        return failedJobs.flatMap { failed -> [FindingRecord] in
            let sources = modules.filter { $0.name == failed.module }.flatMap(\.sources).map(resolved)
            guard filesWithErrors.isDisjoint(with: sources) else { return [] }
            return failed.primaries.map { primary in
                FindingRecord(
                    source: .compiler,
                    file: resolved(primary),
                    line: 1,
                    column: 1,
                    severity: .error,
                    rule: "",
                    messageId: "buildFailed",
                    message:
                        "the check of this \(noun) failed with no error placed in it: \(failed.standardError)",
                )
            }
        }
    }

    /* The path of the SDK xcrun knows by this name, or nil when this Xcode has none. */
    static func sdkPath(named name: String, runner: ProcessRunner, in directory: URL) -> String? {
        guard let result = try? runner.run("xcrun", ["--sdk", name, "--show-sdk-path"], in: directory),
            result.succeeded
        else { return nil }
        let path = String(decoding: result.standardOutput, as: UTF8.self).trimmingCharacters(
            in: .whitespacesAndNewlines
        )
        return path.isEmpty ? nil : path
    }

    /* The types phase of a root with no target its build server could check, `why` saying so, before its separate checks are added. */
    static func noTargets(because why: String) -> TypesPhase.Result {
        TypesPhase.Result(
            findings: [],
            record: TypesRecord(
                diagnostics: 0,
                files: 0,
                elapsedMilliseconds: 0,
                filesWithoutRecord: [],
                build: why,
            ),
            hasErrors: false,
        )
    }

    /* The types phase's result with this check's added: its findings in order among the targets', its files counted and checked, its words after. */
    static func adding(_ separate: Result, count: Int, to targets: TypesPhase.Result) -> TypesPhase.Result {
        var result = targets
        result.findings += separate.findings
        result.findings.sort { ($0.file, $0.line, $0.column) < ($1.file, $1.line, $1.column) }
        result.record.diagnostics = result.findings.count
        result.record.files += count
        result.record.filesWithoutRecord = (result.record.filesWithoutRecord + separate.filesWithoutRecord).sorted()
        result.record.elapsedMilliseconds += separate.elapsedMilliseconds
        result.record.build += "; \(separate.words)"
        if let seed = separate.sdkIndexSeed {
            result.record.sdkIndexSeed = TypesRecord.SDKIndexSeed(key: seed.key.name, hit: seed.hit)
        }
        result.hasErrors = result.findings.contains { $0.severity == .error }
        result.checked.formUnion(separate.checked)
        return result
    }
}

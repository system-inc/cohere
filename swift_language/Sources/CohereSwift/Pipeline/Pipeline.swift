import Foundation

/*
 One run: describe the package, then fix and format, types, lint, unused, in that order, each phase's
 outcome stated whether or not it ran.

 The order is cohere's and the reasons are the same. Mutation runs first so everything downstream sees
 the repaired tree. A file that does not parse stops the run there, because rewriting or type-checking a
 tree the parser could not read produces nonsense. Compiler errors stop lint, because rule findings
 against code whose semantics are wrong are noise; compiler warnings do not, because warning-level code
 still means what it says.

 What counts as complete is narrower than "every phase ran". A phase the caller turned off (`--lint`
 alone, `--no-fix`, an opt-in report nobody asked for) withholds nothing they did not choose to withhold.
 A phase that was cut off, a phase that is not built yet, a file that could not be read, or a file the
 compiler left no record for all withhold findings nobody chose to give up, and any of them makes the
 run incomplete and its exit code 1.
 */
public struct Pipeline {
    private let options: CommandOptions
    private let writer: ContractWriter
    private let workingDirectory: URL
    private let runner: ProcessRunner
    /*
     Under `--no-cache`, a scratch of this run's own in the system's temporary directory, removed when the run
     ends. Every cache cohere-swift keeps lives under its scratch (the package description, the build and its
     records, the build-input snapshot, the prune stamp), so a fresh one reads nothing a run before left and
     writes nothing to the project's `.cache`, as TypeScript's `--no-cache` promises.
     */
    let freshScratch: URL?

    public init(
        options: CommandOptions,
        writer: ContractWriter,
        workingDirectory: URL,
        runner: ProcessRunner = ProcessRunner(),
    ) {
        self.options = options
        self.writer = writer
        self.workingDirectory = workingDirectory
        self.runner = runner
        freshScratch =
            options.noCache
            ? ProcessRunner.processTemporaryDirectory.appendingPathComponent(
                "cohere-swift-no-cache-\(UUID().uuidString)",
                isDirectory: true,
            )
            : nil
    }

    /*
     Whether the run computes side by side what does not depend on each other: the types phase's in-process check
     beside the fix phase and lint's reads, and the plugins' and scripts' checks beside the package's. Records are written in one
     order either way. Off only where a test compares a run's records with the serial run's.
     */
    var overlapsPhases = true

    /* The run's environment, where the driver names what the run yields (`ProjectYield`). A test hands its own. */
    var environment = ProcessInfo.processInfo.environment

    /*
     The types phase begun (`beginTypes` in `run`): the package's phase with its start, nil at a scripts-only or an
     Xcode root and for a package of plugins alone, and the plugins' and the scripts' checks running beside it, each nil
     when there are none or the run is serial.
     */
    struct TypesBegun {
        var package: (phase: TypesPhase, start: TypesPhase.Start)?
        var plugins: BackgroundWork<SeparateCheck.Result>?
        var scripts: BackgroundWork<SeparateCheck.Result>?

        /* Waits for the checks running beside the package's, which write indexes of their own. */
        func waitForSeparateChecks() {
            plugins?.wait()
            scripts?.wait()
        }

        /* Whether the package's in-process check answered, so nothing a whole check writes was written after it began. */
        var answeredInProcess: Bool {
            (try? package?.start.bodiesOnly?.value()) != nil
        }
    }

    /* What lint's typed rules read names through (`typedLintContext` in `run`). */
    struct TypedLintContext {
        /* The enabled typed rules that apply to each file, by path. */
        var typedRules: [String: [String]]
        var typedCandidates: [ParsedFile]
        var symbolProvider: SymbolProvider
    }

    /* A run that could not happen at all. Exit 2, no summary: the driver says nothing was checked. */
    public struct RunFailure: Error, CustomStringConvertible {
        public var description: String
    }

    public func run() async throws -> Int32 {
        defer {
            if let freshScratch {
                do {
                    try FileManager.default.removeItem(at: freshScratch)
                }
                catch {
                    /* Left in the temporary directory, which the system clears; the run's answer stands either way. */
                }
            }
        }
        let toolchain = ProgramVersion.toolchain(runner: runner)
        try writer.write(ProgramVersion.provenance(toolchain: toolchain))
        if options.showVersion {
            return 0
        }

        /*
         The file the project is defined by, which the note for a root without settings names: the Package.swift that
         wins below, else the Xcode project's definition, else, at a scripts-only root, its scripts. A root holding two
         projects is refused below before any note prints.
         */
        let definition: String
        switch try? XcodeProject.rootProject(at: options.root ?? workingDirectory) {
            case let .xcode(source):
                definition = source.fileName
            case .swiftPackage:
                definition = "Package.swift"
            case nil:
                definition = "the scripts"
        }
        let configuration = try RuleConfiguration.load(
            source: options.settingsSource,
            json: options.settingsJson,
            candidates: options.settingsCandidates,
            definition: definition,
        )
        if options.listRules || options.listRulesEnabled {
            for name in RuleRegistry.allNames {
                let severity = configuration.severity(of: name)
                if options.listRulesEnabled && severity == .off {
                    continue
                }
                try writer.write(RuleRecord(name: name, severity: severity.rawValue))
            }
            return 0
        }

        guard let root = options.root else {
            throw RunFailure(description: "no --root was given, so there is no package to check")
        }
        let xcodeSource: XcodeProject.Source?
        /* A root holding no project is the scripts-only root discovery gives the Swift files no project claims (#wpd36zj). */
        var scriptsOnly = false
        do {
            switch try XcodeProject.rootProject(at: root) {
                case .swiftPackage:
                    xcodeSource = nil
                case let .xcode(source):
                    xcodeSource = source
                case nil:
                    xcodeSource = nil
                    scriptsOnly = true
            }
        }
        catch let ambiguous as XcodeProject.AmbiguousRoot {
            throw RunFailure(description: ambiguous.description)
        }

        /* The packages a run here accounts for, from the same traversal the run uses: manifests only, no build. */
        if options.listCoveredPackages {
            let package = try loadProject(
                root: root,
                xcodeSource: xcodeSource,
                scriptsOnly: scriptsOnly,
                toolchain: toolchain,
            )
            .package
            let inside = package.localPackages.filter { PackageModel.isInside($0.root, root) }
            let path = { (model: PackageModel) in model.root.standardizedFileURL.path }
            try writer.write(
                CoveredPackagesRecord(
                    root: path(package),
                    checked: ([package] + inside.filter { !package.isVendored($0) }).map(path),
                    vendored: inside.filter { package.isVendored($0) }.map(path),
                )
            )
            return 0
        }

        /*
         The abbreviation vocabulary, loaded before anything is checked. A compiled-in copy that would not load
         refuses the run with exit 2: a naming rule with no words to judge would report nothing and read as a
         clean tree, the silent green this tool exists to stop. The identifier rule and the file-name rule read it,
         and a run with both turned off loads nothing, and its rule list holds an empty vocabulary that is never
         consulted.
         */
        var vocabulary = AbbreviationVocabulary()
        if (configuration.severity(of: ConsistencyNoAbbreviatedIdentifier.ruleName) != .off
            || configuration.severity(of: ConsistencyNoAbbreviatedFileName.ruleName) != .off)
            && (options.proposeFixes || options.runLint)
        {
            do {
                vocabulary = try AbbreviationVocabulary.compiledIn()
            }
            catch {
                throw RunFailure(
                    description:
                        "the naming rules' compiled-in words (policy/Abbreviations.json) could not be loaded, so nothing was checked: \(error)"
                )
            }
        }
        /* The file-name rule's own words, by the same reasoning: with none, a `Docs` file would read as clean. */
        var nameWords = AbbreviationVocabulary()
        if configuration.severity(of: ConsistencyNoAbbreviatedFileName.ruleName) != .off
            && (options.proposeFixes || options.runLint)
        {
            do {
                nameWords = try AbbreviationVocabulary.nameWordsCompiledIn()
            }
            catch {
                throw RunFailure(
                    description:
                        "the file-name rule's compiled-in words (policy/NameWords.json) could not be loaded, so nothing was checked: \(error)"
                )
            }
        }
        /* The shouting rule's words, by the same reasoning: with none, every acronym with a vowel would read as shouting. */
        var shoutingVocabulary = ShoutingVocabulary()
        if configuration.severity(of: ConsistencyNoShouting.ruleName) != .off
            && (options.proposeFixes || options.runLint)
        {
            do {
                shoutingVocabulary = try ShoutingVocabulary.compiledIn()
            }
            catch {
                throw RunFailure(
                    description:
                        "the shouting rule's compiled-in words (policy/Shouting.json) could not be loaded, so nothing was checked: \(error)"
                )
            }
        }
        /*
         The brands, by the same reasoning, for the two rules that read them: with none, the casing rule would report
         every type opening on a listed brand, and the folder rule would split a brand it should read as one word.
         */
        var brandVocabulary = BrandVocabulary()
        if (configuration.severity(of: SwiftFormatRule.lowerCamelCaseRuleName) != .off
            || configuration.severity(of: ConsistencyRequireSeparatedFolderWords.ruleName) != .off)
            && (options.proposeFixes || options.runLint)
        {
            do {
                brandVocabulary = try BrandVocabulary.compiledIn()
            }
            catch {
                throw RunFailure(
                    description:
                        "the casing rule's compiled-in brands (policy/Brands.json) could not be loaded, so nothing was checked: \(error)"
                )
            }
        }
        /* The folder rule's words, by the same reasoning: with none, no folder would split, and every one would read as clean. */
        var words = WordList()
        if configuration.severity(of: ConsistencyRequireSeparatedFolderWords.ruleName) != .off
            && (options.proposeFixes || options.runLint)
        {
            do {
                words = try WordList.compiledIn()
            }
            catch {
                throw RunFailure(
                    description:
                        "the folder rule's compiled-in words (policy/Words.txt) could not be loaded, so nothing was checked: \(error)"
                )
            }
        }
        let fileRules = RuleRegistry.fileRules(
            vocabulary: vocabulary,
            nameWords: nameWords,
            shoutingVocabulary: shoutingVocabulary,
            brandVocabulary: brandVocabulary,
            words: words,
            configuration: configuration,
        )

        /*
         The project's scratch claimed for this run before anything reads or builds into it, and reset first when it was
         built for another path (`ScratchRelocation`). Held to the run's end, so no run on another path resets it while
         this one builds. A `--no-cache` scratch is this run's own and new.
         */
        let scratchClaim = freshScratch == nil ? ScratchRelocation(scratchPath: runScratch(for: root)) : nil
        defer { withExtendedLifetime(scratchClaim) {} }

        let describeStart = Date()
        let (package, xcodeProject) = try loadProject(
            root: root,
            xcodeSource: xcodeSource,
            scriptsOnly: scriptsOnly,
            toolchain: toolchain,
        )
        let ignored: Set<String>
        do {
            ignored = try ProjectYield.ignored(environment: environment)
        }
        catch {
            throw RunFailure(description: error.description)
        }
        let fileSet = try FileSet.build(package: package, ignored: ignored)
        let scope = try FileScope.resolve(options: options, fileSet: fileSet, workingDirectory: workingDirectory)
        /*
         A `.swift-format` left at or above any file of ours is a finding, whatever phases were asked for: Swift has
         one standard format, and a file still there is one that `Format.sh` or an editor reads and cohere never will.
         It never stops the run (#bj5egnw): types and lint still say what they find, so one run shows the whole
         tree. Only formatting is skipped while it is there, since that is where the two formats pull the same lines
         apart, and the fix record names the skip (`formattingNotChecked`).
         */
        let leftovers = StandardSwiftFormat.leftoverConfigurationFiles(
            above: fileSet.owned.map(\.url),
            boundary: repositoryRoot(of: root),
        )
        /* Why formatting the run asked for is skipped, nil when nothing stands in its way. */
        let formattingNotChecked: String? =
            leftovers.isEmpty || !options.runFormat ? nil : StandardSwiftFormat.formattingSkipped
        if !fileSet.note.isEmpty {
            FileHandle.standardError.write(Data("note: \(fileSet.note)\n".utf8))
        }
        /* A package whose description cannot bound what its build reads is walked whole, which costs a replay whenever anything in its folder moves, so the run says which and why, in one line (`BuildInputRoots`). */
        let wholeWalks = BuildInputRoots(package: package).wholeWalks
        if !wholeWalks.isEmpty {
            FileHandle.standardError.write(Data("note: \(wholeWalks.joined(separator: "; "))\n".utf8))
        }
        try writer.write(
            projectRecord(
                package: package,
                fileSet: fileSet,
                scope: scope,
                elapsed: Self.milliseconds(since: describeStart),
            )
        )
        /* Before the fix phase's record, so the driver counts them with the findings that phase wrote. */
        for leftover in leftovers {
            try writer.write(StandardSwiftFormat.finding(for: leftover))
        }

        /*
         Every ending of a run that described the project: what its verdict was read from, then the summary, so the
         driver can replay the verdict while nothing named has moved (`RunInputs`). Taken as the run ends, so a
         package a build first linked is named, and the driver refuses the record when anything named moved
         after the run began. Nil when the packages an Xcode build read are not all known: a record that left one out
         would replay over an edit to it, and with none the driver replays nothing.
         */
        func inputsRecord() -> InputsRecord? {
            var linkedPackageRoots: [URL] = []
            var pins: [URL] = []
            if let xcodeProject {
                let phase = XcodeTypesPhase(
                    package: package,
                    project: xcodeProject,
                    files: fileSet.targetFiles,
                    scratchPath: runScratch(for: root),
                    resolutionAllowed: !options.noFix,
                    toolchain: toolchain,
                    runner: runner,
                )
                do {
                    linkedPackageRoots = try phase.inputRoots
                }
                catch {
                    /* The types record says why, on every run that builds. */
                    return nil
                }
                pins = RunInputs.pinsRead(by: phase)
            }
            return RunInputs.record(
                package: package,
                fileSet: fileSet,
                linkedPackageRoots: linkedPackageRoots,
                pins: pins,
                boundary: repositoryRoot(of: root),
                settingsFiles: options.settingsFilesNamed,
                toolchainExecutable: (try? SerializedDiagnosticsReader.toolchainLibraryPath(runner: runner))
                    .map(RunInputs.toolchainExecutable(libraryPath:)),
            )
        }
        /* The inputs record taken while the types phase's in-process check ran, kept only when that check answered. */
        var preparedInputs: InputsRecord?
        func finish(complete: Bool) throws -> Int32 {
            if let inputs = preparedInputs ?? inputsRecord() {
                try writer.write(inputs)
            }
            return try writer.finish(complete: complete)
        }

        var complete = true

        /* Parsing is the fix phase's first step: it is what the fixers and the formatter would rewrite. */
        let fixStart = Date()
        /* Written after `project` and before the first `phase`, as the contract places them, so the driver can name every file nothing checked. */
        func writeUnreadable(_ crash: LintRecord.Crash) throws {
            complete = false
            try writer.write(UnreadableRecord(file: crash.file, error: crash.error))
        }
        var parsed = try await SourceParser().parse(scope.files, unreadable: writeUnreadable)
        for error in parsed.parseErrors {
            try writer.write(error)
        }
        let filesThatDoNotParse = Set(parsed.parseErrors.map(\.file)).count
        /* What the fixer's last walk found in each file whose final text is the text it walked, by path, so lint need not walk it again. */
        var reusableFindings: [String: [String: [FindingRecord]]] = [:]
        var nothingRewritten = false

        /*
         The rules' verdicts the last runs kept (`LintVerdictCache`), read by the fixer, which need not walk a file whose
         kept verdict proposes no fix, and by lint. None under `--no-cache`, in a run that runs no rule, or when
         cohere-swift cannot read its own executable to key them by.
         */
        let enabledFileRules = fileRules.map(\.name).filter { configuration.severity(of: $0) != .off }
        let enabledTypedRules = RuleRegistry.typedRules.map(\.name).filter { configuration.severity(of: $0) != .off }
        let lintCache: LintVerdictCache? =
            options.noCache || filesThatDoNotParse > 0 || !(options.proposeFixes || options.runLint)
            ? nil
            : LintVerdictCache.executableIdentity.map { executable in
                LintVerdictCache(
                    scratchPath: runScratch(for: root),
                    context: LintVerdictCache.context(
                        executable: executable,
                        ruleSet: LintVerdictCache.ruleSet(
                            fileRules: enabledFileRules,
                            typedRules: enabledTypedRules,
                            options: configuration.options,
                        ),
                    ),
                    enabledFileRules: enabledFileRules,
                )
            }
        /* Each file's key for those verdicts, by path, for the text it has now; a file the fix phase rewrites is keyed again. */
        var lintKeys = lintCache == nil ? [:] : LintVerdictCache.fileKeys(of: parsed.files)

        /* Whether the package holds plugins of ours and no other target that compiles anything, its local packages counted. */
        let holdsPluginsAlone =
            !fileSet.plugins.isEmpty
            && package.allPackages.flatMap(\.targets).allSatisfy {
                PluginTypesPhase.kindsWithoutArguments.contains($0.kind)
            }

        /*
         The types phase begun (`TypesPhase.start()`): the package's snapshot taken and its in-process check of a body-only
         edit started, and beside it each plugin of ours checked as SwiftPM compiles it (`PluginTypesPhase`) and each
         standalone script checked alone, as `swift <file>` runs it (`ScriptTypesPhase`), unless the run is serial. The
         package is checked whole, whatever the scope: a change in one file changes what the rest of its module means.
         */
        func beginTypes() -> TypesBegun {
            var begun = TypesBegun()
            /*
             A scripts-only root has no target, an Xcode root is checked by its own phase, and a package of plugins alone
             gives its build server nothing to list, which reads as a server that failed.
             */
            if package.projectKind != .scripts, xcodeProject == nil, !holdsPluginsAlone {
                var typesPhase = TypesPhase(
                    package: package,
                    files: fileSet.targetFiles,
                    scratchPath: runScratch(for: root),
                    resolutionAllowed: !options.noFix,
                    toolchain: toolchain,
                    runner: runner,
                )
                typesPhase.parsed = Dictionary(
                    parsed.files.map { ($0.url.path, $0.tree) },
                    uniquingKeysWith: { first, _ in first },
                )
                typesPhase.filesNotBuilt = fileSet.filesNotBuilt
                begun.package = (typesPhase, typesPhase.start())
            }
            if overlapsPhases, let plugins = pluginTypesPhase() {
                begun.plugins = BackgroundWork(label: "cohere-swift.types.plugins") { try plugins.run() }
            }
            if overlapsPhases, let scripts = scriptTypesPhase() {
                begun.scripts = BackgroundWork(label: "cohere-swift.types.scripts") { try scripts.run() }
            }
            return begun
        }
        /* The plugins' check, nil when the package and its local packages of ours hold none. */
        func pluginTypesPhase() -> PluginTypesPhase? {
            guard !fileSet.plugins.isEmpty else { return nil }
            return PluginTypesPhase(
                plugins: fileSet.plugins,
                package: package,
                scratchPath: runScratch(for: root),
                runner: runner,
            )
        }
        /* The standalone scripts' check, nil when the root holds none. */
        func scriptTypesPhase() -> ScriptTypesPhase? {
            guard !fileSet.scripts.isEmpty else { return nil }
            return ScriptTypesPhase(
                scripts: fileSet.scripts,
                scratchPath: runScratch(for: root),
                workingDirectory: root,
                runner: runner,
            )
        }

        /*
         The types phase begun, run to its end: the package's check, then the plugins' and the scripts', their findings and
         files added to the package's, so one types record covers every file of ours. The two, when they ran beside, are
         waited for whatever the package's did, so nothing they do outlives the phase.
         */
        func build(_ begun: TypesBegun) throws -> TypesPhase.Result {
            defer { begun.waitForSeparateChecks() }
            var targets: TypesPhase.Result
            if let checking = begun.package {
                targets = try checking.phase.run(after: checking.start)
            }
            else if let xcodeProject {
                targets = try XcodeTypesPhase(
                    package: package,
                    project: xcodeProject,
                    files: fileSet.targetFiles,
                    scratchPath: runScratch(for: root),
                    resolutionAllowed: !options.noFix,
                    toolchain: toolchain,
                    runner: runner,
                )
                .run()
            }
            else {
                /* No target a build server could check, so no package or Xcode check: only plugins, or only scripts. */
                targets = SeparateCheck.noTargets(
                    because: holdsPluginsAlone ? PluginTypesPhase.noTargets : ScriptTypesPhase.noTargets
                )
            }
            if let plugins = try begun.plugins?.value() ?? pluginTypesPhase()?.run() {
                targets = SeparateCheck.adding(plugins, count: fileSet.plugins.count, to: targets)
            }
            if let scripts = try begun.scripts?.value() ?? scriptTypesPhase()?.run() {
                targets = SeparateCheck.adding(scripts, count: fileSet.scripts.count, to: targets)
            }
            return targets
        }

        /*
         Begun now when the fix phase writes nothing, so the in-process check runs beside it; otherwise after the fix
         phase wrote, since the check reads the edited files' text as it will stand. Never in a run that does not reach it.
         */
        let typesBegunEarly =
            overlapsPhases && options.runTypes && !options.mutate && filesThatDoNotParse == 0 ? beginTypes() : nil

        if !options.runFix {
            try writer.write(PhaseRecord(name: .fix, outcome: .skipped, detail: "not requested"))
        }
        else if filesThatDoNotParse > 0 {
            /* Nothing is rewritten in a run where any file does not parse: the bail below says why, and the fix line says nothing moved. */
            try writer.write(
                fixRecord(
                    scope: scope,
                    considered: parsed.files.count,
                    rewritten: [],
                    fixesApplied: 0,
                    refusals: [:],
                    reformatted: 0,
                    notFormatted: ["a file in scope does not parse, so nothing was rewritten": parsed.files.count],
                    notWritten: [],
                    formattingNotChecked: nil,
                )
            )
            try writer.write(
                PhaseRecord(name: .fix, outcome: .ran, elapsedMilliseconds: Self.milliseconds(since: fixStart))
            )
        }
        else {
            /*
             Fixers first, then the formatter over the fixed text, so the formatter has the last word on layout
             and a fixer's output is always formatted. Under `--no-fix` nothing is fixed: the fixable findings
             surface in lint, and the formatter is asked only what it would change. `--format-only` proposes no
             fix, so the formatter alone runs; `--no-format` leaves the formatter out, so the fixers alone do.
             */
            var fixesApplied = 0
            var refusals: [String: Int] = [:]
            var toFormat = parsed.files
            var fixerFindings: [String: [String: [FindingRecord]]] = [:]
            var fixedByFile: [String: [String: Int]] = [:]
            if options.proposeFixes {
                let fixer = FileFixer(configuration: configuration, rules: fileRules, maximumPasses: options.fixPasses)
                /* Each file is fixed on its own, so the files are fixed side by side; results are gathered back in input order. */
                let files = parsed.files
                let keys = lintKeys
                let results = await withTaskGroup(of: (Int, FileFixer.Result).self) { group in
                    for (index, file) in files.enumerated() {
                        group.addTask {
                            /*
                             A kept verdict for these bytes that proposes no fix is what the fixer's one pass would find:
                             it would apply nothing and stop. So the file is left as it is, and lint reads the verdict.
                             */
                            if let key = keys[file.url.path],
                                let kept = lintCache?.fileVerdict(path: file.url.path, key: key),
                                FixApplier.proposals(from: kept.fileRules.values.flatMap(\.self)).isEmpty
                            {
                                return (
                                    index,
                                    FileFixer.Result(
                                        file: file,
                                        applied: 0,
                                        appliedByRule: [:],
                                        refusalsByReason: [:],
                                        findingsOfFinalText: nil,
                                    ),
                                )
                            }
                            return (index, fixer.fix(file))
                        }
                    }
                    var collected = [FileFixer.Result?](repeating: nil, count: files.count)
                    for await (index, result) in group {
                        collected[index] = result
                    }
                    return collected
                }
                toFormat = zip(files, results).map { file, result in
                    guard let result else { return file }
                    fixesApplied += result.applied
                    if !result.appliedByRule.isEmpty {
                        fixedByFile[file.url.path] = result.appliedByRule
                    }
                    refusals.merge(result.refusalsByReason, uniquingKeysWith: +)
                    if let found = result.findingsOfFinalText {
                        fixerFindings[file.url.path] = found
                    }
                    return result.file
                }
            }
            let originals = Dictionary(
                parsed.files.map { ($0.url.path, $0.source) },
                uniquingKeysWith: { first, _ in first },
            )
            /*
             A run that writes is handed the formatted text. `--no-fix` asks only the verdict. Either way each verdict
             is kept in the package's scratch for the next run (`FormatVerdictCache`), and a file the store holds as
             formatted for its bytes is not formatted again, unless the fixer just moved them, since the formatter
             has the last word on every fix, or the run asked for `--format-all`. Under `--no-cache` nothing is read
             or kept.
             */
            let formatting: FormatPhase.Result
            if !options.runFormat || formattingNotChecked != nil {
                formatting = FormatPhase.Result(outcomes: toFormat.map { (file: $0, outcome: .unchanged) })
            }
            else if options.mutate {
                formatting = await FormatPhase().run(
                    toFormat,
                    fixed: Set(toFormat.filter { $0.source != originals[$0.url.path] }.map(\.url.path)),
                    everyFile: options.formatAll,
                    scratchPath: options.noCache ? nil : runScratch(for: root),
                )
            }
            else {
                formatting = await FormatPhase().check(
                    toFormat,
                    scratchPath: options.noCache ? nil : runScratch(for: root),
                )
            }
            var rewritten: [FileSet.OwnedFile] = []
            var changedFiles: [FixRecord.ChangedFile] = []
            var reformatted = 0
            var notFormatted: [String: Int] = [:]
            if let formattingNotChecked, !toFormat.isEmpty {
                notFormatted[formattingNotChecked] = toFormat.count
            }
            var notWritten: [FixRecord.NotWrittenFile] = []
            /*
             The root with every link resolved, which no file the phase writes may lie outside (#723rzxm). A root that
             does not resolve is taken as given, which can only refuse more: no real path lies below a path with a link
             in it.
             */
            let realRoot = SourceWrite.realPath(of: root) ?? root.standardizedFileURL.path
            /*
             A file the phase does not write, under `--no-fix` or outside the root, is reported as what formatting would
             change: one finding per file, at the first line that moves.
             */
            func notFormattedFinding(_ file: ParsedFile, line: Int) -> FindingRecord {
                FindingRecord(
                    source: .format,
                    file: file.url.path,
                    line: line,
                    column: 1,
                    severity: .error,
                    rule: "cohere-swift/consistency-require-formatting",
                    messageId: "notFormatted",
                    message: "not in the standard format; a run without --no-fix rewrites it",
                )
            }
            for (file, outcome) in formatting.outcomes {
                var final = file.source
                var formattedHere = false
                switch outcome {
                    case .unchanged:
                        break
                    case let .changed(formatted):
                        final = formatted
                        formattedHere = true
                    case let .wouldChange(line):
                        try writer.write(notFormattedFinding(file, line: line))
                    case let .failed(reason):
                        notFormatted["the formatter failed: \(reason)", default: 0] += 1
                        complete = false
                }
                /* Where the one write of a file whose text moved would go; nil for a file the run leaves as it is. */
                let destination =
                    options.mutate && final != originals[file.url.path]
                    ? SourceWrite.destination(of: file.url, root: realRoot) : nil
                /*
                 A file reached through a link to outside the root is checked as `--no-fix` checks it and never
                 written: none of its fixes landed, lint walks the text on disk, so the findings they would have fixed
                 report, and the formatter's verdict on that text is a finding. It is named, and the run is incomplete.
                 */
                if case let .outside(realPath) = destination {
                    notWritten.append(FixRecord.NotWrittenFile(file: file.url.path, realPath: realPath))
                    complete = false
                    fixesApplied -= (fixedByFile[file.url.path] ?? [:]).values.reduce(0, +)
                    if options.runFormat, formattingNotChecked == nil, let original = originals[file.url.path],
                        case let .changed(formatted) = FormatPhase.format(
                            source: original,
                            url: file.url,
                            configuration: StandardSwiftFormat.configuration,
                        )
                    {
                        try writer.write(
                            notFormattedFinding(file, line: FormatPhase.firstDifferingLine(original, formatted))
                        )
                    }
                    continue
                }
                /*
                 One write per file, of the fixed and formatted text, and only when it differs from what was read. A file
                 somebody saved since it was read keeps what they saved (#8x4e32d): none of its fixes landed, so it is a
                 finding that fails the run, and it is parsed again below, so lint reads the text it holds now.
                 */
                if case let .inside(realPath) = destination, let original = originals[file.url.path] {
                    do {
                        try SourceWrite.write(final, over: original, toRealPath: realPath)
                    }
                    catch is SourceWrite.ChangedFile {
                        fixesApplied -= (fixedByFile[file.url.path] ?? [:]).values.reduce(0, +)
                        rewritten.append(Self.ownedFile(file))
                        try writer.write(Self.leftAsSavedFinding(file))
                        continue
                    }
                }
                if formattedHere {
                    reformatted += 1
                }
                /* The fixer walked exactly this text when the formatter left it as the fixer did, so its findings are lint's. */
                if final == file.source, let found = fixerFindings[file.url.path] {
                    reusableFindings[file.url.path] = found
                }
                if case .inside = destination {
                    changedFiles.append(
                        FixRecord.ChangedFile(
                            file: file.url.path,
                            fixedBy: fixedByFile[file.url.path] ?? [:],
                            formatted: formattedHere,
                        )
                    )
                    rewritten.append(Self.ownedFile(file))
                }
            }
            /*
             Rewritten files are parsed again, so lint reads the text that is on disk now rather than the text that was.
             One that cannot be read back leaves the run, named as a file nothing checked: its old text is no longer
             what it holds. No phase is recorded yet, so its record still stands where the contract places it.
             */
            if !rewritten.isEmpty {
                var unreadPaths: Set<String> = []
                let reparsed = try await SourceParser().parse(
                    rewritten,
                    unreadable: { crash in
                        unreadPaths.insert(crash.file)
                        try writeUnreadable(crash)
                    },
                )
                let replacements = Dictionary(
                    reparsed.files.map { ($0.url.path, $0) },
                    uniquingKeysWith: { first, _ in first },
                )
                /* A file left as saved is somebody's text and not ours, so it may no longer parse. */
                for error in reparsed.parseErrors {
                    try writer.write(error)
                }
                parsed.files = parsed.files.compactMap {
                    replacements[$0.url.path] ?? (unreadPaths.contains($0.url.path) ? nil : $0)
                }
                if lintCache != nil {
                    lintKeys.merge(LintVerdictCache.fileKeys(of: reparsed.files)) { _, rekeyed in rekeyed }
                }
            }
            nothingRewritten = rewritten.isEmpty
            try writer.write(
                fixRecord(
                    scope: scope,
                    considered: parsed.files.count,
                    rewritten: changedFiles,
                    fixesApplied: fixesApplied,
                    refusals: refusals,
                    reformatted: reformatted,
                    notFormatted: notFormatted,
                    notWritten: notWritten.sorted { $0.file < $1.file },
                    formattingNotChecked: formattingNotChecked,
                )
            )
            try writer.write(
                PhaseRecord(name: .fix, outcome: .ran, elapsedMilliseconds: Self.milliseconds(since: fixStart))
            )
        }

        if filesThatDoNotParse > 0 {
            let reason =
                "parsing bailed: \(filesThatDoNotParse) files do not parse, and checking a tree the parser could not read reports nonsense"
            try writer.write(
                PhaseRecord(
                    name: .types,
                    outcome: options.runTypes ? .notReached : .skipped,
                    detail: options.runTypes ? reason : "not requested",
                )
            )
            try writer.write(
                PhaseRecord(
                    name: .lint,
                    outcome: options.runLint ? .notReached : .skipped,
                    detail: options.runLint ? reason : "not requested",
                )
            )
            try writer.write(unusedPhase(notReached: reason))
            return try finish(complete: false)
        }

        /*
         The file rules' verdict kept for each file's final text, by path, for the files the fixer's walk does not
         already answer, and for every kept file which typed rules apply, which the same bytes decide.
         */
        var replayedFileRules: [String: [String: [FindingRecord]]] = [:]
        var knownTypedRules: [String: [String]] = [:]
        if let lintCache {
            for file in parsed.files {
                guard let key = lintKeys[file.url.path],
                    let kept = lintCache.fileVerdict(path: file.url.path, key: key)
                else { continue }
                knownTypedRules[file.url.path] = kept.typedRules
                if reusableFindings[file.url.path] == nil {
                    replayedFileRules[file.url.path] = kept.fileRules
                }
            }
        }
        let typedRulesByName = Dictionary(
            RuleRegistry.typedRules.map { ($0.name, $0) },
            uniquingKeysWith: { first, _ in first },
        )
        /* The enabled typed rules that apply to a file: as kept for its bytes, or asked of each rule. */
        func typedRulesApplying(to file: ParsedFile) -> [String] {
            knownTypedRules[file.url.path]
                ?? enabledTypedRules.filter { typedRulesByName[$0]?.applies(to: file) ?? false }
        }

        /*
         What lint's typed rules read names through: which enabled typed rules apply to each file, the files any applies
         to, and where their names are looked up. The names the types phase's in-process check gave are added once it
         answered, so this can be settled while it runs.
         */
        func typedLintContext() -> TypedLintContext {
            var typedRules: [String: [String]] = [:]
            for file in parsed.files {
                typedRules[file.url.path] = typedRulesApplying(to: file)
            }
            var symbolProvider = SymbolProvider(
                layouts: Self.symbolLayouts(package: package, scratch: runScratch(for: root)),
                runner: runner,
            )
            /* Opened once, for the modules of ours the index names and for the names it gives. */
            let stores = SymbolProvider.openStores(layouts: symbolProvider.layouts, runner: runner)
            symbolProvider.stores = stores
            let owned = OwnedModules.read(
                package: package,
                fileSet: fileSet,
                layouts: symbolProvider.layouts,
                stores: stores,
            )
            symbolProvider.ownedModules = owned.names
            symbolProvider.ownershipUnknown = owned.unknown
            return TypedLintContext(
                typedRules: typedRules,
                typedCandidates: parsed.files.filter { !(typedRules[$0.url.path] ?? []).isEmpty },
                symbolProvider: symbolProvider,
            )
        }
        /* The typed key of a file under a record: its own key, the record, and the modules the package owns. */
        func typedKey(_ path: String, _ record: IndexStore.FreshRecord.Identity, ownedModules: Set<String>) -> String? {
            lintKeys[path].map {
                LintVerdictCache.typedKey(fileKey: $0, record: record, ownedModules: ownedModules)
            }
        }
        /* What the index says of the typed candidates, each file whose typed verdict is kept under the record a read would answer from left unread. */
        func indexed(_ context: TypedLintContext) -> SymbolProvider.Indexed? {
            context.symbolProvider.indexed(for: context.typedCandidates) { file, record in
                guard let lintCache,
                    let key = typedKey(file.url.path, record, ownedModules: context.symbolProvider.ownedModules)
                else { return false }
                return lintCache.typedVerdict(path: file.url.path, key: key) != nil
            }
        }

        var typeErrors = 0
        var lintBuildFailure: String?
        /* Under `--lint`, the files the typed rules leave alone since code of ours does not type-check (`TypeErrorReach`). */
        var reachedByTypeErrors: Set<String> = []
        /* The names the types phase's in-process check recorded, handed to lint so it never checks those files again. */
        var answeredSymbols: [String: FileSymbols] = [:]
        /* The files the compiler examined this run, which lint's record never counts as replayed (`TypesPhase.Result.checked`). */
        var typesChecked = Set<String>()
        /* Lint's typed context and its reads of the index, taken while the in-process check ran and kept only if it answered. */
        var prefetched: (context: TypedLintContext, indexed: SymbolProvider.Indexed?)?
        if !options.runTypes {
            /*
             A typed rule reads what names resolve to from the build's index and compile commands, so a `--lint` run
             whose typed rules apply to a file still builds, the way TypeScript's lint still loads the checker. What
             the compiler said is not this run's to report, only which files it leaves the typed rules unable to judge,
             and the build is skipped when no input changed since the last one. Without it, a tree no run had built
             marked every such file crashed (@ahra_os_presence_motion, 2026-11-05: 1,251 files at ahraos-presence's
             root under `--lint --no-fix`).
             */
            let typedRulesApply = parsed.files.contains { !typedRulesApplying(to: $0).isEmpty }
            if options.runLint && typedRulesApply {
                do {
                    /* A build that failed after compiling something is said by a `buildFailed` finding rather than thrown. */
                    let types = try build(beginTypes())
                    lintBuildFailure = types.findings.first { $0.messageId == "buildFailed" }?.message
                    answeredSymbols = types.symbols
                    typesChecked = types.checked
                    reachedByTypeErrors = await filesReached(
                        byErrorsIn: types.findings,
                        fileSet: fileSet,
                        parsed: parsed.files,
                    )
                }
                catch let failure as TypesPhase.TypesFailure {
                    /* Lint still runs: the rules that need no build judge every file, and each file the typed rules cannot judge says this build is why. */
                    lintBuildFailure = failure.description
                }
            }
            /* Exactly `not requested`, the one detail the contract reads as nobody asking: the build is lint's input, not a types phase. */
            try writer.write(PhaseRecord(name: .types, outcome: .skipped, detail: "not requested"))
        }
        else {
            let begun = typesBegunEarly ?? beginTypes()
            /*
             While the in-process check runs, the reads that need nothing it answers: what the inputs record names, and,
             once the plugins' and scripts' checks stopped writing into their indexes, lint's reads of the index. Each is kept only when
             that check answered: a whole check after it writes the stores these reads describe, and may resolve
             packages into the tree.
             */
            if overlapsPhases, begun.package?.start.bodiesOnly != nil {
                preparedInputs = inputsRecord()
                if options.runLint {
                    begun.waitForSeparateChecks()
                    let context = typedLintContext()
                    prefetched = (context, indexed(context))
                }
            }
            let types = try build(begun)
            if !begun.answeredInProcess {
                preparedInputs = nil
                prefetched = nil
            }
            answeredSymbols = types.symbols
            typesChecked = types.checked
            for finding in types.findings {
                try writer.write(finding)
            }
            /* Why the scratch was started clean, or why it could not be, before what the check did. */
            var typesRecord = types.record
            if let recordWords = scratchClaim?.recordWords {
                typesRecord.build = "\(recordWords); \(typesRecord.build)"
            }
            try writer.write(typesRecord)
            try writer.write(
                PhaseRecord(name: .types, outcome: .ran, elapsedMilliseconds: types.record.elapsedMilliseconds)
            )
            if !types.record.filesWithoutRecord.isEmpty {
                complete = false
            }
            typeErrors = types.findings.filter { $0.severity == .error }.count
            /*
             A check that never started found no type error in any file, so lint is not kept from judging them
             (#4txsasr): the rules that need no build judge every file, and each file the typed rules cannot judge
             says the failed check is why, as under `--lint`.
             */
            if let notStarted = types.notStarted {
                typeErrors -= 1
                lintBuildFailure = notStarted
            }
        }

        if typeErrors > 0 && options.runLint {
            try writer.write(
                PhaseRecord(
                    name: .lint,
                    outcome: .notReached,
                    detail: "types bailed: \(typeErrors) type errors — lint findings against wrong semantics are noise",
                )
            )
            try writer.write(
                unusedPhase(
                    notReached:
                        "types bailed: \(typeErrors) type errors, and the index of a package that does not compile is not the package"
                )
            )
            return try finish(complete: false)
        }

        if !options.runLint {
            try writer.write(PhaseRecord(name: .lint, outcome: .skipped, detail: "not requested"))
        }
        else {
            let lintStart = Date()
            var linter = Linter(configuration: configuration, fileRules: fileRules)
            linter.typedRules = RuleRegistry.typedRules
            let context = prefetched?.context ?? typedLintContext()
            var symbolProvider = context.symbolProvider
            symbolProvider.answered = answeredSymbols
            let keys = lintKeys
            /* A file code that does not type-check reaches is never looked up, so no verdict on it is read from the store or kept, though the index may still describe it. */
            var judgedContext = context
            judgedContext.typedCandidates.removeAll { reachedByTypeErrors.contains($0.url.path) }
            linter.notJudged = Dictionary(
                reachedByTypeErrors.map { ($0, LintRecord.NotJudged.typeError) },
                uniquingKeysWith: { first, _ in first },
            )
            linter.symbols = symbolProvider.symbols(
                for: judgedContext.typedCandidates,
                from: prefetched.map(\.indexed) ?? indexed(judgedContext),
            )
            var typedReplayed: [String: [String: [FindingRecord]]] = [:]
            for (path, record) in linter.symbols.replayed {
                if let key = typedKey(path, record, ownedModules: context.symbolProvider.ownedModules),
                    let kept = lintCache?.typedVerdict(path: path, key: key)
                {
                    typedReplayed[path] = kept
                }
            }
            /*
             A file only the check could have described, in a run whose check did not finish: that is why, and nothing
             crashed. A target that waited on one with a type error is never compiled, so its files are such too.
             */
            if let reason = lintBuildFailure.map(LintRecord.NotJudged.checkFailed)
                ?? (reachedByTypeErrors.isEmpty ? nil : LintRecord.NotJudged.typeError)
            {
                for path in linter.symbols.undescribed {
                    linter.symbols.unavailable[path] = nil
                    linter.notJudged[path] = reason
                }
            }
            if let lintBuildFailure {
                linter.symbols.unavailable = linter.symbols.unavailable.mapValues {
                    "\($0), since the check this run made for the typed rules failed: \(lintBuildFailure)"
                }
            }
            /*
             At an Xcode root, Xcode's own answer for each target's toolchain settings, which only the toolchain rules
             read, so it is asked for here, when one of them is enabled. Its time is in the lint phase's elapsed. Asked
             after the build, it finds the packages that build resolved, and a run whose types bailed never asks.
             */
            var judged = package
            if let loaded = xcodeProject,
                RuleRegistry.packageRules.contains(where: { configuration.severity(of: $0.name) != .off })
            {
                judged = toolchainSettingsRead(
                    into: package,
                    project: loaded,
                    fileSet: fileSet,
                    root: root,
                    toolchain: toolchain,
                )
            }
            let lint = await linter.run(
                package: judged,
                manifests: await manifests(of: package),
                files: parsed.files,
                reusable: reusableFindings.merging(replayedFileRules) { walked, _ in walked },
                typedReplayed: typedReplayed,
                typedRules: context.typedRules,
            )
            for finding in lint.findings {
                try writer.write(finding)
            }
            /* A file is replayed when the store answered for every rule that judged it: its file rules, and its typed rules if any apply. */
            let filesReplayed = parsed.files.filter { file in
                replayedFileRules[file.url.path] != nil
                    && ((context.typedRules[file.url.path] ?? []).isEmpty || typedReplayed[file.url.path] != nil)
            }
            if let lintCache {
                /* A typed verdict is kept under the record it was read from or replayed under; one sourcekitd gave has none. */
                var typedKeys: [String: String] = [:]
                for (path, record) in linter.symbols.records.merging(
                    linter.symbols.replayed,
                    uniquingKeysWith: { read, _ in read },
                ) {
                    typedKeys[path] = typedKey(path, record, ownedModules: context.symbolProvider.ownedModules)
                }
                lintCache.store(
                    lintCache.entries(
                        of: parsed.files,
                        verdicts: lint.verdicts,
                        keys: keys,
                        replayed: Set(filesReplayed.map(\.url.path)),
                        typedKeys: typedKeys,
                    )
                )
            }
            /*
             Reported as reused only when every file's findings came from the fix phase and nothing was rewritten,
             because that is what the driver's line says. A run that reused some files and walked others
             still saves the walk, and says it ran.
             */
            let reusedEverything =
                nothingRewritten && context.typedCandidates.isEmpty && !parsed.files.isEmpty
                && parsed.files.allSatisfy { reusableFindings[$0.url.path] != nil }
            var record = lint.record
            record.elapsedMilliseconds = Self.milliseconds(since: lintStart)
            record.reusedFrom = reusedEverything ? "fix" : ""
            /*
             Counted replayed only when no phase examined the file this run: a file the compiler checked again is
             checked, whatever lint replayed for it, since the driver's footer reads this count as the files the
             cache answered for (#se9msvb).
             */
            record.filesReplayed =
                filesReplayed.filter { !typesChecked.contains($0.url.resolvingSymlinksInPath().path) }.count
            try writer.write(record)
            try writer.write(
                reusedEverything
                    ? PhaseRecord(
                        name: .lint,
                        outcome: .reused,
                        elapsedMilliseconds: record.elapsedMilliseconds,
                        detail: "the fix phase's walk (nothing was rewritten)",
                    )
                    : PhaseRecord(name: .lint, outcome: .ran, elapsedMilliseconds: record.elapsedMilliseconds)
            )
            if !record.crashes.isEmpty || record.notJudged != nil {
                complete = false
            }
        }

        if options.unused {
            try await runUnused(package: package, root: root, fileSet: fileSet, parsed: parsed.files)
        }
        else {
            try writer.write(PhaseRecord(name: .unused, outcome: .skipped, detail: Self.unusedNotRequested))
        }
        return try finish(complete: complete)
    }

    static let unusedNotRequested = "not requested — this is a report, ask for it with --unused"

    /*
     The files of ours the typed rules leave alone when these findings of the check hold a type error (`TypeErrorReach`),
     none when they hold none. The files out of scope are parsed for it, since one may be broken, or a step on the way
     from one. One that cannot be read may be either, so then every file is left alone.
     */
    private func filesReached(
        byErrorsIn findings: [FindingRecord],
        fileSet: FileSet,
        parsed: [ParsedFile],
    ) async -> Set<String> {
        let erring = Set(findings.filter { $0.severity == .error }.map(\.file))
        let broken = Set(
            fileSet.owned.map(\.url).filter { erring.contains($0.resolvingSymlinksInPath().path) }.map(\.path)
        )
        guard !broken.isEmpty else { return [] }
        let inScope = Set(parsed.map(\.url.path))
        var everyFileWasRead = true
        let others = await SourceParser().parse(
            fileSet.owned.filter { !inScope.contains($0.url.path) },
            unreadable: { _ in everyFileWasRead = false },
        )
        guard everyFileWasRead else { return Set(fileSet.owned.map(\.url.path)) }
        return TypeErrorReach.files(broken: broken, among: parsed + others.files)
    }

    /*
     The run's project: SwiftPM's answer for a package, or an Xcode project read into the same model, with the
     bundle and project file its types phase builds from, or a scripts-only root's model, which nothing is read for.
     */
    private func loadProject(
        root: URL,
        xcodeSource: XcodeProject.Source?,
        scriptsOnly: Bool,
        toolchain: String,
    ) throws -> (package: PackageModel, xcode: XcodeProject.Loaded?) {
        if scriptsOnly {
            return (PackageModel.scriptsOnly(root: root), nil)
        }
        if let xcodeSource {
            let loaded = try XcodeProject.load(
                source: xcodeSource,
                root: root,
                scratchPath: runScratch(for: root),
                runner: runner,
            )
            return (loaded.model, loaded)
        }
        let package = try PackageModel.load(
            root: root,
            scratchPath: runScratch(for: root),
            runner: runner,
            toolchain: toolchain,
        )
        return (package, nil)
    }

    /*
     The model with Xcode's answer for each owned target's toolchain settings (`XcodeBuildSettings`), read through the
     invocation the types phase builds with, so it resolves and writes exactly where that build does, and findings
     about a target point at its line in the project's definition. At an xcodegen root the spec's text goes with it, for
     the edit a finding suggests; a committed project file is never offered one.
     */
    private func toolchainSettingsRead(
        into package: PackageModel,
        project: XcodeProject.Loaded,
        fileSet: FileSet,
        root: URL,
        toolchain: String,
    ) -> PackageModel {
        let phase = XcodeTypesPhase(
            package: package,
            project: project,
            files: fileSet.targetFiles,
            scratchPath: runScratch(for: root),
            resolutionAllowed: !options.noFix,
            toolchain: toolchain,
            runner: runner,
        )
        let definitionText = try? String(contentsOf: project.definition, encoding: .utf8)
        let isSpecification = package.projectKind == .xcodeGen
        let targetLines =
            isSpecification
            ? XcodeGenSpecification(text: definitionText ?? "").targetLines
            : XcodeBuildSettings.targetLines(inProjectFile: definitionText ?? "", targets: project.projectFile.targets)
        return XcodeBuildSettings.read(
            phase: phase,
            definition: project.definition,
            targetLines: targetLines,
            specification: isSpecification ? definitionText : nil,
        )
        .applied(to: package)
    }

    /* The unused phase of a run cut off before it: not reached when it was asked for, not requested otherwise. */
    private func unusedPhase(notReached reason: String) -> PhaseRecord {
        options.unused
            ? PhaseRecord(name: .unused, outcome: .notReached, detail: reason)
            : PhaseRecord(name: .unused, outcome: .skipped, detail: Self.unusedNotRequested)
    }

    /*
     The unused report, over the whole package whatever the scope, since an import or a private declaration is
     used or not by its file alone but the index that answers is the whole build's. It reads the index the types phase just refreshed,
     or the last build's, and a file that index does not describe as it stands is counted as not checked
     rather than guessed at. Its records are a report, not findings: the writer does not count them, so they
     never fail a run, the way the TypeScript unused report never does. An Xcode root's index is its xcodebuild's,
     in the derived data `symbolLayouts` names.
     */
    private func runUnused(package: PackageModel, root: URL, fileSet: FileSet, parsed: [ParsedFile]) async throws {
        let start = Date()
        let stores: [IndexStore]
        let demangler: SwiftDemangler
        do {
            let library = try IndexStore.toolchainLibraryPath(runner: runner)
            stores = Self.symbolLayouts(package: package, scratch: runScratch(for: root)).compactMap {
                try? IndexStore(libraryPath: library, storePath: IndexStore.storePath(layout: $0))
            }
            demangler = try SwiftDemangler.shared(runner: runner)
        }
        catch {
            try writer.write(
                PhaseRecord(
                    name: .unused,
                    outcome: .notReached,
                    detail: "the index store or the demangler could not be loaded: \(error)",
                )
            )
            return
        }
        guard !stores.isEmpty else {
            try writer.write(
                PhaseRecord(
                    name: .unused,
                    outcome: .notReached,
                    detail:
                        "no build has written an index store for this package yet; a run with the types phase writes one",
                )
            )
            return
        }
        /*
         Every file of ours, the out-of-scope ones parsed here: an `@_exported import` anywhere decides what a module
         re-exports. One that cannot be read is unchecked in both reports, and what it may use is not known to either. The
         files no build here compiles are among them, unchecked too, so what only they use is never reported.
         */
        let parsedPaths = Set(parsed.map(\.url.path))
        let missing = fileSet.owned.filter { !parsedPaths.contains($0.url.path) } + fileSet.filesNotBuilt
        var unread: [String: String] = [:]
        let files = parsed + (await SourceParser().parse(missing, unreadable: { unread[$0.file] = $0.error })).files
        let imports = UnusedImports(stores: stores, demangler: demangler).run(files: files, unread: unread)
        var importsSkipped = imports.importsUnknown
        if imports.importsExported > 0 {
            importsSkipped["re-exported with @_exported, which is API"] = imports.importsExported
        }
        try writeReport(
            rule: UnusedImports.ruleName,
            findings: imports.findings,
            filesChecked: imports.filesChecked,
            filesUnchecked: imports.filesUnchecked,
            checked: imports.importsChecked,
            skipped: importsSkipped,
            since: start,
        )
        let declarationsStart = Date()
        var unusedDeclarations = UnusedDeclarations(stores: stores, package: package)
        unusedDeclarations.ownedModules = OwnedModules.read(
            package: package,
            fileSet: fileSet,
            layouts: Self.symbolLayouts(package: package, scratch: runScratch(for: root)),
            stores: stores,
        )
        let declarations = unusedDeclarations.run(files: files, unread: unread)
        try writeReport(
            rule: UnusedDeclarations.ruleName,
            findings: declarations.findings,
            filesChecked: declarations.filesChecked,
            filesUnchecked: declarations.filesUnchecked,
            checked: declarations.declarationsChecked,
            skipped: declarations.skipped,
            since: declarationsStart,
        )
        try writer.write(
            PhaseRecord(name: .unused, outcome: .ran, elapsedMilliseconds: Self.milliseconds(since: start))
        )
    }

    /* One rule's part of the unused report: its records in file order, then the coverage record that counts them. */
    private func writeReport(
        rule: String,
        findings: [(finding: FindingRecord, subject: String)],
        filesChecked: Int,
        filesUnchecked: [String: String],
        checked: Int,
        skipped: [String: Int],
        since start: Date,
    ) throws {
        let ordered = findings.sorted {
            ($0.finding.file, $0.finding.line, $0.finding.column) < (
                $1.finding.file, $1.finding.line, $1.finding.column,
            )
        }
        for found in ordered {
            try writer.write(UnusedRecord(found.finding, subject: found.subject))
        }
        var notChecked: [String: Int] = [:]
        for reason in filesUnchecked.values {
            notChecked[reason, default: 0] += 1
        }
        try writer.write(
            UnusedCoverageRecord(
                rule: rule,
                filesChecked: filesChecked,
                filesNotChecked: notChecked,
                checked: checked,
                skipped: skipped,
                found: ordered.count,
                elapsedMilliseconds: Self.milliseconds(since: start),
            )
        )
    }

    private func projectRecord(
        package: PackageModel,
        fileSet: FileSet,
        scope: FileScope,
        elapsed: Int,
    ) -> ProjectRecord {
        let counts = Dictionary(grouping: fileSet.owned, by: \.targetName).mapValues(\.count)
        /* A script is a file of ours that no target compiles, so it counts among the package's files too, and its own target is listed beside the package's. */
        let scripts = fileSet.scripts
        return ProjectRecord(
            root: package.root.path,
            package: package.name,
            elapsedMilliseconds: elapsed,
            filesInPackage: fileSet.filesInPackage.count + scripts.count,
            filesOurs: fileSet.owned.count,
            filesInScope: scope.files.count,
            scopeDescription: scope.description,
            /* A local package's targets are named `<package>/<target>`, so a reader can tell Presence's own targets from VRMKit's. */
            targets: package.allPackages.flatMap { member in
                member.targets.map { target in
                    let name = member.root == package.root ? target.name : "\(member.name)/\(target.name)"
                    return ProjectRecord.Target(
                        name: name,
                        kind: target.kind,
                        files: counts[target.name] ?? 0,
                        languageMode: target.languageMode,
                    )
                }
            }
                + scripts.map {
                    ProjectRecord.Target(name: $0.targetName, kind: "script", files: 1, languageMode: "6")
                },
            excluded: fileSet.excluded,
            projectKind: package.projectKind.rawValue,
        )
    }

    /* A parsed file as the parser takes it, to be read from disk again. */
    private static func ownedFile(_ file: ParsedFile) -> FileSet.OwnedFile {
        var owned = FileSet.OwnedFile(
            url: file.url,
            targetName: file.targetName,
            targetKind: file.targetKind,
            packageRoot: file.packageRoot,
        )
        owned.scriptPlatform = file.scriptPlatform
        return owned
    }

    /* The finding for a file somebody saved while the fix phase worked on it, in the TypeScript run's words. */
    private static func leftAsSavedFinding(_ file: ParsedFile) -> FindingRecord {
        FindingRecord(
            source: .format,
            file: file.url.path,
            line: 1,
            column: 1,
            severity: .error,
            rule: "cohere-swift/fix",
            messageId: "left-as-saved",
            message: "somebody saved this file while this run was fixing it, so it was left as they saved it, "
                + "without this run's changes; run cohere again",
        )
    }

    /*
     The fix line's numbers. Rewrites, fixes and reformats are separate counts, so a run where only the formatter moved
     reads differently from one where a fixer did. `formattingNotChecked` is the `.swift-format` skip, and a
     `--no-format` run names its own choice there whatever else it met, so the footer marks every run that formatted
     nothing by request.
     */
    private func fixRecord(
        scope: FileScope,
        considered: Int,
        rewritten: [FixRecord.ChangedFile],
        fixesApplied: Int,
        refusals: [String: Int],
        reformatted: Int,
        notFormatted: [String: Int],
        notWritten: [FixRecord.NotWrittenFile],
        formattingNotChecked: String?,
    ) -> FixRecord {
        FixRecord(
            filesConsidered: considered,
            filesRewritten: rewritten.count,
            fixesApplied: fixesApplied,
            fixesRefused: refusals.values.reduce(0, +),
            refusalsByReason: refusals,
            filesReformatted: reformatted,
            filesNotFormatted: notFormatted.values.reduce(0, +),
            notFormattedReasons: notFormatted,
            formatScope: !options.runFormat
                ? "none: formatting was left out (--no-format)"
                : formattingNotChecked != nil
                    ? "none: formatting was skipped while a .swift-format is there"
                    : scope.everything ? "every file in the package" : scope.description,
            changedFiles: rewritten,
            notWritten: notWritten,
            formattingNotChecked: options.runFormat ? formattingNotChecked : StandardSwiftFormat.formattingTurnedOff,
        )
    }

    /*
     The top of the git repository holding the package, or the package itself outside git: the highest
     directory a leftover `.swift-format` is looked for in. Found by the `.git` on disk, the same walk the file
     set uses.
     */
    private func repositoryRoot(of root: URL) -> URL {
        IgnoreRules.Repository.containing(root)?.root ?? root
    }

    /* The modules of every target this package owns, vendored packages left out, spelled as the compiler spells a module: non-identifier characters made `_`. */
    static func ownedModules(of package: PackageModel) -> Set<String> {
        let owned = package.allPackages.filter { $0.root == package.root || !package.isVendored($0) }
        return Set(
            owned.flatMap(\.targets).map { target in
                String(target.name.map { $0.isLetter || $0.isNumber || $0 == "_" ? $0 : "_" })
            }
        )
    }

    /*
     Every check or build of this package that writes an index store and compile commands: for a package, whatever
     platform it is checked for, the root's scratch and each local package's that the types phase checks for its
     tests; for an Xcode root, the one xcodebuild's derived data, which every target and linked package builds into.
     And for either, the check of the standalone scripts of ours (`ScriptTypesPhase`), and for a package its plugins'
     (`PluginTypesPhase`).
     */
    static func symbolLayouts(package: PackageModel, scratch: URL) -> [BuildLayout] {
        /* The scripts' check, last: its store and commands describe only scripts, so no other file is looked for there first. */
        let scripts = BuildLayout.check(scratchPath: ScriptTypesPhase.scratchPath(in: scratch))
        guard package.projectKind == .swiftPackage else {
            return [.xcode(derivedData: XcodeTypesPhase.derivedData(scratchPath: scratch)), scripts]
        }
        let scratchPaths =
            [scratch]
            + package.localPackages.map {
                scratch.appendingPathComponent("local/\($0.root.lastPathComponent)", isDirectory: true)
            }
        /* The plugins' and the scripts' own checks each describe only their files. */
        let plugins = BuildLayout.check(scratchPath: PluginTypesPhase.scratchPath(in: scratch))
        return scratchPaths.map { .check(scratchPath: $0) } + [plugins, scripts]
    }

    /* Each owned package's manifest, parsed, so package rules can point at the line that would fix them. A manifest that cannot be read is absent, and its findings point at line 1. */
    private func manifests(of package: PackageModel) async -> [String: ParsedFile] {
        /* An Xcode project has no manifest: its package rules read the settings Xcode resolved and point at its definition (`XcodeBuildSettings`). */
        guard package.projectKind == .swiftPackage else { return [:] }
        let owned = package.allPackages.filter { $0.root == package.root || !package.isVendored($0) }
        let files = owned.map {
            FileSet.OwnedFile(
                url: $0.root.appendingPathComponent("Package.swift"),
                targetName: $0.root.path,
                targetKind: "manifest",
                packageRoot: $0.root,
            )
        }
        let result = await SourceParser().parse(
            files,
            unreadable: { _ in
                /* Left out, so its findings point at line 1. */
            },
        )
        return Dictionary(result.files.map { ($0.targetName, $0) }, uniquingKeysWith: { first, _ in first })
    }

    /*
     Where SwiftPM writes when cohere-swift runs it: `swift` in the project's cache directory (`CacheDirectory.of`),
     beside the dispatcher's table (#wb3xz1h). That is the project's folder below the run root's when the driver
     handed one, so a run's every scratch is in one folder that deleting is always a correct answer for (#f2dnhaz), and
     the package's own `.cache/cohere` for a run handed none; a worktree gets its own either way. It is never `.build`,
     so a run never takes the developer's lock. A handed folder is outside the package below the root, and the package's
     own is skipped by the file set's walk by its path (`FileSet.buildScratches`), whatever the project's `.gitignore`
     says, so nothing here is ever read as source. `--no-fix` writes no source file; this cache is cohere's.
     */
    /*
     This run's scratch: its own under `--no-cache`, the project's otherwise, whose parent is made first through
     `CacheDirectory.make`, so the run that creates the project's cache directory leaves it ignoring itself.
     */
    private func runScratch(for root: URL) -> URL {
        if let freshScratch {
            return freshScratch
        }
        let scratch = Self.scratchPath(for: root)
        do {
            try CacheDirectory.make(scratch.deletingLastPathComponent())
        }
        catch {
            /* The scratch's own creation, by whatever writes there first, says why the directory could not be made. */
        }
        return scratch
    }

    public static func scratchPath(
        for root: URL,
        environment: [String: String] = ProcessInfo.processInfo.environment,
    ) -> URL {
        CacheDirectory.of(root: root, environment: environment).appendingPathComponent("swift", isDirectory: true)
    }

    static func milliseconds(since start: Date) -> Int {
        Int((Date().timeIntervalSince(start) * 1000).rounded())
    }
}

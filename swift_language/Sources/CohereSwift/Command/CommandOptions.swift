import Foundation

/*
 The command line, as the driver passes it: `cohere-swift --contract <version> --root <dir> [flags] [paths]`.

 Parsing refuses rather than guesses. An unknown flag, a flag with no Swift meaning yet, or a contract
 version cohere-swift does not speak stops the run before any record is written. A flag accepted and
 ignored produces a run that reads as though it did what was asked.

 Flags are accepted with one dash or two, because Go's flag package (the driver's) treats them
 the same and a user may have typed either.
 */
public struct CommandOptions: Equatable, Sendable {
    /* The command line asked for something cohere-swift cannot do. Exit 2: nothing was checked. */
    public struct UsageFailure: Error, CustomStringConvertible {
        public var description: String
    }

    public var contract: Int?
    public var root: URL?
    public var noFix = false
    public var fixOnly = false
    public var typesOnly = false
    public var lintOnly = false
    /* `--format-all`: every file formatted, no kept verdict read, as TypeScript's flag formats past its record. */
    public var formatAll = false
    /* `--format`, which changes nothing for Swift but is kept so `--no-format` can refuse it by name. */
    public var formatNamed = false
    /* The fix phase narrowed to formatting: no fix proposed, and no other phase, as TypeScript's `--format-only`. */
    public var formatOnly = false
    /* Formatting left out of a bare run, `--fix` or `--no-fix`: fix, type-check and lint only, as TypeScript's `--no-format`. */
    public var noFormat = false
    /* Every phase from source: nothing read from or written to cohere-swift's caches, as TypeScript's `--no-cache`. */
    public var noCache = false
    /* `--settings-source`: the settings file the driver read, which every message about the settings names. */
    public var settingsSource: URL?
    /* `--settings-json`: what the driver read from `settingsSource`, as plain JSON, given only beside it. */
    public var settingsJson: URL?
    /* `--settings-candidate`, repeated: each name the root's settings file may have, unless a file was named. */
    public var settingsCandidates: [URL] = []
    public var fixPasses = 10
    public var singleThreaded = false
    public var listRules = false
    public var listRulesEnabled = false
    public var showVersion = false
    /* Print which packages inside the root a run there checks, and exit: the driver's answer to which nested packages it may skip. */
    public var listCoveredPackages = false
    public var unused = false
    public var paths: [String] = []

    public var runFix: Bool { fixOnly || formatOnly || !anyPhaseNamed }
    public var runTypes: Bool { typesOnly || !anyPhaseNamed }
    public var runLint: Bool { lintOnly || !anyPhaseNamed }
    public var mutate: Bool { runFix && !noFix }
    /* Whether the fix phase asks the rules for fixes: a mutating run that is not `--format-only`. */
    public var proposeFixes: Bool { self.mutate && !formatOnly }
    /* Whether the fix phase formats: every run of it, unless `--no-format`. */
    public var runFormat: Bool { runFix && !noFormat }
    private var anyPhaseNamed: Bool { fixOnly || typesOnly || lintOnly || formatOnly }

    /*
     The settings files a run's verdict was read from, for the inputs record: the source and each candidate, there or
     absent, since a candidate appearing changes what the driver reads. Never the JSON, which the driver may write
     again with the same settings, and whose time moving would stop a replay that nothing real moved.
     */
    var settingsFilesNamed: [URL] {
        (settingsSource.map { [$0] } ?? []) + settingsCandidates
    }

    public init() {}

    public static func parse(_ arguments: [String], workingDirectory: URL) throws -> CommandOptions {
        var options = CommandOptions()
        var remaining = arguments[...]

        func value(for flag: String) throws -> String {
            guard let next = remaining.popFirst() else {
                throw UsageFailure(description: "\(flag) needs a value")
            }
            return next
        }

        while let argument = remaining.popFirst() {
            guard argument.hasPrefix("-"), argument != "-" else {
                options.paths.append(argument)
                continue
            }
            let flag = "--" + argument.drop { $0 == "-" }
            switch flag {
                case "--contract":
                    let spelled = try value(for: flag)
                    guard let version = Int(spelled) else {
                        throw UsageFailure(description: "--contract takes a number, not \(spelled)")
                    }
                    options.contract = version
                case "--root":
                    options.root =
                        URL(fileURLWithPath: try value(for: flag), relativeTo: workingDirectory).standardizedFileURL
                case "--no-fix": options.noFix = true
                case "--fix": options.fixOnly = true
                case "--types": options.typesOnly = true
                case "--lint": options.lintOnly = true
                /* Formatting is on by default for Swift (the contract says why), so the flag is accepted and changes nothing. */
                case "--format": options.formatNamed = true
                case "--format-all": options.formatAll = true
                case "--format-only": options.formatOnly = true
                case "--no-format": options.noFormat = true
                case "--no-cache": options.noCache = true
                case "--settings-source":
                    options.settingsSource =
                        URL(fileURLWithPath: try value(for: flag), relativeTo: workingDirectory).standardizedFileURL
                case "--settings-json":
                    options.settingsJson =
                        URL(fileURLWithPath: try value(for: flag), relativeTo: workingDirectory).standardizedFileURL
                case "--settings-candidate":
                    options.settingsCandidates.append(
                        URL(fileURLWithPath: try value(for: flag), relativeTo: workingDirectory).standardizedFileURL
                    )
                case "--fix-passes":
                    let spelled = try value(for: flag)
                    guard let passes = Int(spelled), passes > 0 else {
                        throw UsageFailure(description: "--fix-passes takes a positive number, not \(spelled)")
                    }
                    options.fixPasses = passes
                case "--single-threaded": options.singleThreaded = true
                case "--rules": options.listRules = true
                case "--rules-enabled": options.listRulesEnabled = true
                case "--version": options.showVersion = true
                case "--covered-packages": options.listCoveredPackages = true
                case "--unused", "--unused-all", "--unused-deep": options.unused = true
                case "--timing", "--explain":
                    throw UsageFailure(
                        description:
                            "\(flag) is not implemented for Swift yet, so the run was refused rather than run without it"
                    )
                case "--tsconfig":
                    throw UsageFailure(
                        description: "--tsconfig names a TypeScript program, and this is a Swift package"
                    )
                default:
                    throw UsageFailure(description: "unknown flag \(argument)")
            }
        }

        /* `--no-format` leaves formatting out, so a flag asking for formatting beside it is a contradiction, as in TypeScript. */
        if options.noFormat {
            for (named, other) in [
                (options.formatNamed, "--format"), (options.formatAll, "--format-all"),
                (options.formatOnly, "--format-only"),
            ] where named {
                throw UsageFailure(
                    description:
                        "--no-format and \(other) contradict each other: --no-format leaves formatting out, and \(other) asks for it"
                )
            }
        }
        /* `--format-only` is formatting alone, so a flag asking for other work beside it is a contradiction, as in TypeScript. */
        if options.formatOnly {
            for (named, other, asks) in [
                (options.fixOnly, "--fix", "applies lint fixes"),
                (options.typesOnly, "--types", "runs the type check"),
                (options.lintOnly, "--lint", "runs the lint rules"),
                (options.unused, "--unused", "runs the unused-code report"),
            ] where named {
                throw UsageFailure(
                    description:
                        "--format-only and \(other) contradict each other: --format-only runs formatting alone, and \(other) \(asks)"
                )
            }
        }
        /* The JSON is what the driver read from the source, so one without the other hands over half the settings. */
        if (options.settingsSource == nil) != (options.settingsJson == nil) {
            throw UsageFailure(
                description:
                    "--settings-source and --settings-json come together: "
                    + "the JSON is what the driver read from the source"
            )
        }
        if options.noFix && options.fixOnly {
            throw UsageFailure(
                description:
                    "--fix and --no-fix contradict each other: --fix runs only the mutating phase, --no-fix mutates nothing"
            )
        }
        if let contract = options.contract, contract != ProgramVersion.contract {
            throw UsageFailure(
                description:
                    "the driver speaks contract \(contract) and cohere-swift speaks contract \(ProgramVersion.contract), so nothing was checked"
            )
        }
        /* The folder the driver hands in the environment is no flag, but a bad one is refused here too, before any record. */
        if let refusal = CacheDirectory.refusal() {
            throw UsageFailure(description: refusal)
        }
        return options
    }
}

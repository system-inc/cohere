/*
 What the rules did, with the population beside the result. A rule that never listened to a file and a
 rule that listened to every file and found nothing produce the same empty finding list, and only the
 coverage fields here tell them apart.
 */
public struct LintRecord: Codable, Equatable, Sendable {
    /* A file a rule could not finish, so nothing that rule would have said about it was said. */
    public struct Crash: Codable, Equatable, Sendable {
        public var file: String
        public var error: String

        public init(file: String, error: String) {
            self.file = file
            self.error = error
        }
    }

    /*
     A file the typed rules did not judge, where nothing of ours failed on it: its code does not type-check, or what they
     read could not be had. Every other rule judged it, so it is still counted in `filesWalked` and as checked. A file is
     here or in `crashes`, never both, and a crash wins, since that is ours to mend.
     */
    public struct NotJudged: Codable, Equatable, Sendable {
        public var file: String
        /*
         Why, a clause that follows "since", for one file or for many: the driver prints it as it came and groups the files
         by it, so it never names the file.
         */
        public var reason: String

        public init(file: String, reason: String) {
            self.file = file
            self.reason = reason
        }

        /* A file with a type error, or one that uses code in such a file (`TypeErrorReach`), under one reason. */
        public static let typeError =
            "the code there, or code it uses, doesn't type-check; `cohere --types` shows why"

        /* A file nothing describes, since the check that would have never started, or failed. `words` are that check's. */
        public static func checkFailed(_ words: String) -> String {
            "the check they need failed: \(oneLine(words))"
        }

        /* A file a rule asked about a module that may be ours. `words` say which target's could not be told (`OwnedModules`). */
        public static func ownershipUnknown(_ words: String) -> String {
            "which modules are the project's own could not be told: \(oneLine(words))"
        }

        private static func oneLine(_ words: String) -> String {
            words.split(whereSeparator: \.isNewline).joined(separator: " / ")
        }
    }

    public var kind = "lint"
    public var findings: Int
    public var rulesRun: Int
    public var filesWalked: Int
    public var nodesVisited: Int
    public var elapsedMilliseconds: Int
    public var reusedFrom: String
    public var rulesSilent: [String]
    public var rulesWatchedAndQuiet: Int
    public var crashes: [Crash]
    /* The files the typed rules did not judge, each with why, or nil, and so absent from the record, when there are none. Any makes the run incomplete. Additive within contract 4 (#qbwphz7). */
    public var notJudged: [NotJudged]?
    public var rulesScopedOff: [String: Int]
    public var rulesNotConfigured: [String]
    public var configurationNote: String
    /*
     Of `filesWalked`, the files whose every rule's verdict was read from `LintVerdictCache` rather than computed this
     run, and that the compiler did not examine this run either (`TypesPhase.Result.checked`), since the driver
     counts them cached. Every file is still counted in `filesWalked` and its findings written, so the coverage line
     reads the same.
     Additive within contract 3 (Contract.md): cohere-swift always writes it, and a stream from a cohere-swift that predates it
     has none, which decodes as nil.
     */
    public var filesReplayed: Int?

    /* The contract spells this field `configNote`, which the Go driver reads; the Swift name is a full word and the wire name stays the contract's. */
    enum CodingKeys: String, CodingKey {
        case kind, findings, rulesRun, filesWalked, nodesVisited, elapsedMilliseconds, reusedFrom, rulesSilent,
            rulesWatchedAndQuiet, crashes, notJudged, rulesScopedOff, rulesNotConfigured, filesReplayed
        case configurationNote = "configNote"
    }

    public init(
        findings: Int,
        rulesRun: Int,
        filesWalked: Int,
        nodesVisited: Int,
        elapsedMilliseconds: Int,
        reusedFrom: String,
        rulesSilent: [String],
        rulesWatchedAndQuiet: Int,
        crashes: [Crash],
        notJudged: [NotJudged]? = nil,
        rulesScopedOff: [String: Int],
        rulesNotConfigured: [String],
        configurationNote: String,
        filesReplayed: Int? = nil,
    ) {
        self.findings = findings
        self.rulesRun = rulesRun
        self.filesWalked = filesWalked
        self.nodesVisited = nodesVisited
        self.elapsedMilliseconds = elapsedMilliseconds
        self.reusedFrom = reusedFrom
        self.rulesSilent = rulesSilent
        self.rulesWatchedAndQuiet = rulesWatchedAndQuiet
        self.crashes = crashes
        self.notJudged = notJudged
        self.rulesScopedOff = rulesScopedOff
        self.rulesNotConfigured = rulesNotConfigured
        self.configurationNote = configurationNote
        self.filesReplayed = filesReplayed
    }
}

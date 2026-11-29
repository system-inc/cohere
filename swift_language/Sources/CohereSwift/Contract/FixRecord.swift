/*
 What the fix and format phase did. The front door fills an `edit.Summary` from it and prints that
 summary's own line, so the Swift and TypeScript fix lines cannot drift apart.

 Formatting keeps its own counts, separate from fixes, because a formatter that declined every file and
 a formatter that found every file already correct otherwise print the same zero.
 */
public struct FixRecord: Codable, Equatable, Sendable {
    /* One file the phase wrote: the fixes that landed in it by rule, and whether the formatter changed it. */
    public struct ChangedFile: Codable, Equatable, Sendable {
        public var file: String
        public var fixedBy: [String: Int]
        public var formatted: Bool

        public init(file: String, fixedBy: [String: Int], formatted: Bool) {
            self.file = file
            self.fixedBy = fixedBy
            self.formatted = formatted
        }
    }

    /* One file the phase would have written and did not: the path as the run reached it, and where it really is. */
    public struct NotWrittenFile: Codable, Equatable, Sendable {
        public var file: String
        public var realPath: String

        public init(file: String, realPath: String) {
            self.file = file
            self.realPath = realPath
        }
    }

    public var kind = "fix"
    public var filesConsidered: Int
    public var filesRewritten: Int
    public var fixesApplied: Int
    public var fixesRefused: Int
    public var refusalsByReason: [String: Int]
    public var filesReformatted: Int
    public var filesNotFormatted: Int
    public var notFormattedReasons: [String: Int]
    public var formatScope: String
    /*
     Every file written, once each, so its length is `filesRewritten`. Additive within contract 3 (Contract.md): cohere-swift
     always writes it, and a stream from a cohere-swift that predates it has none, which decodes as nil.
     */
    public var changedFiles: [ChangedFile]?
    /*
     Every file the phase would have written and did not, since its real path, every link resolved, lies outside the
     run's root (#723rzxm), sorted by file. Additive within contract 3, in cohere-go's shape: cohere-swift always
     writes it, `[]` when there were none, and a stream from a cohere-swift that predates it has none, which decodes as nil.
     */
    public var notWritten: [NotWrittenFile]?
    /*
     Why formatting the run asked for was skipped, so no file was formatted or reported unformatted: today only a
     `.swift-format` at or above the files (#bj5egnw). Absent when nothing was skipped, `--no-format`'s own choice
     included, so a stream from a run without the file is byte for byte what it was. Additive within contract 3: the
     front door names it on the footer as formatting not checked, and reads a stream without it as nothing skipped.
     */
    public var formattingNotChecked: String?

    public init(
        filesConsidered: Int,
        filesRewritten: Int,
        fixesApplied: Int,
        fixesRefused: Int,
        refusalsByReason: [String: Int],
        filesReformatted: Int,
        filesNotFormatted: Int,
        notFormattedReasons: [String: Int],
        formatScope: String,
        changedFiles: [ChangedFile]?,
        notWritten: [NotWrittenFile]?,
        formattingNotChecked: String?,
    ) {
        self.filesConsidered = filesConsidered
        self.filesRewritten = filesRewritten
        self.fixesApplied = fixesApplied
        self.fixesRefused = fixesRefused
        self.refusalsByReason = refusalsByReason
        self.filesReformatted = filesReformatted
        self.filesNotFormatted = filesNotFormatted
        self.notFormattedReasons = notFormattedReasons
        self.formatScope = formatScope
        self.changedFiles = changedFiles
        self.notWritten = notWritten
        self.formattingNotChecked = formattingNotChecked
    }
}

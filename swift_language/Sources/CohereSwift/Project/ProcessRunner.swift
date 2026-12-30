import Foundation

/*
 Runs a tool (`swift`, `xcrun`) and hands back everything it said.

 Output goes to temporary files rather than pipes. A pipe holds about 64 KB, and a process that fills it
 blocks until someone reads; reading only after the process exits then waits forever. `swift package
 describe` on a large package passes that size, and a hang there would look like a slow build rather
 than a bug.
 */
public struct ProcessRunner: Sendable {
    /* What one invocation produced. */
    public struct Result: Sendable {
        public var exitCode: Int32
        public var standardOutput: Data
        public var standardError: String
        /*
         The signal that ended the process, or nil when it exited by itself. Foundation reports a signal's number as the
         exit code too, so only this tells a compiler that crashed with signal 11 from one that exited with status 11.
         */
        public var terminatingSignal: Int32?
        /* How long the process ran, from its launch to its end, or nil for a result no run measured. */
        public var elapsedSeconds: Double?
        /*
         The process identifier of the process the run started, or nil for a result no run produced. A process ended
         from outside is found by it in the system log, which names the pid a signal was sent to.
         */
        public var processIdentifier: Int32?
        /* How the tool stood still, when that is why the run ended it (`StillnessWatch`), or nil when it ended by itself. */
        public var stoodStill: Stillness?

        public var succeeded: Bool { exitCode == 0 && terminatingSignal == nil && stoodStill == nil }
    }

    /* Why a tool could not be run at all, as distinct from running and failing. */
    public struct LaunchFailure: Error, CustomStringConvertible {
        public var command: String
        public var underlying: String

        public var description: String { "could not run \(command): \(underlying)" }
    }

    /*
     The folder the tools this runner starts are handed as `TMPDIR`, which its own output files and a planning run's
     folder (`runInOwnTemporaryDirectory`) go under too. Nil, the tools inherit this process's, and those files go in
     `processTemporaryDirectory`. A test hands a folder it owns, to read what a run left there.
     */
    public var temporaryDirectory: URL?

    /*
     This process's temporary folder: `TMPDIR` when it names one, else Foundation's. Foundation's ignores `TMPDIR` on
     macOS and answers the user's `/var/folders/.../T` whatever it says, and a sandbox that lets a run write only in
     its own folder and hands it that folder as `TMPDIR` (a commit check can) refuses every write there with
     "Operation not permitted", so no tool's output file could be made and a loose script was never checked
     (#mhb1zrj). Everything cohere-swift writes for a moment goes under this, never Foundation's.
     */
    public static let processTemporaryDirectory = temporaryDirectory(environment: ProcessInfo.processInfo.environment)

    /* The temporary folder an environment names, as `processTemporaryDirectory` reads this process's. */
    static func temporaryDirectory(environment: [String: String]) -> URL {
        if let named = environment["TMPDIR"], !named.isEmpty {
            return URL(fileURLWithPath: named, isDirectory: true)
        }
        return FileManager.default.temporaryDirectory
    }

    public init(temporaryDirectory: URL? = nil) {
        self.temporaryDirectory = temporaryDirectory
    }

    /*
     `environment` is added to the environment this process passes on, a name it holds already taking the value given,
     and never replaces it: a tool run without the `PATH` or `DEVELOPER_DIR` it was started with finds another
     toolchain, or none. Empty, and with no `temporaryDirectory`, the tool inherits this process's environment as it is.
     A `TMPDIR` in `environment` is taken over the runner's `temporaryDirectory`.

     A tool given `stillnessLimit` is ended once it and everything it started have done nothing for that many seconds
     (`StillnessWatch`), and the result says so. Without one it is waited for however long it takes.
     */
    public func run(
        _ executable: String,
        _ arguments: [String],
        in directory: URL,
        adding environment: [String: String] = [:],
        stillnessLimit: Double? = nil,
    ) throws -> Result {
        let filesDirectory = temporaryDirectory ?? Self.processTemporaryDirectory
        let identifier = UUID().uuidString
        let outputFile = filesDirectory.appendingPathComponent("cohere-swift-\(identifier).out")
        let errorFile = filesDirectory.appendingPathComponent("cohere-swift-\(identifier).err")
        defer {
            removeTemporaryItem(outputFile)
            removeTemporaryItem(errorFile)
        }

        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/env")
        process.arguments = [executable] + arguments
        process.currentDirectoryURL = directory
        let handed = temporaryDirectory.map { ["TMPDIR": $0.path] } ?? [:]
        let added = handed.merging(environment) { _, given in given }
        if !added.isEmpty {
            process.environment = ProcessInfo.processInfo.environment.merging(added) { _, added in added }
        }
        let launched = Date()
        do {
            try FileWrite.empty(at: outputFile)
            try FileWrite.empty(at: errorFile)
            process.standardOutput = try FileHandle(forWritingTo: outputFile)
            process.standardError = try FileHandle(forWritingTo: errorFile)
            try process.run()
        }
        catch {
            throw LaunchFailure(command: ([executable] + arguments).joined(separator: " "), underlying: "\(error)")
        }
        let processIdentifier = process.processIdentifier
        let watch = stillnessLimit.map { StillnessWatch(over: process, output: [outputFile, errorFile], limit: $0) }
        process.waitUntilExit()
        let stoodStill = watch?.finish()
        let elapsedSeconds = Date().timeIntervalSince(launched)

        /*
         A file that cannot be read back is an error rather than an empty answer: empty output from `swift
         package describe` would read as a package with nothing in it, which would check nothing and say so cleanly.
         */
        let output = try Data(contentsOf: outputFile)
        let errorText = String(decoding: try Data(contentsOf: errorFile), as: UTF8.self)
        return Result(
            exitCode: process.terminationStatus,
            standardOutput: output,
            standardError: errorText,
            terminatingSignal: process.terminationReason == .uncaughtSignal ? process.terminationStatus : nil,
            elapsedSeconds: elapsedSeconds,
            processIdentifier: processIdentifier,
            stoodStill: stoodStill,
        )
    }

    /*
     Runs the Swift driver with a `TMPDIR` of its own: a fresh `cohere-swift-plan-` folder under `temporaryDirectory`,
     removed by a `defer` when the run ends, so also when it fails or throws. The driver makes a
     `TemporaryDirectory.XXXXXX` in its `TMPDIR` and never removes it when it plans (`-driver-print-jobs`) or answers
     `swift --version`, where a plain `-typecheck` and the frontend jobs it plans leave nothing (measured 2026-12-15
     with Swift 6.4.4). The check plans on every run, and about 424,000 of those folders piled up on one Mac, some
     7,000 an hour (#m3rm9ze).
     */
    public func runInOwnTemporaryDirectory(
        _ executable: String,
        _ arguments: [String],
        in directory: URL,
    ) throws -> Result {
        let own = (temporaryDirectory ?? Self.processTemporaryDirectory)
            .appendingPathComponent("cohere-swift-plan-\(UUID().uuidString)", isDirectory: true)
        do {
            try FileManager.default.createDirectory(at: own, withIntermediateDirectories: true)
        }
        catch {
            throw LaunchFailure(
                command: ([executable] + arguments).joined(separator: " "),
                underlying: "its temporary folder could not be made: \(error)",
            )
        }
        defer { removeTemporaryItem(own) }
        return try run(executable, arguments, in: directory, adding: ["TMPDIR": own.path])
    }

    private func removeTemporaryItem(_ url: URL) {
        do {
            try FileManager.default.removeItem(at: url)
        }
        catch {
            /*
             Ignored on purpose. A leftover file or planning folder costs a few bytes in a directory the system
             sweeps, and failing a finished run over it would trade a real answer for tidiness.
             */
        }
    }
}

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

        public var succeeded: Bool { exitCode == 0 && terminatingSignal == nil }
    }

    /* Why a tool could not be run at all, as distinct from running and failing. */
    public struct LaunchFailure: Error, CustomStringConvertible {
        public var command: String
        public var underlying: String

        public var description: String { "could not run \(command): \(underlying)" }
    }

    public init() {}

    /*
     `environment` is added to the environment this process passes on, a name it holds already taking the value given,
     and never replaces it: a tool run without the `PATH` or `DEVELOPER_DIR` it was started with finds another
     toolchain, or none. Empty, the tool inherits this process's environment as it is.
     */
    public func run(
        _ executable: String,
        _ arguments: [String],
        in directory: URL,
        adding environment: [String: String] = [:],
    ) throws -> Result {
        let temporaryDirectory = FileManager.default.temporaryDirectory
        let identifier = UUID().uuidString
        let outputFile = temporaryDirectory.appendingPathComponent("cohere-swift-\(identifier).out")
        let errorFile = temporaryDirectory.appendingPathComponent("cohere-swift-\(identifier).err")
        FileManager.default.createFile(atPath: outputFile.path, contents: nil)
        FileManager.default.createFile(atPath: errorFile.path, contents: nil)
        defer {
            removeTemporaryFile(outputFile)
            removeTemporaryFile(errorFile)
        }

        let process = Process()
        process.executableURL = URL(fileURLWithPath: "/usr/bin/env")
        process.arguments = [executable] + arguments
        process.currentDirectoryURL = directory
        if !environment.isEmpty {
            process.environment = ProcessInfo.processInfo.environment.merging(environment) { _, added in added }
        }
        let launched = Date()
        do {
            process.standardOutput = try FileHandle(forWritingTo: outputFile)
            process.standardError = try FileHandle(forWritingTo: errorFile)
            try process.run()
        }
        catch {
            throw LaunchFailure(command: ([executable] + arguments).joined(separator: " "), underlying: "\(error)")
        }
        let processIdentifier = process.processIdentifier
        process.waitUntilExit()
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
        )
    }

    private func removeTemporaryFile(_ url: URL) {
        do {
            try FileManager.default.removeItem(at: url)
        }
        catch {
            /*
             Ignored on purpose. A leftover file costs a few bytes in a directory the system sweeps, and
             failing a finished run over it would trade a real answer for tidiness.
             */
        }
    }
}

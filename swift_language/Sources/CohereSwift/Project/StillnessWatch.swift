import Foundation
import Synchronization

/* That a tool stood still for as long as it is allowed to, and what it was waiting on then. */
public struct Stillness: Equatable, Sendable {
    public var seconds: Double
    /* The processes at the ends of its tree, the ones the rest wait for, each `name (pid 123)`. */
    public var waitingOn: [String]
}

/*
 Ends a tool that stands still, one that would otherwise be waited for forever (#0cqew22). An xcodebuild waited more than
 five minutes on `clang-stat-cache`, which waited on the system's file events service, with nothing to end either.

 Still means nothing at all happened in the whole tree the tool started: no process started or ended, the processor
 stayed idle, no disk was read or written, and nothing was printed. A slow build is never that, and neither is a slow
 download, which writes what it receives. What can't be read counts as movement, so a tool is ended only on what was
 seen.

 The watch runs on a thread of its own, since the caller's waits for the tool, and Swift's shared threads and the
 default queues can all be blocked by a run's own work (`Sourcekitd`). It ends the tool alone, through the `Process` that
 started it, never a process it found by looking.
 */
final class StillnessWatch: Sendable {
    /* What is counted as still, over looks a fixed time apart. */
    struct Judge {
        /* How long a tool may stand still. */
        let limit: Double
        /* How long between two looks. */
        let interval: Double
        /*
         The share of one processor a tree may use and still be idle, since a waiting process wakes now and then. An
         xcodebuild waiting on a script that slept used 0.3% to 1% over ten seconds at a time (measured 2026-12-30, Xcode
         27.2, a Mac at load 16).
         */
        static let idleShare = 0.05

        private var last: ProcessActivity?
        private(set) var stillSeconds = 0.0

        init(limit: Double, interval: Double) {
            self.limit = limit
            self.interval = interval
        }

        /*
         Takes one look, and answers once the looks in a row that saw no movement add up to the limit. Counted by looks and
         not by a clock, so a Mac that slept with its lid closed has not stood still for the night.
         */
        mutating func observe(_ activity: ProcessActivity?) -> Stillness? {
            defer { last = activity }
            guard let activity, let last, Self.isStill(from: last, to: activity, over: interval) else {
                stillSeconds = 0
                return nil
            }
            stillSeconds += interval
            guard stillSeconds >= limit else { return nil }
            return Stillness(
                seconds: stillSeconds,
                waitingOn: activity.members.filter(\.isLeaf).map { "\($0.name) (pid \($0.processIdentifier))" },
            )
        }

        static func isStill(from last: ProcessActivity, to next: ProcessActivity, over seconds: Double) -> Bool {
            last.members.map(\.processIdentifier) == next.members.map(\.processIdentifier)
                && next.processorSeconds - last.processorSeconds < idleShare * seconds
                && next.diskBytes == last.diskBytes && next.printedBytes == last.printedBytes
        }
    }

    private let toolEnded = DispatchSemaphore(value: 0)
    private let watchEnded = DispatchSemaphore(value: 0)
    private let found = Mutex<Stillness?>(nil)

    /* Watches a tool that has started, whose output goes to these files, until `finish()`. */
    init(over process: Process, output: [URL], limit: Double) {
        let thread = Thread { [self] in
            watch(process, output: output, judge: Judge(limit: limit, interval: min(5, limit / 4)))
            watchEnded.signal()
        }
        thread.name = "cohere-swift.stillness"
        thread.start()
    }

    /* Called once the tool has ended: stops the watch, and says how the tool stood still when that is why it ended. */
    func finish() -> Stillness? {
        toolEnded.signal()
        watchEnded.wait()
        return found.withLock { $0 }
    }

    private func watch(_ process: Process, output: [URL], judge: Judge) {
        var judge = judge
        while toolEnded.wait(timeout: .now() + judge.interval) == .timedOut {
            let activity = ProcessActivity.read(of: process.processIdentifier, output: output)
            guard let stillness = judge.observe(activity) else { continue }
            found.withLock { $0 = stillness }
            process.terminate()
            return
        }
    }
}

import Foundation
import Testing

@testable import CohereSwift

/*
 A tool that stands still is ended, and only one that does (#0cqew22). What counts as still is judged on looks made here,
 so no test turns on how busy a Mac is, and one tool that really does nothing is started and ended.
 */
struct StillnessWatchTests {
    /* A look at a tool that started a compiler: the tool's own numbers, and the compiler's when it still runs. */
    static func look(
        processorSeconds: Double = 1,
        diskBytes: UInt64 = 100,
        printedBytes: UInt64 = 10,
        compiler: Int32? = 12,
    ) -> ProcessActivity {
        var members = [
            ProcessActivity.Member(
                processIdentifier: 11,
                name: "xcodebuild",
                processorSeconds: processorSeconds,
                diskBytes: diskBytes,
                isLeaf: compiler == nil,
            )
        ]
        if let compiler {
            members.append(
                ProcessActivity.Member(
                    processIdentifier: compiler,
                    name: "clang-stat-cache",
                    processorSeconds: 0.5,
                    diskBytes: 0,
                    isLeaf: true,
                )
            )
        }
        return ProcessActivity(members: members, printedBytes: printedBytes)
    }

    /* A judge that ends a tool after 15 seconds of looks 5 seconds apart. */
    static func judge() -> StillnessWatch.Judge {
        StillnessWatch.Judge(limit: 15, interval: 5)
    }

    /*
     The first look says nothing, since there is none before it, and three more alike reach the limit. What the tool was
     waiting on is the process at the end of its tree. Red when the first look counts, or the limit is passed over.
     */
    @Test func aToolThatDoesNothingIsStillOnceTheLimitIsReached() {
        var judge = Self.judge()
        #expect(judge.observe(Self.look()) == nil)
        #expect(judge.observe(Self.look()) == nil)
        #expect(judge.observe(Self.look()) == nil)
        #expect(
            judge.observe(Self.look()) == Stillness(seconds: 15, waitingOn: ["clang-stat-cache (pid 12)"])
        )
    }

    /*
     A waiting process wakes now and then, so a little processor time is still: here 1% of a processor, the most a stuck
     xcodebuild was measured to use. Red when that much is movement, which would let a stuck build run on.
     */
    @Test func aToolThatOnlyWakesNowAndThenIsStill() {
        var judge = Self.judge()
        let looks = (0..<4).map { Self.look(processorSeconds: 1 + Double($0) * 0.05) }
        #expect(looks.compactMap { judge.observe($0) }.count == 1)
    }

    /* Each way a tool moves, as the look that shows it, with what it shows. Nil is a look that could not be made. */
    static let movements: [(what: String, look: ProcessActivity?)] = [
        ("processor time", look(processorSeconds: 1.5)), ("a disk read or written", look(diskBytes: 101)),
        ("something printed", look(printedBytes: 11)), ("a process ended", look(compiler: nil)),
        ("another process in its place", look(compiler: 13)), ("a tree that could not be read", nil),
    ]

    /*
     Any movement starts the count again: two still looks, one that moved, then two still ones never reach the limit. Red
     for each movement the judge does not look at.
     */
    @Test(arguments: movements.indices)
    func anyMovementStartsTheCountAgain(index: Int) {
        let movement = Self.movements[index]
        var judge = Self.judge()
        let after = movement.look ?? Self.look()
        for look in [Self.look(), Self.look(), Self.look(), movement.look, after, after] {
            #expect(judge.observe(look) == nil, "\(movement.what)")
        }
    }

    /*
     `sleep` does nothing at all, so it is ended long before its ten minutes, and the result says it stood still, what it
     waited on, and that it did not succeed. Red when nothing watches the tool, which then runs for the ten minutes.
     */
    @Test(.timeLimit(.minutes(2))) func aToolThatStandsStillIsEnded() throws {
        let result = try ProcessRunner().run(
            "sleep",
            ["600"],
            in: FileManager.default.temporaryDirectory,
            stillnessLimit: 1,
        )
        let stillness = try #require(result.stoodStill)
        let identifier = try #require(result.processIdentifier)
        #expect(stillness.waitingOn == ["sleep (pid \(identifier))"])
        #expect(!result.succeeded)
        #expect(result.terminatingSignal == SIGTERM)
    }

    /* A tool that ends by itself is not said to have stood still, however short the limit. */
    @Test func aToolThatEndsByItselfDidNotStandStill() throws {
        let result = try ProcessRunner().run(
            "sh",
            ["-c", "echo said"],
            in: FileManager.default.temporaryDirectory,
            stillnessLimit: 60,
        )
        #expect(result.stoodStill == nil)
        #expect(result.succeeded)
        #expect(String(decoding: result.standardOutput, as: UTF8.self) == "said\n")
    }

    /*
     The processor time read is a process's own, in seconds: this one's rises while the test works, however slowly a busy
     Mac lets it. This process alone is asked, never its tree, which other tests' tools join and leave as they run. Red
     when the time read never moves, which would call every tool still.
     */
    @Test func theProcessorTimeReadRisesWithWork() throws {
        func seconds() throws -> Double {
            try #require(ProcessActivity.usage(of: ProcessInfo.processInfo.processIdentifier)).processorSeconds
        }
        let before = try seconds()
        var sum = 0.0
        while try seconds() < before + 0.05 {
            sum += (0..<10_000).reduce(0) { $0 + Double($1).squareRoot() }
        }
        #expect(sum >= 0)
    }

    /*
     A process another account runs cannot be read, and neither can an output file that is not there, so nothing is said of
     either. The tool this test starts can be, which is what makes the missing file the reason. Red when a part that could
     not be read is left out of the look.
     */
    @Test func whatCannotBeReadIsNoActivity() throws {
        #expect(ProcessActivity.read(of: 1, output: []) == nil)

        let tool = Process()
        tool.executableURL = URL(fileURLWithPath: "/bin/sleep")
        tool.arguments = ["600"]
        try tool.run()
        defer { tool.terminate() }
        let activity = try #require(ProcessActivity.read(of: tool.processIdentifier, output: []))
        #expect(activity.members.map(\.processIdentifier) == [tool.processIdentifier])
        #expect(activity.members.map(\.isLeaf) == [true])
        let missing = URL(fileURLWithPath: "/nowhere/cohere-swift.out")
        #expect(ProcessActivity.read(of: tool.processIdentifier, output: [missing]) == nil)
    }
}

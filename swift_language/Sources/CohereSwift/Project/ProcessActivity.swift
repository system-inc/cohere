import Darwin
import Foundation

/*
 What a process and everything it started have done up to one moment: the processor time each has used, the bytes each
 has read from and written to a disk, and how much the tool has printed. Two of these a while apart say whether anything
 moved between them (`StillnessWatch`).

 Each call into the system is one `unsafe` call and never a closure over a buffer: Swift 6.3, which releases are built
 with, asks for a closure call to be marked unsafe, and 6.4 warns when it is.
 */
struct ProcessActivity: Equatable, Sendable {
    /* One process of the tree. */
    struct Member: Equatable, Sendable {
        var processIdentifier: Int32
        var name: String
        var processorSeconds: Double
        var diskBytes: UInt64
        /* Whether it started no process that still runs, so it is what the ones above it wait for. */
        var isLeaf: Bool
    }

    /* The process asked about first, then the ones it started, each after its parent. */
    var members: [Member]
    var printedBytes: UInt64

    var processorSeconds: Double { members.reduce(0) { $0 + $1.processorSeconds } }
    var diskBytes: UInt64 { members.reduce(0) { $0 + $1.diskBytes } }

    /*
     The activity of the tree under `processIdentifier`, and the size of the files its output goes to. Nil when any
     process of the tree could not be read, one another account runs or one that ended while it was asked about: what it
     did is then not known, so nothing may be said to stand still.
     */
    static func read(of processIdentifier: Int32, output: [URL]) -> ProcessActivity? {
        var members: [Member] = []
        var pending = [processIdentifier]
        while let next = pending.popLast() {
            guard let children = children(of: next), let used = usage(of: next) else { return nil }
            members.append(
                Member(
                    processIdentifier: next,
                    name: name(of: next),
                    processorSeconds: used.processorSeconds,
                    diskBytes: used.diskBytes,
                    isLeaf: children.isEmpty,
                )
            )
            pending += children.sorted(by: >)
        }
        var printedBytes: UInt64 = 0
        for file in output {
            guard let attributes = try? FileManager.default.attributesOfItem(atPath: file.path),
                let size = attributes[.size] as? UInt64
            else { return nil }
            printedBytes += size
        }
        return ProcessActivity(members: members, printedBytes: printedBytes)
    }

    /* The processes this one started that still run, or nil when the system would not list them. */
    private static func children(of processIdentifier: Int32) -> [Int32]? {
        var identifiers = [Int32](repeating: 0, count: 256)
        let byteCount = Int32(identifiers.count * MemoryLayout<Int32>.stride)
        let count = unsafe proc_listchildpids(processIdentifier, &identifiers, byteCount)
        /* A full list may have left some out. */
        guard count >= 0, Int(count) < identifiers.count else { return nil }
        return identifiers.prefix(Int(count)).filter { $0 > 0 }
    }

    /* The processor time a process has used, its own alone, and the bytes it moved to and from a disk. */
    private static func usage(of processIdentifier: Int32) -> (processorSeconds: Double, diskBytes: UInt64)? {
        /* The call is declared to take a pointer to a pointer and fills the structure that is there, so it is handed one typed so. */
        let memory = UnsafeMutableRawPointer.allocate(
            byteCount: MemoryLayout<rusage_info_v2>.size,
            alignment: MemoryLayout<rusage_info_v2>.alignment,
        )
        defer { unsafe memory.deallocate() }
        let declared = unsafe memory.assumingMemoryBound(to: rusage_info_t?.self)
        guard unsafe proc_pid_rusage(processIdentifier, RUSAGE_INFO_V2, declared) == 0 else { return nil }
        let usage = unsafe memory.load(as: rusage_info_v2.self)
        return (
            Double(usage.ri_user_time + usage.ri_system_time) * secondsPerTick,
            usage.ri_diskio_bytesread + usage.ri_diskio_byteswritten,
        )
    }

    /* The kernel counts a process's time in ticks of the machine's clock, which are not nanoseconds on Apple silicon. */
    private static let secondsPerTick: Double = {
        var timebase = mach_timebase_info_data_t()
        guard unsafe mach_timebase_info(&timebase) == KERN_SUCCESS, timebase.denom > 0 else { return 1e-9 }
        return Double(timebase.numer) / Double(timebase.denom) * 1e-9
    }()

    private static func name(of processIdentifier: Int32) -> String {
        var name = [UInt8](repeating: 0, count: 256)
        let capacity = UInt32(name.count)
        let count = unsafe proc_name(processIdentifier, &name, capacity)
        return count > 0 ? String(decoding: name.prefix(Int(count)), as: UTF8.self) : "a process with no name"
    }
}

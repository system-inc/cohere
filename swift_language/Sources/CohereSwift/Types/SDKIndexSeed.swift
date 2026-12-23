import CryptoKit
import Foundation
import Synchronization

/*
 The SDK's index units, kept once per toolchain and SDK outside every project, so a check into an empty index store
 does not index the SDK again (#f6pqraj, ruled 2026-11-07 by system_cohere and cache).

 A check indexes every module its files import, the SDK's among them (`-index-system-modules`), because `--unused`
 and the typed rules read which module declares what through those units: without them, ahra's four scripts lost
 their six unused-import findings while the phase said it ran. Into a store that already holds them the frontend
 skips them, but an empty store, every `--no-cache` run and every first run, writes them all again. Measured
 2026-11-07 on ahra's four scripts at load 10: 1.42s and 5.1 CPU seconds of 1.64s, against 0.20s into a store that
 held them; 30 MB in 2,719 files, the same units each time, a function of the toolchain and the SDK alone, like
 Swift's own module cache for the SDK, which every run already shares.

 So a seed is a store of the SDK units alone, never a project's, under `~/Library/Caches/cohere/sdk-index/<key>`,
 never in the project, so `--no-cache` still reads and writes nothing of the project's. A check into an empty store
 clones the seed's `v5` into it, one `clonefile` (31 to 42ms measured), or copies it where a clone is refused, and the
 frontend finds those units up to date.
 A seed serves one import set (`Key`), so the store it seeds is the one fresh indexing would have written. Nothing in the seed is taken on trust: a unit whose file differs from the one
 the seed recorded, or whose module file (the SDK's `.swiftinterface`, a `.pcm` the module cache built) is not the one
 it was indexed from, is taken out of the store again, so the frontend indexes that module afresh. A seed that cannot
 be read, or whose key differs in any part, is a miss: the check indexes everything, as before. A seed is written
 only from a check that started from an empty store and finished every job, into a folder of its own that becomes
 the seed in one rename, so a killed or racing run never leaves half a seed a reader can take.
 */
struct SDKIndexSeed: Sendable {
    /* The seed's own layout and meaning, raised whenever either changes, so no older seed is read as a newer one. */
    static let format = 1

    /* Where the seeds live: `COHERE_SDK_INDEX_SEED_ROOT` when a bench or a proof points it elsewhere, else the user's caches. */
    static func root(environment: [String: String] = ProcessInfo.processInfo.environment) -> URL {
        if let given = environment["COHERE_SDK_INDEX_SEED_ROOT"], !given.isEmpty {
            return URL(fileURLWithPath: given, isDirectory: true)
        }
        return FileManager.default.homeDirectoryForCurrentUser.appendingPathComponent(
            "Library/Caches/cohere/sdk-index",
            isDirectory: true,
        )
    }

    let root: URL
    /* What `swift --version` printed, whole (`ProgramVersion.versionOutput`). */
    let swiftVersion: String
    var runner = ProcessRunner()
    /* How a hit clones the seed's `v5` into the store: `clonefile`, or a test's own when it needs a clone refused. */
    var cloning: InstalledResolvedSet.Cloning = { source, target in
        unsafe clonefile(source.path, target.path, 0) == 0 ? 0 : errno
    }

    /*
     Everything the SDK units depend on: the toolchain, whole as `swift --version` prints it; the SDK by its path and
     its build version, which a beta changes while the marketing version stays; the target, deployment version and
     all; the exact index flags; the job's whole argument list, its outputs and its file taken out, so no flag nobody
     thought of can share a seed it should not; the modules the checked files import; cohere-swift's contract; and the
     seed's format. Compared part by part, never by name alone.

     The imports are in the key because what the frontend writes for an SDK header depends on what else the run
     imports, not on the toolchain and SDK alone. Measured 2026-11-07: a seed made from a script importing Foundation,
     used by one importing Foundation and MapKit, held the same units as fresh indexing of the second script, but its
     record of math.h held four macro occurrences (`isfinite`, `isinf`, `isnan`, `isnormal`) that fresh indexing of
     the second did not write, since Clang records them in one context and not in the other. With the imports fixed,
     fresh indexing is deterministic: eight fresh stores of ahra's four scripts, checked at once, held the same 2,588
     records. So a seed serves exactly the import set it was made from, and a store seeded from it holds what fresh
     indexing would have written, record for record (ruled on #f6pqraj, option a).
     */
    struct Key: Codable, Equatable, Sendable {
        var format: Int
        var contract: Int
        var swiftVersion: String
        var sdkPath: String
        var sdkBuild: String
        var target: String
        var indexFlags: [String]
        var arguments: [String]
        var imports: [String]

        /* The folder the seed of this key lives in: the SHA-256 of the key, its keys sorted. */
        var name: String {
            let encoder = JSONEncoder()
            encoder.outputFormatting = [.sortedKeys]
            let data = (try? encoder.encode(self)) ?? Data()
            return SDKIndexSeed.sha256(data)
        }
    }

    /*
     The toolchain as one string, what `swift --version` printed with its words joined by single spaces, as the
     launcher's own key reads it (`dispatch.swiftToolchain`): the driver hands its children the text it read, and a
     cohere-swift run alone asks for its own, and the two must name one seed (cache's note on #f6pqraj).
     */
    static func toolchainIdentity(_ versionOutput: String) -> String {
        versionOutput.split(whereSeparator: \.isWhitespace).joined(separator: " ")
    }

    /* The arguments that belong to one job's file and outputs, each taken out of the key with its value. */
    static let ownArguments: Set<String> = [
        "-module-name", "-primary-file", "-o", "-serialize-diagnostics-path", "-index-unit-output-path",
        "-index-store-path",
    ]

    /*
     The key of a frontend job as the check runs it, whose files import `imports`, or nil when it names no SDK or
     target, or the SDK's build version cannot be read: then there is no seed to use or make.
     */
    static func key(
        arguments: [String],
        imports: [String],
        swiftVersion: String,
        contract: Int = ProgramVersion.contract,
        format: Int = SDKIndexSeed.format,
        sdkBuild: (URL) -> String? = SDKIndexSeed.sdkBuild(at:),
    ) -> Key? {
        func value(of flag: String) -> String? {
            guard let index = arguments.firstIndex(of: flag), arguments.indices.contains(index + 1) else { return nil }
            return arguments[index + 1]
        }
        guard let sdk = value(of: "-sdk"), let target = value(of: "-target") else { return nil }
        let sdkPath = URL(fileURLWithPath: sdk).resolvingSymlinksInPath()
        guard let build = sdkBuild(sdkPath), !build.isEmpty else { return nil }
        let indexFlags = Set(
            arguments.filter {
                $0.hasPrefix("-index-") && !["-index-store-path", "-index-unit-output-path"].contains($0)
            }
        )
        var kept: [String] = []
        var remaining = arguments[...]
        while let argument = remaining.popFirst() {
            if ownArguments.contains(argument) {
                remaining = remaining.dropFirst()
                continue
            }
            kept.append(argument)
        }
        return Key(
            format: format,
            contract: contract,
            swiftVersion: toolchainIdentity(swiftVersion),
            sdkPath: sdkPath.path,
            sdkBuild: build,
            target: target,
            indexFlags: indexFlags.sorted(),
            arguments: kept,
            imports: Set(imports).sorted(),
        )
    }

    /*
     The SDK's build version, `ProductBuildVersion` in its `SystemVersion.plist`: what `xcrun --show-sdk-build-version`
     reads (both said 26B118 for MacOSX27.2.sdk on 2026-11-07), without starting a process.
     */
    static func sdkBuild(at sdk: URL) -> String? {
        struct SystemVersion: Decodable {
            var build: String

            enum CodingKeys: String, CodingKey {
                case build = "ProductBuildVersion"
            }
        }
        let plist = sdk.appendingPathComponent("System/Library/CoreServices/SystemVersion.plist")
        guard let data = FileManager.default.contents(atPath: plist.path) else { return nil }
        return try? PropertyListDecoder().decode(SystemVersion.self, from: data).build
    }

    /* What one check did with the seed: its key, and whether the seed was there and used. */
    struct Use: Equatable, Sendable {
        var key: Key
        var hit: Bool
        /* The seed's units cloned in and kept, and those taken out again because they could not be vouched for. */
        var unitsSeeded = 0
        var unitsSetAside = 0
        /* Why the store holds units no one vouched for, which fails the check, nil when it does not. */
        var failure: String? = nil
    }

    /* What a seed holds, written last, so a folder without it is no seed. */
    struct Manifest: Codable, Equatable {
        var key: Key
        var units: [Unit]
        /* Every record the units name, as it stood when the seed was made. */
        var records: [Record]

        /* One record: its name, a content address the store computed, and the bytes that name stands for. */
        struct Record: Codable, Equatable {
            var name: String
            var size: Int
            var sha256: String
        }

        /* One SDK unit: its file, the module file it was indexed from, as both stood when the seed was made, and its records. */
        struct Unit: Codable, Equatable {
            var name: String
            var size: Int
            var sha256: String
            var moduleFile: String
            var moduleFileSize: Int
            var moduleFileModified: Double
            var records: [String]
            /* The units of the modules this one imports, which a check reaches only through this one. */
            var importedUnits: [String]
        }
    }

    static let manifestName = "seed.json"

    /* The folder of this key's seeds. Its `current` names the seed in use; each seed is a folder of its own beside it. */
    func directory(of key: Key) -> URL {
        root.appendingPathComponent(key.name, isDirectory: true)
    }

    /*
     The jobs' one key when they all share it, nil when they differ (a macOS script beside an iOS one) or any names
     none: a store is seeded from one key or not at all.
     */
    func key(of jobs: [[String]], imports: [String]) -> Key? {
        let keys = jobs.map { Self.key(arguments: $0, imports: imports, swiftVersion: swiftVersion) }
        guard let first = keys.first, let key = first, keys.allSatisfy({ $0 == key }) else { return nil }
        return key
    }

    /*
     The empty store at `store` seeded from the seed of `key`. A hit clones the seed's `v5` in, or copies it where a
     clone is refused, then takes back out
     every unit that is not, byte for byte, the one the seed recorded, that names a record whose bytes are not the
     ones recorded, or whose module file is not the one it was indexed from, with every unit importing one, and every
     such record, so the frontend indexes those modules and writes those records afresh. A miss leaves the store empty:
     no seed, an unreadable one, one of another key, or one none of whose units holds. The key's folder is held shared
     while it is read, so no prune can take it away mid-read (`pruneStaleKeys`), and touched, so a key in use is never
     stale.
     */
    func seed(store: URL, key: Key) -> Use {
        let miss = Use(key: key, hit: false)
        let folder = directory(of: key)
        guard let held = KeyLock(folder: folder, exclusive: false) else { return miss }
        defer { withExtendedLifetime(held) {} }
        let current = folder.appendingPathComponent("current").resolvingSymlinksInPath()
        guard let data = FileManager.default.contents(atPath: current.appendingPathComponent(Self.manifestName).path),
            let manifest = try? JSONDecoder().decode(Manifest.self, from: data),
            manifest.key == key
        else { return miss }
        Self.touch(folder)
        let units = current.appendingPathComponent("v5/units", isDirectory: true)
        let records = current.appendingPathComponent("v5/records", isDirectory: true)
        let badRecords = Self.failing(manifest.records, records: records)
        let setAside = Self.importers(
            of: Set(
                manifest.units.filter { unit in
                    !Self.holds(unit, units: units, records: records) || !badRecords.isDisjoint(with: unit.records)
                }
                .map(\.name)
            ),
            in: manifest.units,
        )
        guard setAside.count < manifest.units.count else { return miss }
        let seeded = store.appendingPathComponent("v5", isDirectory: true)
        do {
            try FileManager.default.createDirectory(at: store, withIntermediateDirectories: true)
            let source = current.appendingPathComponent("v5", isDirectory: true)
            if cloning(source, seeded) != 0 {
                /*
                 Copied where a clone is refused, as a Loom job's sandbox refuses every clone (J-hr4w797: "clonefile
                 failed: Operation not permitted", and every check there a miss), so a job's check is seeded too.
                 Whatever a refused clone left is removed first.
                 */
                try Self.remove(seeded)
                try FileManager.default.copyItem(at: source, to: seeded)
            }
            for name in setAside {
                try Self.remove(seeded.appendingPathComponent("units").appendingPathComponent(name))
            }
            /* A record's name is its content's address, so the store never writes one again while a file of that name stands. */
            for name in badRecords {
                try Self.remove(Self.recordPath(in: seeded.appendingPathComponent("records"), name))
            }
        }
        catch {
            /*
             A unit that could not be taken back out could be read as vouched for, so nothing of the seed stays. A seed
             never copied, refused before the copy began, leaves nothing to remove, and is a plain miss.
             */
            do {
                try Self.remove(seeded)
            }
            catch let left {
                var stuck = miss
                stuck.failure =
                    "the SDK index seed's units could not be taken back out of \(store.path), so the store cannot be trusted: \(left)"
                return stuck
            }
            return miss
        }
        return Use(
            key: key,
            hit: true,
            unitsSeeded: manifest.units.count - setAside.count,
            unitsSetAside: setAside.count,
        )
    }

    /*
     These units and every unit that imports one of them, through any chain: a check walks the modules a file imports
     from the top and stops at a module whose unit is up to date, never reaching what that module imports. Measured
     2026-11-07: CoreFoundation's unit taken out of a seeded store was not written again while Foundation's stood, so
     a unit set aside takes every unit above it out with it, and the check indexes that whole branch afresh.
     */
    static func importers(of names: Set<String>, in units: [Manifest.Unit]) -> Set<String> {
        var reached = names
        var grew = !names.isEmpty
        while grew {
            let more = units.filter { !reached.contains($0.name) && !reached.isDisjoint(with: $0.importedUnits) }
            reached.formUnion(more.map(\.name))
            grew = !more.isEmpty
        }
        return reached
    }

    /*
     The records whose bytes are not the ones the seed recorded, hashed side by side. Measured 2026-11-07 on ahra's
     seed, 2,580 records of 24.5 MB in a debug build: 64ms one after another with the files cached, 300ms the first time.
     */
    static func failing(_ records: [Manifest.Record], records folder: URL) -> Set<String> {
        let failed = Mutex(Set<String>())
        DispatchQueue.concurrentPerform(iterations: records.count) { index in
            guard !holds(records[index], records: folder) else { return }
            failed.withLock { _ = $0.insert(records[index].name) }
        }
        return failed.withLock { $0 }
    }

    /* Whether a seed's record is still the bytes it recorded. */
    static func holds(_ record: Manifest.Record, records: URL) -> Bool {
        guard let data = FileManager.default.contents(atPath: recordPath(in: records, record.name).path) else {
            return false
        }
        return data.count == record.size && sha256(data) == record.sha256
    }

    /* Whether a seed's unit is still the one it recorded: its file, every record it names, and the module file it was indexed from. */
    static func holds(_ unit: Manifest.Unit, units: URL, records: URL) -> Bool {
        let file = units.appendingPathComponent(unit.name)
        guard let data = FileManager.default.contents(atPath: file.path), data.count == unit.size,
            sha256(data) == unit.sha256,
            unit.records.allSatisfy({ FileManager.default.fileExists(atPath: recordPath(in: records, $0).path) }),
            let module = moduleFileStamp(unit.moduleFile),
            module.size == unit.moduleFileSize, module.modified == unit.moduleFileModified
        else { return false }
        return true
    }

    /*
     Makes this key's seed from a store a check filled from empty after a miss, its jobs all finished: every SDK unit
     the store holds, never a project's (`isSystem` is the index store's own mark), with the records each names. A unit
     the store does not hold whole is left out with every unit that imports it, as a hit sets one aside: a check stops
     at a unit it finds, so a seed holding the importer alone would keep the missing one from ever being indexed. A seed
     is immutable once made, so a key that already has one readable keeps it, and only a missing or unreadable one is
     replaced. Built in a folder of its own, its manifest written last, then renamed into place and named
     `current` by a second rename, so a reader takes a whole seed or none. Best effort: a seed not made is a miss next
     time, slower and still right.
     */
    func publish(from store: URL, key: Key) {
        guard let library = try? IndexStore.toolchainLibraryPath(runner: runner),
            let index = try? IndexStore(libraryPath: library, storePath: store)
        else { return }
        let storeUnits = store.appendingPathComponent("v5/units", isDirectory: true)
        let storeRecords = store.appendingPathComponent("v5/records", isDirectory: true)
        let system = index.units().filter(\.isSystem)
        guard !system.isEmpty else { return }
        let folder = directory(of: key)
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        }
        catch {
            /* No folder to make it in, so no seed: the next check of this key indexes the SDK again. */
            return
        }
        guard let held = KeyLock(folder: folder, exclusive: false) else { return }
        defer { withExtendedLifetime(held) {} }
        Self.touch(folder)
        let current = folder.appendingPathComponent("current").resolvingSymlinksInPath()
        /* A seed is never changed once made: one another run made since this run's miss stands. */
        if let data = FileManager.default.contents(atPath: current.appendingPathComponent(Self.manifestName).path),
            let manifest = try? JSONDecoder().decode(Manifest.self, from: data), manifest.key == key
        {
            return
        }
        let identifier = UUID().uuidString
        let versions = folder.appendingPathComponent("versions", isDirectory: true)
        let making = versions.appendingPathComponent(".making-\(identifier)", isDirectory: true)
        let made = versions.appendingPathComponent(identifier, isDirectory: true)
        do {
            let units = making.appendingPathComponent("v5/units", isDirectory: true)
            let records = making.appendingPathComponent("v5/records", isDirectory: true)
            try FileManager.default.createDirectory(at: units, withIntermediateDirectories: true)
            try FileManager.default.createDirectory(at: records, withIntermediateDirectories: true)
            var manifest = Manifest(key: key, units: [], records: [])
            let whole = system.sorted { $0.name < $1.name }.compactMap {
                Self.entry(of: $0, units: storeUnits, records: storeRecords)
            }
            /* A unit an importer names that the store could not even list counts as missing too. */
            let missing = Set(system.map(\.name)).union(whole.flatMap(\.importedUnits)).subtracting(
                whole.map(\.name)
            )
            let leftOut = Self.importers(of: missing, in: whole)
            manifest.units = whole.filter { !leftOut.contains($0.name) }
            for unit in manifest.units {
                try Self.copy(unit, from: (storeUnits, storeRecords), to: (units, records))
            }
            for name in Set(manifest.units.flatMap(\.records)).sorted() {
                let data = try Data(contentsOf: Self.recordPath(in: records, name))
                manifest.records.append(Manifest.Record(name: name, size: data.count, sha256: Self.sha256(data)))
            }
            guard !manifest.units.isEmpty else {
                Self.discard(making)
                return
            }
            let encoder = JSONEncoder()
            encoder.outputFormatting = [.sortedKeys]
            try FileWrite.atomically(encoder.encode(manifest), to: making.appendingPathComponent(Self.manifestName))
            try FileManager.default.moveItem(at: making, to: made)
            let link = folder.appendingPathComponent("current.\(identifier)")
            try FileManager.default.createSymbolicLink(
                atPath: link.path,
                withDestinationPath: "versions/\(identifier)",
            )
            /* `rename` replaces the old link in one step, so a reader resolves the old seed or the new one. */
            guard unsafe rename(link.path, folder.appendingPathComponent("current").path) == 0 else {
                Self.discard(link)
                return
            }
            prune(versions: versions, keeping: identifier)
            pruneStaleKeys(keeping: key)
        }
        catch {
            /* Not made, so the next check of this key indexes the SDK again: slower, and still right. */
            Self.discard(making)
        }
    }

    /*
     One SDK unit's manifest entry, as the store holds it. Nil when the unit or one of its records is missing, or its
     module file cannot be read: a unit the seed cannot vouch for stays out.
     */
    private static func entry(of unit: IndexStore.Unit, units: URL, records: URL) -> Manifest.Unit? {
        guard let data = FileManager.default.contents(atPath: units.appendingPathComponent(unit.name).path),
            let module = moduleFileStamp(unit.outputFile),
            unit.allRecords.allSatisfy({
                FileManager.default.fileExists(atPath: recordPath(in: records, $0).path)
            })
        else { return nil }
        return Manifest.Unit(
            name: unit.name,
            size: data.count,
            sha256: sha256(data),
            moduleFile: unit.outputFile,
            moduleFileSize: module.size,
            moduleFileModified: module.modified,
            records: unit.allRecords.sorted(),
            importedUnits: unit.importedUnits.sorted(),
        )
    }

    /* One SDK unit cloned into a seed being made, with every record it names. */
    private static func copy(
        _ unit: Manifest.Unit,
        from store: (units: URL, records: URL),
        to seed: (units: URL, records: URL),
    ) throws {
        try clone(
            store.units.appendingPathComponent(unit.name),
            to: seed.units.appendingPathComponent(unit.name),
        )
        for record in unit.records {
            let target = recordPath(in: seed.records, record)
            guard !FileManager.default.fileExists(atPath: target.path) else { continue }
            try FileManager.default.createDirectory(
                at: target.deletingLastPathComponent(),
                withIntermediateDirectories: true,
            )
            try clone(recordPath(in: store.records, record), to: target)
        }
    }

    /* Where a record lives in a store's `v5/records`: under the folder its name's last two characters name. */
    static func recordPath(in records: URL, _ record: String) -> URL {
        records.appendingPathComponent(String(record.suffix(2)), isDirectory: true).appendingPathComponent(record)
    }

    /* A module file's size and modification time, or nil when it is not there to read. */
    static func moduleFileStamp(_ path: String) -> (size: Int, modified: Double)? {
        guard !path.isEmpty,
            let values = try? URL(fileURLWithPath: path).resourceValues(forKeys: [
                .fileSizeKey, .contentModificationDateKey,
            ]),
            let size = values.fileSize, let modified = values.contentModificationDate
        else { return nil }
        return (size, modified.timeIntervalSince1970)
    }

    static func sha256(_ data: Data) -> String {
        SHA256.hash(data: data).map { String($0 >> 4, radix: 16) + String($0 & 0x0f, radix: 16) }.joined()
    }

    private static func clone(_ source: URL, to target: URL) throws {
        guard unsafe clonefile(source.path, target.path, 0) == 0 else {
            try FileManager.default.copyItem(at: source, to: target)
            return
        }
    }

    private static func remove(_ file: URL) throws {
        do {
            try FileManager.default.removeItem(at: file)
        }
        catch CocoaError.fileNoSuchFile {
            /* Already gone, which is what was wanted. */
        }
    }

    /* Every seed of this key but the current one, once nothing could still be cloning from it: an hour after it was made. */
    private func prune(versions: URL, keeping current: String) {
        let entries =
            (try? FileManager.default.contentsOfDirectory(
                at: versions,
                includingPropertiesForKeys: [.contentModificationDateKey],
            )) ?? []
        for entry in entries where entry.lastPathComponent != current {
            guard
                let modified = try? entry.resourceValues(forKeys: [.contentModificationDateKey])
                    .contentModificationDate,
                Date().timeIntervalSince(modified) > ScratchPrune.inUseWindow
            else { continue }
            Self.discard(entry)
        }
    }

    /* How long a key's folder may go untouched, by any hit or publish, before a publish of another key removes it. */
    static let staleAfter: TimeInterval = 14 * 24 * 60 * 60

    /*
     Every key's folder no hit or publish has touched in `staleAfter`, removed, so seeds do not pile up: each new import
     set makes a seed of its own, about 30 MB for ahra's scripts (cache's review of 0d4f07c8f). A folder being read is
     never removed. A reader holds the folder's lock shared from before it resolves `current` until its clone is done,
     and the prune takes it exclusive without waiting, so a folder anyone holds is skipped. A folder the prune does
     take is first renamed out of every reader's path, under the lock, so a reader arriving after finds no key and
     misses, and only then removed. Leftovers of a removal cut short are removed too, since no path reaches them.
     */
    func pruneStaleKeys(keeping kept: Key, now: Date = Date()) {
        let entries =
            (try? FileManager.default.contentsOfDirectory(
                at: root,
                includingPropertiesForKeys: [.contentModificationDateKey],
            )) ?? []
        for entry in entries where entry.lastPathComponent != kept.name {
            if entry.lastPathComponent.hasPrefix(".removing-") {
                Self.discard(entry)
                continue
            }
            guard !entry.lastPathComponent.hasPrefix("."), Self.isStale(entry, now: now),
                let held = KeyLock(folder: entry, exclusive: true, waiting: false)
            else { continue }
            /* Asked again under the lock: a reader may have touched it between the listing and the lock. */
            guard Self.isStale(entry, now: now) else { continue }
            let removing = root.appendingPathComponent(".removing-\(UUID().uuidString)", isDirectory: true)
            let renamed = unsafe rename(entry.path, removing.path) == 0
            withExtendedLifetime(held) {}
            if renamed {
                Self.discard(removing)
            }
        }
    }

    private static func isStale(_ folder: URL, now: Date) -> Bool {
        guard
            let modified = try? folder.resourceValues(forKeys: [.contentModificationDateKey]).contentModificationDate
        else { return false }
        return now.timeIntervalSince(modified) > staleAfter
    }

    /* Marks a key's folder used now, so the prune leaves it for another `staleAfter`. */
    private static func touch(_ folder: URL) {
        do {
            try FileManager.default.setAttributes([.modificationDate: Date()], ofItemAtPath: folder.path)
        }
        catch {
            /* Untouched, the key may be pruned after `staleAfter`, and the next check of it indexes the SDK again. */
        }
    }

    /*
     An `flock` on a key folder's `lock` file, shared for a reader or a publisher, exclusive for the prune, released when
     this is. Nil when the folder is not there, or the lock is held exclusive and the caller would not wait.
     */
    final class KeyLock {
        private let descriptor: Int32

        init?(folder: URL, exclusive: Bool, waiting: Bool = true) {
            let opened = unsafe open(folder.appendingPathComponent("lock").path, O_CREAT | O_RDWR, 0o644)
            guard opened >= 0 else { return nil }
            guard flock(opened, (exclusive ? LOCK_EX : LOCK_SH) | (waiting ? 0 : LOCK_NB)) == 0 else {
                close(opened)
                return nil
            }
            descriptor = opened
        }

        deinit {
            close(descriptor)
        }
    }

    /*
     Removes a seed being made that will not be, a link not swapped in, or a seed no longer current. Nothing reads any
     of them: a reader takes only the folder `current` names, so one left behind costs only its space.
     */
    private static func discard(_ item: URL) {
        do {
            try FileManager.default.removeItem(at: item)
        }
        catch {
            /* Left for the next publish's prune, or the user's cache sweep; no reader reaches it. */
        }
    }
}

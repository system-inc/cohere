import Foundation

/*
 A scratch built at one path and read at another, started clean (#16h2y81). The compilers write absolute paths into
 what they keep in the scratch, and clang refuses a module read from anywhere but the path it was built at: each
 `.pcm` in a module cache records the cache's path, and one read from a moved cache fails with "was compiled with
 module cache path ..., but the path is currently ...", then "missing required module 'SwiftShims'", a type error in
 no file. Shackler's integrate job J-cexajz5 read exactly that from a kept cache linked into a tree at a new path,
 and any project whose folder moves with its `.cache` inside meets it.

 So the scratch names the path it was built for, in `built-for`, and a run whose scratch names another path, or none
 while it holds anything listed below, moves what records absolute paths aside and removes it before anything is
 built. The path is the scratch's as the run hands it to the compilers (`--scratch-path`, and through it
 `-module-cache-path`), never resolved: clang compares the path it was given, so a cache reached through a link from
 a new tree is at a new path to it though the folder resolves to the same place, and that was the job's case. A tree
 reached by two spellings of its path, a folder and a link to it, is reset on each switch between them, a cold check
 clang itself would not ask for while both spellings lead to the folder: a run through a link with the stamp resolved
 read no error. It is the price of telling a move by the path alone, since the job's moved tree resolved to the
 folder it was built in.

 Reset, in the root's scratch and in each local package's (`local/<package>`), which are SwiftPM scratches too:
 - `out`, the build server's prepare: the module cache, the build descriptions, the products and their modules;
 - `check`, the frontend check's diagnostics records and the interfaces it emitted, with their ledger;
 - `index-store`, whose units name each file by its absolute path;
 - `plugins`, the build-tool plugins SwiftPM compiled, beside a module cache of their own;
 - `check-commands.json`, the compile arguments the check kept, every path in them absolute.
 And in the root's alone: `scripts`, the standalone scripts' check, laid out as a package's, and `xcode-build`, an
 Xcode root's derived data, which holds its own `ModuleCache.noindex`.

 Kept, since each is keyed by what it read or holds nothing a move changes: the dependencies' clones (`checkouts`,
 `repositories`, `artifacts`, `prebuilts`, `xcode-packages`) and SwiftPM's state beside them, which SwiftPM rewrites
 as it resolves; the verdict stores (`lint-verdicts.json`, `format-verdicts.json`), keyed by each file's bytes; the
 build-input snapshots and the bodies-only answers, whose key holds the check's arguments, absolute paths among them,
 so after a move they match nothing and are written again; the package description, kept by each package's absolute
 root; and the Xcode settings, kept against a fingerprint of what they were read from.

 Two runs may start on one scratch together, and a tree may be linked to a cache another tree's run is using. Every
 run holds a shared `flock` on `built-for.lock` for as long as it runs, and a reset takes it exclusive, so a reset
 waits for every run still building at the old path, and no run builds until the reset is done. Converting a `flock`
 releases it first, so after taking it shared again a run reads the stamp again, and resets again when another
 tree's run reset in between.

 The stamp is written only once everything listed is moved aside. A reset that left an entry where it was, or one
 that could not take the lock exclusive, leaves the stamp as it found it, so the next run resets again, and the types
 record says which entry stayed and why, so a false error that follows can be traced to it. A stamp written over a
 module cache that stayed would vouch for it to every later run, and the false error would never clear.

 The scratch's `tmp` is the `TMPDIR` every SwiftPM process a run starts is handed (#m3rm9ze): `swift package
 describe` and `dump-package` (`PackageModel`), the build server (`BuildServerClient`), and an Xcode root's xcodebuild
 (`XcodeTypesPhase.runXcodebuild`). Each makes a `TemporaryDirectory.XXXXXX` in its `TMPDIR` that it never removes:
 measured 2026-12-15 with Swift 6.4, a cold check of cohere-swift's own package left 8 such folders in the system's
 temporary directory and an interface edit 5 more, which piled up by the hundred thousand on one Mac with the
 driver's. The folder is one path per scratch, never a fresh one per run: SwiftPM keys each build-tool plugin's
 compile and its manifest cache on its whole environment (`BuildServerClient.environment`), and xcodebuild its build
 description, so a `TMPDIR` that moved every run would compile them again every run. The last run on the scratch to
 end empties it (`endRun`). SwiftPM keeps its lock files in its `TMPDIR` too, so its locks on what every scratch
 shares, `~/.swiftpm`, the manifest cache and the cache of cloned repositories, exclude only the runs on this scratch.
 */
final class ScratchRelocation: Sendable {
    /* The file in the scratch that names the path it was built for. */
    static let stampName = "built-for"

    /* The file every run on the scratch holds a lock on. */
    static let lockName = "built-for.lock"

    /* What each SwiftPM scratch holds that records absolute paths, the root's and each local package's. */
    static let resetInEachScratch = ["out", "check", "index-store", "plugins", "check-commands.json"]

    /* What the root's scratch alone holds that records absolute paths. */
    static let resetInRoot = ["scripts", "xcode-build"]

    /* The folder a reset moves into, named for it, so a removal a run did not finish is finished by the next. */
    static let asidePrefix = "moved-aside-"

    /* The words the types record begins with after a reset. */
    static let startedCleanWords = "the scratch was started clean"

    /* The words it begins with when a scratch built for another path could not be reset, and the run built on it. */
    static let notResetWords = "could not reset a scratch"

    /*
     How many times a run resets before it builds on what the scratch holds: one, unless another tree's run reset
     between this one's reset and its shared lock. Two trees taking turns that closely is a cache shared on purpose,
     and the compiler then says what it refuses.
     */
    static let attempts = 3

    /* The folder in the scratch SwiftPM's processes and xcodebuild are handed as `TMPDIR`. */
    static let temporaryName = "tmp"

    private let descriptor: Int32
    private let scratchPath: URL

    /*
     What the claim did, in the types record's words: the reset, or why the scratch could not be reset. Nil when it was
     already built for this path, or held nothing to reset.
     */
    let recordWords: String?

    /*
     The scratch claimed for one run at `scratchPath`, reset first when it was built for another path, and held shared
     until this is released. Nil when the scratch or its lock cannot be made, and then the run goes on as before.
     `lockExclusive` takes the lock exclusive and answers why it could not, and `move` moves one entry aside: a test
     hands its own to make either fail, which nothing else can do on demand.
     */
    init?(
        scratchPath: URL,
        lockExclusive: (Int32) -> String? = { flock($0, LOCK_EX) == 0 ? nil : ScratchRelocation.lastSystemError() },
        move: (URL, URL) throws -> Void = { try FileManager.default.moveItem(at: $0, to: $1) },
    ) {
        do {
            try FileManager.default.createDirectory(at: scratchPath, withIntermediateDirectories: true)
        }
        catch {
            return nil
        }
        let opened = unsafe open(scratchPath.appendingPathComponent(Self.lockName).path, O_CREAT | O_RDWR, 0o644)
        guard opened >= 0 else { return nil }
        guard flock(opened, LOCK_SH) == 0 else {
            close(opened)
            return nil
        }
        var words: String?
        var attempt = 0
        while Self.stamp(in: scratchPath) != scratchPath.path, attempt < Self.attempts {
            attempt += 1
            /* A lock that cannot be taken exclusive leaves the scratch as it is, held shared, and says so. */
            if let refused = lockExclusive(opened) {
                if !Self.entriesToReset(in: scratchPath).isEmpty {
                    let scratch = Self.builtForWords(Self.stamp(in: scratchPath))
                    let why = "the lock \(Self.lockName) could not be taken exclusive: \(refused)"
                    words = "\(Self.notResetWords) \(scratch): \(why)"
                }
                break
            }
            let builtFor = Self.stamp(in: scratchPath)
            var leftUnstamped = false
            if builtFor != scratchPath.path {
                let reset = Self.moveAside(scratchPath: scratchPath, move: move)
                let removed = reset.moved.isEmpty ? "" : "removed \(reset.moved.joined(separator: ", "))"
                if reset.stayed.isEmpty {
                    if !reset.moved.isEmpty {
                        let why = Self.whyWords(builtFor, scratchPath: scratchPath)
                        words = "\(Self.startedCleanWords), since \(why): \(removed)"
                    }
                    do {
                        try Data(scratchPath.path.utf8).write(
                            to: scratchPath.appendingPathComponent(Self.stampName),
                            options: .atomic,
                        )
                    }
                    catch {
                        /* Unstamped, so the next run starts clean again: slower, and still right. */
                    }
                }
                else {
                    /* Unstamped, so the next run tries again; another try now would meet what stopped this one. */
                    leftUnstamped = true
                    let stayed = reset.stayed.joined(separator: ", ")
                    let scratch = Self.builtForWords(builtFor)
                    let what = ["could not move aside \(stayed)", removed].filter { !$0.isEmpty }
                    words = "\(Self.notResetWords) \(scratch): \(what.joined(separator: "; "))"
                }
            }
            /* One that cannot be taken shared again stays exclusive, holding every other run off until this ends. */
            guard flock(opened, LOCK_SH) == 0, !leftUnstamped else { break }
        }
        descriptor = opened
        self.scratchPath = scratchPath
        recordWords = words
        Self.removeMovedAside(in: scratchPath)
    }

    deinit {
        close(descriptor)
    }

    /*
     The run's last step on its scratch: the shared lock let go, then taken exclusive without waiting, and only when
     that succeeds, no other run holding the scratch, the scratch's `tmp` emptied. A run still holding it keeps its
     SwiftPM's folders and lock files, and empties them as it ends itself, so the last run out empties it. Held
     exclusive, no run starts on the scratch while it empties, since each takes the lock shared before it starts
     SwiftPM. Let go explicitly first, since a conversion that fails may keep the shared lock, and two runs ending
     together would then each see the other's and neither would empty.
     */
    func endRun() {
        guard flock(descriptor, LOCK_UN) == 0, flock(descriptor, LOCK_EX | LOCK_NB) == 0 else { return }
        Self.emptyTemporaryDirectory(scratchPath: scratchPath)
    }

    /*
     The scratch's `tmp`, SwiftPM's `TMPDIR`, made when missing; nil when it cannot be made, and SwiftPM is then handed
     the `TMPDIR` it would have had.
     */
    static func madeTemporaryDirectory(scratchPath: URL) -> URL? {
        let folder = scratchPath.appendingPathComponent(temporaryName, isDirectory: true)
        do {
            try FileManager.default.createDirectory(at: folder, withIntermediateDirectories: true)
        }
        catch {
            return nil
        }
        return folder
    }

    /*
     Every entry in the scratch's `tmp` removed by name, the folder kept: a folder file by file
     (`ScratchPrune.removeTree`), anything else, a lock file or a link, alone, never followed.
     */
    static func emptyTemporaryDirectory(scratchPath: URL) {
        let folder = scratchPath.appendingPathComponent(temporaryName, isDirectory: true)
        let keys: [URLResourceKey] = [.isDirectoryKey, .isSymbolicLinkKey]
        let entries =
            (try? FileManager.default.contentsOfDirectory(at: folder, includingPropertiesForKeys: keys)) ?? []
        for entry in entries {
            let values = try? entry.resourceValues(forKeys: Set(keys))
            if values?.isDirectory == true, values?.isSymbolicLink != true {
                _ = ScratchPrune.removeTree(entry)
                continue
            }
            do {
                try FileManager.default.removeItem(at: entry)
            }
            catch {
                /* Left for the next run to empty: a few bytes in cohere's own cache, never the run's answer. */
            }
        }
    }

    /* The path the scratch names, nil when it names none. */
    static func stamp(in scratchPath: URL) -> String? {
        try? String(contentsOf: scratchPath.appendingPathComponent(stampName), encoding: .utf8)
    }

    /* Why a scratch is reset: the path it names, or that it names none. */
    static func whyWords(_ builtFor: String?, scratchPath: URL) -> String {
        builtFor.map { "it was built for \($0) and is now at \(scratchPath.path)" }
            ?? "it named no path it was built for"
    }

    /* The scratch a reset could not happen in, by the path it names or that it names none. */
    static func builtForWords(_ builtFor: String?) -> String {
        builtFor.map { "built for \($0)" } ?? "that names no path it was built for"
    }

    /* Everything listed to reset that the scratch holds, in the root's scratch and each local package's. */
    static func entriesToReset(in scratchPath: URL) -> [URL] {
        let manager = FileManager.default
        let locals =
            (try? manager.contentsOfDirectory(
                at: scratchPath.appendingPathComponent("local", isDirectory: true),
                includingPropertiesForKeys: nil,
            )) ?? []
        let entries =
            resetInRoot.map { scratchPath.appendingPathComponent($0) }
            + ([scratchPath] + locals.sorted { $0.path < $1.path }).flatMap { scratch in
                resetInEachScratch.map { scratch.appendingPathComponent($0) }
            }
        return entries.filter { (try? manager.attributesOfItem(atPath: $0.path)) != nil }
    }

    /* What one reset moved aside, and what stayed with why, each by its path below the scratch. */
    struct Reset {
        var moved: [String] = []
        var stayed: [String] = []
    }

    /*
     Everything listed to reset that the scratch holds, moved with `move` into a folder of its own in the scratch, one
     rename each, so no run that starts after reads any of it whether or not the removal ends. Both lists are empty
     when the scratch holds none of it: a new scratch, or one only a run that kept nothing but verdicts wrote.
     */
    static func moveAside(scratchPath: URL, move: (URL, URL) throws -> Void) -> Reset {
        let aside = scratchPath.appendingPathComponent("\(asidePrefix)\(UUID().uuidString)", isDirectory: true)
        var reset = Reset()
        for (index, entry) in entriesToReset(in: scratchPath).enumerated() {
            let name = String(entry.path.dropFirst(scratchPath.path.count + 1))
            do {
                try FileManager.default.createDirectory(at: aside, withIntermediateDirectories: true)
                try move(entry, aside.appendingPathComponent("\(index)-\(entry.lastPathComponent)"))
                reset.moved.append(name)
            }
            catch {
                reset.stayed.append("\(name) (\(error.localizedDescription))")
            }
        }
        return reset
    }

    /* What the system call that just failed said, by its `errno`. */
    static func lastSystemError() -> String {
        let code = errno
        return POSIXErrorCode(rawValue: code).map { POSIXError($0).localizedDescription } ?? "errno \(code)"
    }

    /* Removes every folder a reset moved aside, this run's and any one an earlier run left. Nothing reads them. */
    static func removeMovedAside(in scratchPath: URL) {
        let entries =
            (try? FileManager.default.contentsOfDirectory(at: scratchPath, includingPropertiesForKeys: nil)) ?? []
        for entry in entries where entry.lastPathComponent.hasPrefix(asidePrefix) {
            _ = ScratchPrune.removeTree(entry)
        }
    }
}

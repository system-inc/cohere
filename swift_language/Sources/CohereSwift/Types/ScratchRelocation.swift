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
 reached by two spellings of its path, one run through each, is reset on each change for the same reason: clang
 would refuse the other spelling's modules too.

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

    /*
     How many times a run resets before it builds on what the scratch holds: one, unless another tree's run reset
     between this one's reset and its shared lock. Two trees taking turns that closely is a cache shared on purpose,
     and the compiler then says what it refuses.
     */
    static let attempts = 3

    private let descriptor: Int32

    /* What the reset did, in the types record's words, nil when the scratch was already built for this path. */
    let startedClean: String?

    /*
     The scratch claimed for one run at `scratchPath`, reset first when it was built for another path, and held shared
     until this is released. Nil when the scratch or its lock cannot be made, and then the run goes on as before.
     */
    init?(scratchPath: URL) {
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
            /* A lock that cannot be taken exclusive leaves the scratch as it is, held shared, as before this existed. */
            guard flock(opened, LOCK_EX) == 0 else { break }
            let builtFor = Self.stamp(in: scratchPath)
            if builtFor != scratchPath.path {
                words = Self.moveAside(scratchPath: scratchPath, builtFor: builtFor) ?? words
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
            /* One that cannot be taken shared again stays exclusive, which holds every other run off until this one ends. */
            guard flock(opened, LOCK_SH) == 0 else { break }
        }
        descriptor = opened
        startedClean = words
        Self.removeMovedAside(in: scratchPath)
    }

    deinit {
        close(descriptor)
    }

    /* The path the scratch names, nil when it names none. */
    static func stamp(in scratchPath: URL) -> String? {
        try? String(contentsOf: scratchPath.appendingPathComponent(stampName), encoding: .utf8)
    }

    /*
     Everything listed to reset that the scratch holds, moved into a folder of its own in the scratch, one rename each,
     so no run that starts after reads any of it whether or not the removal ends. Nil when the scratch holds none of it:
     a new scratch, or one only a run that kept nothing but verdicts wrote.
     */
    static func moveAside(scratchPath: URL, builtFor: String?) -> String? {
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
        let present = entries.filter { (try? manager.attributesOfItem(atPath: $0.path)) != nil }
        guard !present.isEmpty else { return nil }
        let aside = scratchPath.appendingPathComponent("\(asidePrefix)\(UUID().uuidString)", isDirectory: true)
        var moved: [String] = []
        var stayed: [String] = []
        for (index, entry) in present.enumerated() {
            let name = String(entry.path.dropFirst(scratchPath.path.count + 1))
            do {
                try manager.createDirectory(at: aside, withIntermediateDirectories: true)
                try manager.moveItem(
                    at: entry,
                    to: aside.appendingPathComponent("\(index)-\(entry.lastPathComponent)"),
                )
                moved.append(name)
            }
            catch {
                stayed.append("\(name) (\(error.localizedDescription))")
            }
        }
        let why =
            builtFor.map { "it was built for \($0) and is now at \(scratchPath.path)" }
            ?? "it named no path it was built for"
        var words = "\(startedCleanWords), since \(why)"
        if !moved.isEmpty {
            words += ": removed \(moved.joined(separator: ", "))"
        }
        if !stayed.isEmpty {
            words += "; could not move aside \(stayed.joined(separator: ", "))"
        }
        return words
    }

    /* Removes every folder a reset moved aside, this run's and any an earlier run left unfinished. Nothing reads them. */
    static func removeMovedAside(in scratchPath: URL) {
        let entries =
            (try? FileManager.default.contentsOfDirectory(at: scratchPath, includingPropertiesForKeys: nil)) ?? []
        for entry in entries where entry.lastPathComponent.hasPrefix(asidePrefix) {
            _ = ScratchPrune.removeTree(entry)
        }
    }
}

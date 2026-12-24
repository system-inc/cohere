import Foundation

/*
 What a check of a package reads from its folders, taken from SwiftPM's own description of it (#5ssmnpm), never
 guessed from a folder's name: each target's folder whole, git-ignored files and all, since a target compiles and
 copies what is in its folder whatever git says; each resource and header search path a target names, through any
 link; what a C-family target's sources and module maps read outside its folder (`CFamilyReads`); each package's
 manifests; and its `Packages/`, where `swift package edit` puts a dependency the build then reads. The packages are
 the root, its local packages and its path dependencies outside it, each by its own description. The build-input
 snapshot and the inputs record both walk these, so a folder beside the targets that no build reads moves neither.

 Before, both walked each package's whole folder. On one large app that named nearly half a million paths, nearly all of
 them in a git-ignored folder of data the running app rewrites every few minutes. No run replayed, every run checked
 every file again because a file that is not Swift had moved, and the two walks and their stores cost about 21s of each
 run, measured Dec 2.

 It fails closed. A package whose build may read a file its description cannot bound keeps the whole walk of its
 folder, and `wholeWalks` says which and why, which the run prints in one line:
 - a target applying a build tool or prebuild plugin, which runs code that can read any file;
 - a target whose compile flags may read a file (`firstFlagThatMayRead(_:)`);
 - a target whose kind SwiftPM's description does not give, or gives as one not known here (`moduleTypes`), since it may
   be a C-family one, which only the scan can bound;
 - a C-family target reading a file the scan cannot place: an include climbing with `..` that resolves nowhere, or one
   by a macro this build defines (`CFamilyReads`);
 - a path dependency SwiftPM could not describe (`PackageModel.outsidePackages`).
 The plugins that count are those a target of the root, of a local package or of a path dependency applies, wherever
 the plugin itself comes from: run for one of those targets, it is handed that package's folder. A remote dependency's
 plugin, applied to its own package's targets as mlx-swift's `CudaBuild` is to `Cmlx`, is bounded by its pins, as that
 package's sources already are: its checkout lives in cohere-swift's hidden scratch, which no walk of the package ever
 covered, and `Package.resolved` names its revision. So leaving it out narrows nothing a walk ever guarded. The gap it
 leaves is the one there always was: a remote plugin that reads the root's files by absolute path was never covered by
 any walk, and still is not.

 An Xcode root keeps the whole walk of its folder, as before: its project can read any file, and its description is
 not SwiftPM's.
 */
struct BuildInputRoots: Equatable {
    /* The folders walked whole and the files named alone, absolute, none inside another. */
    var roots: [URL]
    /* Each package that keeps the whole walk of its folder, and why, one sentence each, the path dependencies outside the package in one. */
    var wholeWalks: [String]

    init(package: PackageModel) {
        guard package.projectKind == .swiftPackage else {
            roots = Self.disjoint(package.allPackages.flatMap { [$0.root] + $0.pathDependencyRoots })
            wholeWalks = []
            return
        }
        var roots: [URL] = []
        var wholeWalks: [String] = []
        let members = package.allPackages + package.outsidePackages
        let scans = members.map { member in
            member.targets.filter(CFamilyReads.scans).map { (target: $0, reads: CFamilyReads(target: $0)) }
        }
        /* Across every target, since a header one target includes can define a macro another includes by. */
        let defined = Set(scans.joined().flatMap(\.reads.defined)).union(
            members.flatMap(\.targets).flatMap { $0.defines + Self.macrosDefined(by: $0.unsafeCompileFlags) }
        )
        for (member, memberScans) in zip(members, scans) {
            if let reason = Self.unbounded(member, scans: memberScans, defined: defined) {
                roots.append(member.root)
                wholeWalks.append("\(member.name) keeps the whole walk of its folder: \(reason)")
            }
            else {
                roots += Self.bounded(member) + memberScans.flatMap(\.reads.outside)
            }
        }
        let described = Set(members.map { $0.root.resolvingSymlinksInPath().path })
        var undescribed: [String] = []
        for dependency in members.flatMap(\.pathDependencyRoots)
        where !described.contains(dependency.resolvingSymlinksInPath().path) {
            roots.append(dependency)
            if !undescribed.contains(RunInputs.path(dependency)) {
                undescribed.append(RunInputs.path(dependency))
            }
        }
        /* One sentence for them all, so a run says it in one line however many there are. */
        if !undescribed.isEmpty {
            wholeWalks.append(
                undescribed.count == 1
                    ? "\(undescribed[0]) keeps the whole walk of its folder: a path dependency SwiftPM could not describe"
                    : "\(undescribed.joined(separator: ", ")) keep the whole walk of their folders: path dependencies SwiftPM could not describe"
            )
        }
        self.roots = Self.disjoint(roots)
        self.wholeWalks = wholeWalks
    }

    /* `roots` less any inside another or the same as another, by where its links lead. */
    static func disjoint(_ roots: [URL]) -> [URL] {
        var seen = Set<String>()
        return roots.filter { root in
            !roots.contains { other in PackageModel.isInside(root, other) }
                && seen.insert(root.resolvingSymlinksInPath().path).inserted
        }
    }

    /*
     Why a package's build may read a file its description cannot bound, or nil when it reads only what `bounded(_:)`
     names and its C-family targets' `scans` place. `defined` is every macro anything this build compiles defines.
     */
    static func unbounded(
        _ package: PackageModel,
        scans: [(target: PackageModel.Target, reads: CFamilyReads)],
        defined: Set<String>,
    ) -> String? {
        for target in package.targets {
            if let plugin = target.plugins.first {
                return "target \(target.name) applies the build plugin \(plugin), which can read any file"
            }
            if let flag = firstFlagThatMayRead(target.unsafeCompileFlags) {
                return "target \(target.name)'s unsafe flag \(flag) may read any file"
            }
            guard let moduleType = target.moduleType, moduleTypes.contains(moduleType) else {
                return
                    "target \(target.name) is of a kind not known here (\(target.moduleType ?? "SwiftPM names none")), so what it may read outside its folder is not known"
            }
        }
        for scan in scans {
            if let reason = scan.reads.unbounded {
                return "target \(scan.target.name): \(reason)"
            }
            if let macro = scan.reads.macroOperands.keys.sorted().first(where: defined.contains),
                let file = scan.reads.macroOperands[macro]
            {
                return
                    "target \(scan.target.name): \(file) includes the macro \(macro), which this build defines, so what it reads cannot be placed"
            }
        }
        return nil
    }

    /* Every kind of target `describe` names, its `module_type` (SwiftPM 6.3.3 and 6.4.2). */
    static let moduleTypes: Set<String> = [
        "SwiftTarget", "ClangTarget", "BinaryTarget", "PluginTarget", "SystemLibraryTarget",
    ]

    /* What a package whose build reads only what its description names reads from its folders. See the header. */
    static func bounded(_ package: PackageModel) -> [URL] {
        var roots = manifests(of: package.root) + [package.root.appendingPathComponent("Packages", isDirectory: true)]
        for target in package.targets {
            roots.append(target.directory)
            roots += target.resources
            roots += target.headerSearchPaths
        }
        return roots
    }

    /*
     A package's manifests: `Package.swift`, named there or absent, and each `Package@swift-6.2.swift` beside it, which
     SwiftPM reads in its place for a matching toolchain. Its `Package.resolved` is keyed by content where it decides a
     build, the root's, and named by the inputs record for every package.
     */
    static func manifests(of root: URL) -> [URL] {
        let names = (try? FileManager.default.contentsOfDirectory(atPath: root.path)) ?? []
        let versioned = names.filter { $0.hasPrefix("Package@swift-") && $0.hasSuffix(".swift") }.sorted()
        return (["Package.swift"] + versioned).map { root.appendingPathComponent($0) }
    }

    /*
     The first of a target's compile flags that may read a file, or nil when none can. A flag reads nothing when it is,
     whole, an optimization level, a define, a warning, a debug-information level, a language standard, a CPU or a
     feature switched on or off, and names no path. A bare word reads nothing only as the value of a flag that takes one
     apart, a define's or a feature's name; any other is an input the compiler reads, as `["-O", "Extra.swift"]` hands it
     `Extra.swift`. Anything else may read a file, a search path, a response file, a flag handed through to another tool,
     so it fails closed. Flags are matched whole, or by a family whose prefix ends where the family does: `-w` alone,
     never `-working-directory`.
     */
    static func firstFlagThatMayRead(_ flags: [String]) -> String? {
        var valueExpected = false
        for flag in flags {
            if flag.contains("/") || flag.hasPrefix("@") {
                return flag
            }
            if valueExpected {
                valueExpected = false
                continue
            }
            guard flagsReadingNothing.contains(where: { flag.wholeMatch(of: $0) != nil }) else {
                return flag
            }
            valueExpected = flagsTakingAValue.contains(flag)
        }
        return nil
    }

    /* The compile flags that read no file, each matched whole. See `firstFlagThatMayRead(_:)`. Made on each read, since a `Regex` is not `Sendable` to keep. */
    static var flagsReadingNothing: [Regex<Substring>] {
        [
            #/-O(?:[0-3sz]|fast|none|size|unchecked)?/#,
            #/-g(?:[0-3]|none|line-tables-only|dwarf-types)?/#,
            #/-[DU](?:[A-Za-z_]\w*(?:=.*)?)?/#,
            #/-W(?!l,|p,|a,)[\w=+-]+/#,
            #/-w|-wmo|-whole-module-optimization|-suppress-warnings|-warnings-as-errors|-warn-[a-z-]+/#,
            #/-std=[\w+]+|-m(?:arch|cpu|tune)=[\w.+-]+/#,
            #/-(?:enable|disable)-[a-z-]+|-strict-[a-z-]+(?:=[a-z]+)?|-swift-version/#,
            #/-ffast-math|-fno-[\w-]+/#,
        ]
    }

    /* The flags among those that take their value as the next word. */
    static let flagsTakingAValue: Set<String> = [
        "-D", "-U", "-enable-experimental-feature", "-enable-upcoming-feature", "-swift-version",
    ]

    /* The macros compile flags define, `-DNAME`, `-DNAME=value` and `-D NAME`. */
    static func macrosDefined(by flags: [String]) -> [String] {
        var macros: [String] = []
        for (index, flag) in flags.enumerated() where flag.hasPrefix("-D") {
            let definition =
                flag == "-D" ? (index + 1 < flags.count ? flags[index + 1] : "") : String(flag.dropFirst(2))
            macros.append(String(definition.prefix { $0 != "=" }))
        }
        return macros
    }
}

import Foundation

/*
 What a check of a package reads from its folders, taken from SwiftPM's own description of it (#5ssmnpm), never
 guessed from a folder's name: each target's folder whole, git-ignored files and all, since a target compiles and
 copies what is in its folder whatever git says; each resource and header search path a target names, through any
 link; each package's manifests; and its `Packages/`, where `swift package edit` puts a dependency the build then reads.
 The build-input snapshot and the inputs record both walk these, so a folder beside the targets that no build reads
 moves neither.

 Before, both walked each package's whole folder. On ahraos-presence that named 463,720 paths, 431,986 of them under
 its git-ignored `Local/`, data the running app rewrites every few minutes. No run replayed, every run checked all
 1,379 files again because a file that is not Swift had moved, and the two walks and their stores cost about 21s of
 each run, measured Dec 2.

 It fails closed. A package whose build may read a file its description cannot bound keeps the whole walk of its
 folder, and `wholeWalks` says which and why, which the run prints in one line:
 - a target applying a build tool or prebuild plugin, which runs code that can read any file;
 - a target whose compile flags may read a file (`firstFlagThatMayRead(_:)`);
 - a path dependency outside the package, which nothing here describes, since `PackageModel` loads only those inside.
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
        var roots: [URL] = []
        var wholeWalks: [String] = []
        let members = package.allPackages
        for member in members {
            if package.projectKind != .swiftPackage {
                roots.append(member.root)
            }
            else if let reason = Self.unbounded(member) {
                roots.append(member.root)
                wholeWalks.append("\(member.name) keeps the whole walk of its folder: \(reason)")
            }
            else {
                roots += Self.bounded(member)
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
        /* One line for them all: a package beside its libraries, as ahraos-presence's tools are, depends on several. */
        if package.projectKind == .swiftPackage, !undescribed.isEmpty {
            wholeWalks.append(
                undescribed.count == 1
                    ? "\(undescribed[0]) keeps the whole walk of its folder: a path dependency outside the package, which no description here bounds"
                    : "\(undescribed.joined(separator: ", ")) keep the whole walk of their folders: path dependencies outside the package, which no description here bounds"
            )
        }
        var seen = Set<String>()
        self.roots = roots.filter { root in
            !roots.contains { other in PackageModel.isInside(root, other) }
                && seen.insert(root.resolvingSymlinksInPath().path).inserted
        }
        self.wholeWalks = wholeWalks
    }

    /* Why a package's build may read a file its description cannot bound, or nil when it reads only what `bounded(_:)` names. */
    static func unbounded(_ package: PackageModel) -> String? {
        for target in package.targets {
            if let plugin = target.plugins.first {
                return "target \(target.name) applies the build plugin \(plugin), which can read any file"
            }
            if let flag = firstFlagThatMayRead(target.unsafeCompileFlags) {
                return "target \(target.name)'s unsafe flag \(flag) may read any file"
            }
        }
        return nil
    }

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
     The first of a target's compile flags that may read a file, or nil when none can. A flag reads nothing when it is an
     optimization level, a define, a warning, a debug-information level, a language standard, a CPU or a feature switched
     on or off, and names no path; a word after such a flag, a feature's name, reads nothing either. Anything else may
     read a file: a search path, a response file, a flag handed through to another tool, so it fails closed.
     */
    static func firstFlagThatMayRead(_ flags: [String]) -> String? {
        var afterFlagReadingNothing = false
        for flag in flags {
            let readsNothing: Bool
            if flag.contains("/") || flag.hasPrefix("@") {
                readsNothing = false
            }
            else if flag.hasPrefix("-") {
                readsNothing =
                    flagsReadingNothing.contains { flag.hasPrefix($0) }
                    && !flagsHandedToAnotherTool.contains { flag.hasPrefix($0) }
            }
            else {
                readsNothing = afterFlagReadingNothing
            }
            if !readsNothing {
                return flag
            }
            afterFlagReadingNothing = flag.hasPrefix("-")
        }
        return nil
    }

    /* Prefixes of the compile flags that read no file. See `firstFlagThatMayRead(_:)`. */
    static let flagsReadingNothing = [
        "-O", "-D", "-U", "-W", "-w", "-g", "-std=", "-march=", "-mcpu=", "-mtune=", "-enable-", "-disable-",
        "-strict-", "-swift-version", "-suppress-warnings", "-ffast-math", "-fno-",
    ]

    /* Prefixes among those that hand what follows to the linker, the preprocessor or the assembler, which may read anything. */
    static let flagsHandedToAnotherTool = ["-Wl,", "-Wp,", "-Wa,"]
}

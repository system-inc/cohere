import Foundation

/*
 What a C, C++ or Objective-C target's build reads outside its folder, which no flag names (#5ssmnpm, cache's review):
 `#include "../../shared/config.h"` in a source, or `header "../../shared/x.h"` in a module map, reads a file in a
 folder no target, resource or header search path names. A walk of the target's folder misses an edit there, so the
 scan names each such file, and `BuildInputRoots` walks it beside the folder.

 Every file in the target's folder and its header search paths is read, whatever its extension, since Eigen's
 `Eigen/Dense` has none, and so is each file outside them the scan finds, for what that file includes in turn:
 - a quoted `#include`, `#include_next`, `#import`, `#embed` or `__has_include`, resolved as clang resolves it, from the
   including file's folder and then each search path. One that resolves outside the folders is named. One that resolves
   nowhere is a dependency's public header or the SDK's, unless it climbs with `..` or is absolute, which nothing here
   can place, so it fails closed;
 - an angle include climbing with `..`, which fails closed for the same reason; any other is found on a search path,
   a target's public headers or the SDK, each named already;
 - a module map's `header` and `umbrella` lines, the folder an umbrella names walked whole;
 - an include whose operand is a macro, which reads whatever the macro says. It fails closed when anything a check
   compiles defines the macro: a scanned file's `#define`, a target's `define` setting or a `-D` flag
   (`BuildInputRoots` judges across every target). One defined nowhere this scan reads counts as reading nothing,
   since an include of an undefined macro is an error wherever it is reached: Eigen's
   `#include EIGEN_MATRIXBASE_PLUGIN` is a hook a user's `-D` fills, and presence fills none. The gap this leaves is a
   macro defined in a header the scan doesn't read, the SDK's or a remote package's, that names a file in our own
   folders: those headers are pinned by the toolchain and Package.resolved, both in the key, so only an edit to the
   named file of ours would go unseen.
 A target of Swift alone is never scanned, so ahraos-presence pays for its one C++ target, MotionCorrection, alone.
 */
struct CFamilyReads: Equatable {
    /* The files and folders outside the target's folders its build reads, absolute. */
    var outside: [URL] = []
    /* Why what it reads cannot be placed, nil when it can. */
    var unbounded: String?
    /* The macros used as an include's operand, with a file that uses each. */
    var macroOperands: [String: String] = [:]
    /* The macros the scanned files define with `#define`. */
    var defined: Set<String> = []

    /* Whether a target is one the scan reads: C, C++ and Objective-C, and a system library's module map. */
    static func scans(_ target: PackageModel.Target) -> Bool {
        target.moduleType.map(["ClangTarget", "SystemLibraryTarget"].contains) ?? false
    }

    init(target: PackageModel.Target) {
        let folders = ([target.directory] + target.headerSearchPaths).map { $0.resolvingSymlinksInPath() }
        let searchPaths = [target.directory.appendingPathComponent("include")] + target.headerSearchPaths
        var pending = folders.flatMap(Self.files(under:))
        var scanned = Set<String>()
        func isInsideFolders(_ url: URL) -> Bool {
            folders.contains { url.path == $0.path || url.path.hasPrefix($0.path + "/") }
        }
        while let file = pending.popLast(), unbounded == nil {
            guard scanned.insert(file.path).inserted, let text = Self.text(of: file) else { continue }
            let directory = file.deletingLastPathComponent()
            for reference in Self.references(in: text, moduleMap: file.lastPathComponent.hasSuffix(".modulemap")) {
                switch reference {
                    case .macro(let name):
                        macroOperands[name] = macroOperands[name] ?? RunInputs.path(file)
                    case .defines(let name):
                        defined.insert(name)
                    case .angle(let path):
                        if path.contains("..") {
                            unbounded =
                                "\(RunInputs.path(file)) includes <\(path)>, which climbs where nothing here can place it"
                        }
                    case .quoted(let path, let readOnward):
                        let candidates =
                            path.hasPrefix("/")
                            ? [URL(fileURLWithPath: path)]
                            : ([directory] + searchPaths).map { $0.appendingPathComponent(path).standardizedFileURL }
                        guard
                            let found = candidates.first(where: { FileManager.default.fileExists(atPath: $0.path) })?
                                .resolvingSymlinksInPath()
                        else {
                            if path.hasPrefix("/") || path.contains("..") {
                                unbounded = "\(RunInputs.path(file)) reads \"\(path)\", which nothing here can place"
                            }
                            continue
                        }
                        guard !isInsideFolders(found) else { continue }
                        if !outside.contains(found) {
                            outside.append(found)
                        }
                        if readOnward {
                            pending += Self.files(under: found)
                        }
                }
            }
        }
    }

    /* One thing a file names: a quoted path, an angle path, a macro used as an include, or a macro it defines. */
    enum Reference: Equatable {
        /* `scanned` is whether what it names is read for what it includes in turn: not an `#embed`'s bytes. */
        case quoted(String, scanned: Bool)
        case angle(String)
        case macro(String)
        case defines(String)
    }

    /* What a file's text names, a module map's by its `header` and `umbrella` lines, any other's by its directives. */
    static func references(in text: String, moduleMap: Bool) -> [Reference] {
        if moduleMap {
            return text.matches(of: #/\b(?:header|umbrella)\s+"([^"]+)"/#).map { .quoted(String($0.1), scanned: true) }
        }
        /*
         Directives are read by hand, and only a line holding `__has_` meets an expression: every line through the
         expressions took 28s over MotionCorrection's vendored Eigen on a loaded Mac, measured Dec 2.
         */
        var references: [Reference] = []
        let blank: (Character) -> Bool = { $0 == " " || $0 == "\t" }
        for line in text.split(whereSeparator: \.isNewline) {
            let leading = line.drop(while: blank)
            if leading.first == "#" {
                let directive = leading.dropFirst().drop(while: blank)
                let word = directive.prefix { $0.isLetter || $0 == "_" }
                let rest = directive.dropFirst(word.count).drop(while: blank)
                switch word {
                    case "define":
                        let name = rest.prefix { $0.isLetter || $0.isNumber || $0 == "_" }
                        if !name.isEmpty {
                            references.append(.defines(String(name)))
                        }
                    case "include", "include_next", "import", "embed":
                        references += operand(String(rest), scanned: word != "embed")
                    default:
                        break
                }
            }
            if line.contains("__has_") {
                for check in line.matches(of: #/__has_(?:include_next|include|embed)\s*\(\s*([^)]*)\)/#) {
                    references += operand(String(check.1), scanned: true)
                }
            }
        }
        return references
    }

    /* An include's operand: `"path"`, `<path>` or a macro's name, the first word of one that is called. */
    static func operand(_ text: String, scanned: Bool) -> [Reference] {
        if let quoted = text.firstMatch(of: #/^"([^"]*)"/#) {
            return [.quoted(String(quoted.1), scanned: scanned)]
        }
        if let angle = text.firstMatch(of: #/^<([^>]*)>/#) {
            return [.angle(String(angle.1))]
        }
        if let macro = text.firstMatch(of: #/^([A-Za-z_]\w*)/#) {
            return [.macro(String(macro.1))]
        }
        return []
    }

    /* Every regular file at or under `url`, hidden ones and `.build` aside, or `url` itself when it is a file. */
    static func files(under url: URL) -> [URL] {
        guard FileManager.default.fileExists(atPath: url.path) else { return [] }
        guard RunInputs.isDirectory(url) else { return [url.resolvingSymlinksInPath()] }
        let walker = FileManager.default.enumerator(
            at: url.resolvingSymlinksInPath(),
            includingPropertiesForKeys: [.isRegularFileKey],
            options: [.skipsHiddenFiles],
        )
        var files: [URL] = []
        while let item = walker?.nextObject() as? URL {
            if item.lastPathComponent == ".build" {
                walker?.skipDescendants()
                continue
            }
            if (try? item.resourceValues(forKeys: [.isRegularFileKey]))?.isRegularFile == true {
                files.append(item.resolvingSymlinksInPath())
            }
        }
        return files
    }

    /* A file's text, its bytes read as UTF-8 with anything else replaced, or nil when it cannot be read. */
    static func text(of file: URL) -> String? {
        (try? Data(contentsOf: file, options: .mappedIfSafe)).map { String(decoding: $0, as: UTF8.self) }
    }
}

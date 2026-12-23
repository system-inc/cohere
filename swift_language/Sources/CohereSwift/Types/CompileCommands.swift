import Foundation

/*
 The compiler arguments the last check or build used for each Swift file, so sourcekitd checks a file exactly as
 the types phase did.

 A package's come from its check (#11fs5xp): the build server's `sourceKitOptions` for each module, the arguments
 SourceKit-LSP hands sourcekitd, kept in the scratch after every check (`store(scratchPath:)`) with prepare's own
 flags and the index unit taken off, as the frontend check runs them (`FrontendCheck.cleaned`). A run that does not
 check, the bodies-only path or a `--lint`, reads them back without starting the server.

 An Xcode root's come from its build. Swift 6.4's build system offers no supported way to ask for them: SwiftPM has no compile-commands output,
 and the build manifest names each compile without its arguments. The arguments are kept in the build
 description's `task-store.msgpack`, one MessagePack array per compile, shaped
 `["builtin-SwiftDriver", "--", <swiftc>, <arguments>...]`. That file is undocumented, so this reader
 trusts only that shape: it finds each array by its first string, decodes nothing but strings, and keeps a
 command only when it names a module and lists its files. Anything else is a loud failure, never an empty
 answer, because a command table that silently came back empty would leave every file unchecked. xcodebuild
 writes the same store, under its derived data rather than the scratch (`BuildLayout`).

 Measured on ahraos-macos: 24 arrays for 13 modules. The store repeats a command once per task that
 carries it, and an executable compiles twice (once normally, once testable for its tests, the testable
 one marked by `-entry-point-function-name`). A file takes the normal one when both list it.
 */
struct CompileCommands {
    /* One module's compile, reduced to what sourcekitd needs to type-check a file of it. */
    struct Command: Codable, Equatable {
        var moduleName: String
        /* Every argument for sourcekitd, the module's files included, driver-only flags removed. */
        var arguments: [String]
        var files: [String]
        var testable: Bool
    }

    /* The build left no record this reader recognises. */
    struct ReadFailure: Error, CustomStringConvertible {
        var description: String
    }

    let commands: [Command]
    private let commandForFile: [String: Int]

    init(commands: [Command]) {
        self.commands = commands
        var commandForFile: [String: Int] = [:]
        /* The normal compile first, so a file an executable and its testable twin both list takes the normal one. */
        for (index, command) in commands.enumerated().sorted(by: { !$0.element.testable && $1.element.testable }) {
            for file in command.files where commandForFile[file] == nil {
                commandForFile[file] = index
            }
        }
        self.commandForFile = commandForFile
    }

    /* The compile that built this file, or nil when the last build did not compile it. */
    func command(for file: URL) -> Command? {
        commandForFile[file.resolvingSymlinksInPath().path].map { commands[$0] }
    }

    /* The folder holding the build descriptions an xcodebuild into this derived data writes. */
    static func buildData(derivedData: URL) -> URL {
        derivedData.appendingPathComponent("Build/Intermediates.noindex/XCBuildData", isDirectory: true)
    }

    /* The commands the last check into this layout kept, or those of the newest build description an xcodebuild wrote. */
    static func read(layout: BuildLayout) throws -> CompileCommands {
        switch layout {
            case .check(let scratchPath):
                return try stored(scratchPath: scratchPath)
            case .xcode(let derivedData):
                return try readTaskStore(buildData: buildData(derivedData: derivedData))
        }
    }

    /*
     Every layout's commands that can be read, and why each that a check or build left could not be. A layout nothing was
     checked or built into is neither: a project with no scripts has no scripts' check.
     */
    static func readAll(layouts: [BuildLayout]) -> (tables: [CompileCommands], unread: [String]) {
        var tables: [CompileCommands] = []
        var unread: [String] = []
        for layout in layouts {
            do {
                tables.append(try read(layout: layout))
            }
            catch {
                let record =
                    switch layout {
                        case .check(let scratchPath): storeFile(scratchPath: scratchPath)
                        case .xcode(let derivedData): buildData(derivedData: derivedData)
                    }
                if FileManager.default.fileExists(atPath: record.path) {
                    unread.append("\(error)")
                }
            }
        }
        return (tables, unread)
    }

    /* Where a check keeps its modules' arguments, beside its records. */
    static func storeFile(scratchPath: URL) -> URL {
        scratchPath.appendingPathComponent("check-commands.json")
    }

    /* The commands the last check into this scratch kept. None is a failure, never an empty table, as for a task store. */
    static func stored(scratchPath: URL) throws -> CompileCommands {
        let file = storeFile(scratchPath: scratchPath)
        let commands: [Command]
        do {
            commands = try JSONDecoder().decode([Command].self, from: Data(contentsOf: file))
        }
        catch {
            throw ReadFailure(description: "no check kept its compile arguments at \(file.path): \(error)")
        }
        guard !commands.isEmpty else {
            throw ReadFailure(description: "the check that kept \(file.path) kept no module")
        }
        return CompileCommands(commands: commands)
    }

    /* Kept after a check, so the next run's in-process checks and typed rules read the arguments it checked with. */
    func store(scratchPath: URL) {
        do {
            try FileManager.default.createDirectory(at: scratchPath, withIntermediateDirectories: true)
            try FileWrite.atomically(JSONEncoder().encode(commands), to: Self.storeFile(scratchPath: scratchPath))
        }
        catch {
            /* Not kept, so the next run that needs them checks again: slower, and still right. */
        }
    }

    /*
     The built files in `scratchPath` these commands have the compiler read, by path, so a later run can tell that one
     is gone (`BuildInputSnapshot.reads`): every module map, overlay and explicit module map an argument names, every
     module an explicit map lists, and in each folder an argument searches (`-I`, `-F`), each Swift module it holds, a
     module's folder read for the module files inside it, each framework's modules, and its `module.modulemap`. Only
     what sits in the scratch: the SDK's and the toolchain's files are no check's to rebuild. One listing per folder,
     per module and per framework, never a walk, since the products folder holds the dependencies' build trees too.
     */
    func reads(inside scratchPath: URL) -> [String] {
        let manager = FileManager.default
        var folders = Set<String>()
        var named = Set<String>()
        for command in commands {
            var remaining = command.arguments[...]
            while let argument = remaining.popFirst() {
                /* The value of a flag the driver or clang reads, past the `-Xcc` or `-Xfrontend` that carries it. */
                func value() -> String? {
                    remaining = remaining.drop { ["-Xcc", "-Xfrontend"].contains($0) }
                    return remaining.popFirst()
                }
                if ["-I", "-F"].contains(argument), let folder = value() {
                    folders.insert(folder)
                }
                else if ["-vfsoverlay", "-ivfsoverlay"].contains(argument), let overlay = value() {
                    named.insert(overlay)
                }
                else if argument == "-explicit-swift-module-map-file", let map = value() {
                    named.insert(map)
                    let entries =
                        (try? Data(contentsOf: URL(fileURLWithPath: map))).flatMap {
                            try? JSONDecoder().decode([ExplicitModule].self, from: $0)
                        } ?? []
                    named.formUnion(entries.flatMap(\.paths))
                }
                else if argument.hasPrefix("-fmodule-map-file=") {
                    named.insert(String(argument.dropFirst("-fmodule-map-file=".count)))
                }
                else if argument.count > 2, ["-I/", "-F/"].contains(where: { argument.hasPrefix($0) }) {
                    folders.insert(String(argument.dropFirst(2)))
                }
            }
        }
        func listing(_ folder: String) -> [String] {
            ((try? manager.contentsOfDirectory(atPath: folder)) ?? []).map { "\(folder)/\($0)" }
        }
        func isFolder(_ path: String) -> Bool {
            (try? URL(fileURLWithPath: path).resourceValues(forKeys: [.isDirectoryKey]))?.isDirectory == true
        }
        /* A searched folder's modules: a module file, or a module's folder with one per architecture, and its map. */
        func modules(in folder: String) -> [String] {
            listing(folder).flatMap { entry -> [String] in
                if entry.hasSuffix(".swiftmodule") {
                    return isFolder(entry) ? listing(entry).filter { $0.hasSuffix(".swiftmodule") } : [entry]
                }
                return entry.hasSuffix("/module.modulemap") ? [entry] : []
            }
        }
        func inside(_ path: String) -> Bool { BuildServerClient.isInside(URL(fileURLWithPath: path), scratchPath) }
        var reads = named.filter { inside($0) && manager.fileExists(atPath: $0) }
        for folder in folders where inside(folder) {
            reads.formUnion(modules(in: folder))
            for framework in listing(folder) where framework.hasSuffix(".framework") {
                reads.formUnion(modules(in: "\(framework)/Modules"))
            }
        }
        return reads.sorted()
    }

    /*
     The compile of one checked module as sourcekitd should receive it: the server's arguments without prepare's flags
     and outputs, its files resolved, testable when it carries an executable's test entry point.
     */
    static func command(checking module: FrontendCheck.Module) -> Command? {
        let arguments = FrontendCheck.cleaned(module.arguments)
        guard let flag = arguments.firstIndex(of: "-module-name"), arguments.indices.contains(flag + 1) else {
            return nil
        }
        return Command(
            moduleName: arguments[flag + 1],
            arguments: arguments,
            files: module.sources.map { URL(fileURLWithPath: $0).resolvingSymlinksInPath().path },
            testable: arguments.contains("-entry-point-function-name"),
        )
    }

    /* The commands of the build description the last build used, of those in this folder. */
    static func readTaskStore(buildData: URL) throws -> CompileCommands {
        let store = try newestBuildDescription(in: buildData).appendingPathComponent("task-store.msgpack")
        let bytes: Data
        do {
            bytes = try Data(contentsOf: store)
        }
        catch {
            throw ReadFailure(
                description:
                    "the build description the last build used has no task store at \(store.path), so the build system's layout has moved"
            )
        }
        let commands = try driverCommands(in: [UInt8](bytes)).map(command(from:))
        guard !commands.isEmpty else {
            throw ReadFailure(
                description:
                    "\(store.path) holds no Swift compile cohere-swift recognises, so the build system's record format has moved"
            )
        }
        return CompileCommands(commands: deduplicated(commands))
    }

    /*
     The build description the last build used. The build system keeps the last few, one folder each, and writes or
     touches a folder's time when a build uses it, which is how it chooses the ones to remove (`purgeOld` in
     swift-build's BuildDescriptionManager). Since Swift 6.4 it also lists the ones builds used in
     `prior-build-descriptions.txt`, oldest first. That list is the better witness, since the touch is put off to the
     background and an xcodebuild may end before it, so its last line is taken unless a folder was written after the
     list was: a build by Xcode 26.6 (Swift 6.3), which writes no list and leaves an older one as it found it.
     */
    static func newestBuildDescription(in buildData: URL) throws -> URL {
        let entries: [URL]
        do {
            entries = try FileManager.default.contentsOfDirectory(
                at: buildData,
                includingPropertiesForKeys: [.contentModificationDateKey],
            )
        }
        catch {
            throw ReadFailure(
                description: "the build left no build description where cohere-swift looks, \(buildData.path): \(error)"
            )
        }
        func modified(_ entry: URL) -> Date {
            (try? entry.resourceValues(forKeys: [.contentModificationDateKey]))?.contentModificationDate ?? .distantPast
        }
        let descriptions = entries.filter { $0.pathExtension == "xcbuilddata" }
        guard let newest = descriptions.max(by: { modified($0) < modified($1) }) else {
            throw ReadFailure(description: "\(buildData.path) holds no build description")
        }
        let list = buildData.appendingPathComponent("prior-build-descriptions.txt")
        guard FileManager.default.fileExists(atPath: list.path), modified(newest) <= modified(list) else {
            return newest
        }
        let names: String
        do {
            names = try String(contentsOf: list, encoding: .utf8)
        }
        catch {
            throw ReadFailure(description: "\(list.path), the build descriptions in use, could not be read: \(error)")
        }
        guard let last = names.split(whereSeparator: \.isNewline).last else {
            throw ReadFailure(description: "\(list.path) names no build description")
        }
        return buildData.appendingPathComponent("\(last).xcbuilddata", isDirectory: true)
    }

    /* Every `builtin-SwiftDriver` array in the store, as its strings, the three-element prefix removed. */
    static func driverCommands(in bytes: [UInt8]) throws -> [[String]] {
        let marker = [UInt8(0xA0 | 19)] + Array("builtin-SwiftDriver".utf8)
        var commands: [[String]] = []
        var searchFrom = 0
        while let found = firstIndex(of: marker, in: bytes, from: searchFrom) {
            searchFrom = found + marker.count
            guard let count = arrayCount(endingAt: found, in: bytes) else { continue }
            var reader = MessagePackStrings(bytes: bytes, position: found)
            var strings: [String] = []
            for _ in 0..<count {
                guard let string = reader.next() else { break }
                strings.append(string)
            }
            /* A marker that is not the head of a whole command array is an occurrence of the words in some other record. */
            guard strings.count == count, count > 3, strings[1] == "--" else { continue }
            commands.append(Array(strings.dropFirst(3)))
            searchFrom = reader.position
        }
        return commands
    }

    /*
     The length of the MessagePack array whose header ends just before `index`. array16 and array32 are tried
     before fixarray, because the last byte of a longer header can itself look like a fixarray header.
     */
    private static func arrayCount(endingAt index: Int, in bytes: [UInt8]) -> Int? {
        if index >= 3, bytes[index - 3] == 0xDC {
            return Int(bytes[index - 2]) << 8 | Int(bytes[index - 1])
        }
        if index >= 5, bytes[index - 5] == 0xDD {
            return (index - 4..<index).reduce(0) { $0 << 8 | Int(bytes[$1]) }
        }
        if index >= 1, (0x90...0x9F).contains(bytes[index - 1]) {
            return Int(bytes[index - 1] & 0x0F)
        }
        return nil
    }

    private static func firstIndex(of pattern: [UInt8], in bytes: [UInt8], from start: Int) -> Int? {
        guard let first = pattern.first, bytes.count >= pattern.count else { return nil }
        var index = start
        while index <= bytes.count - pattern.count {
            if bytes[index] == first, bytes[index..<index + pattern.count].elementsEqual(pattern) {
                return index
            }
            index += 1
        }
        return nil
    }

    /*
     Flags only the driver understands, or that make sourcekitd write files: batching, incremental state,
     outputs, the explicit-module build and its caches. The explicit module cache (the second
     `-module-cache-path`) is dropped and the first, implicit one kept, which a compile the build left no
     module map for still builds its modules into (`explicitModuleArguments`).
     */
    private static let flagsDropped: Set<String> = [
        "-c", "-enable-batch-mode", "-incremental", "-save-temps", "-color-diagnostics", "-explicit-module-build",
        "-emit-dependencies", "-emit-module", "-serialize-diagnostics", "-emit-const-values", "-emit-objc-header",
        "-experimental-emit-module-separately", "-disable-cmo", "-validate-clang-modules-once",
    ]
    private static let flagsDroppedWithValue: Set<String> = [
        "-output-file-map", "-clang-scanner-module-cache-path", "-sdk-module-cache-path", "-emit-module-path",
        "-dependency-scan-serialize-diagnostics-path", "-const-gather-protocols-list", "-emit-objc-header-path",
        "-index-store-path", "-clang-build-session-file",
    ]

    /* One driver command, as sourcekitd should receive it: its file list read in, the driver's flags removed. */
    static func command(from driver: [String]) throws -> Command {
        var arguments: [String] = []
        var files: [String] = []
        var moduleName = ""
        var keptModuleCache = false
        var outputFileMap: String?
        var remaining = driver[...]
        while let argument = remaining.popFirst() {
            if flagsDropped.contains(argument)
                || (argument.hasPrefix("-j") && argument.dropFirst(2).allSatisfy(\.isNumber))
            {
                continue
            }
            if flagsDroppedWithValue.contains(argument) {
                if argument == "-output-file-map" {
                    outputFileMap = remaining.first
                }
                remaining = remaining.dropFirst()
                continue
            }
            if argument == "-module-cache-path" {
                if keptModuleCache {
                    remaining = remaining.dropFirst()
                    continue
                }
                keptModuleCache = true
            }
            /* The build's stat cache of the SDK speeds its own clang; a stale one would make sourcekitd miss headers. */
            if argument == "-Xcc", remaining.first == "-ivfsstatcache" {
                remaining = remaining.dropFirst(3)
                continue
            }
            if argument == "-module-name", let name = remaining.first {
                moduleName = name
            }
            if argument.hasPrefix("@") {
                let list = String(argument.dropFirst())
                let listed: String
                do {
                    listed = try String(contentsOfFile: list, encoding: .utf8)
                }
                catch {
                    throw ReadFailure(
                        description:
                            "the compile of a module reads its files from \(list), and that file could not be read: \(error)"
                    )
                }
                let paths = listed.split(whereSeparator: \.isNewline).map {
                    URL(fileURLWithPath: String($0)).resolvingSymlinksInPath().path
                }
                files.append(contentsOf: paths)
                arguments.append(contentsOf: paths)
                continue
            }
            arguments.append(argument)
        }
        guard !moduleName.isEmpty else {
            throw ReadFailure(
                description: "a Swift compile in the build's task store names no module, so its record format has moved"
            )
        }
        if driver.contains("-explicit-module-build"), let outputFileMap {
            arguments.append(
                contentsOf: explicitModuleArguments(
                    moduleName: moduleName,
                    objectsDirectory: URL(fileURLWithPath: outputFileMap).deletingLastPathComponent(),
                    arguments: arguments,
                )
            )
        }
        return Command(
            moduleName: moduleName,
            arguments: arguments,
            files: files,
            testable: driver.contains("-entry-point-function-name"),
        )
    }

    /*
     The modules the build already compiled for this module's files, handed to sourcekitd so it loads them
     instead of building its own: the explicit module map the build's dependency scan wrote beside the
     compile's outputs, implicit modules turned off, and the Clang target the build compiled every Clang
     module for. Empty, which leaves sourcekitd building its modules implicitly, whenever any of that cannot
     be read as the build left it.

     Measured on ahraos-presence: the first check in a scratch sourcekitd had never used took 12.2s, 217 Clang
     modules and 74 Swift modules built into the implicit cache, against 1.7s once they were there. The build's
     own Clang modules in that cache sit under other hashes, because sourcekitd forces Clang options of its own,
     so it never shares them. Given this map instead, a cold check of a cohere file took 0.29s against 2.1s
     and wrote nothing, with the same error and warning at the same places when both were planted.

     The map is `<Module>-dependencies-<N>.json` in the directory of the compile's output file map, the newest when
     there are several: the number is not the build's order (on ahraos-macos, a `-2` written at 11:08 beside a `-1`
     rewritten at 11:34, the same content), and the newest is the one the last build wrote. Every module it names
     must exist, or the map describes a build that is gone. The Clang target is the driver's, which sets every
     Clang dependency's to the SDK's version rather than the deployment target (swift-driver #1274, and #2172 for
     `DefaultDeploymentTarget`): without it, every PCM refused to load with "compiled for the target
     'arm64-apple-macosx27.2.0' but the current translation unit is being compiled for target
     'arm64-apple-macosx15.0.0'". Only macOS is aligned this way here: another platform's versions are remapped
     (Mac Catalyst's from macOS's) by rules this reader would have to copy, so it keeps implicit modules. A target
     this computes wrongly fails loudly, never quietly: the standard library's Clang module is the first every
     Swift file loads, so sourcekitd refuses the request ("Loading the standard library failed").
     */
    static func explicitModuleArguments(moduleName: String, objectsDirectory: URL, arguments: [String]) -> [String] {
        let manager = FileManager.default
        let prefix = "\(moduleName)-dependencies-"
        guard
            let candidates = try? manager.contentsOfDirectory(
                at: objectsDirectory,
                includingPropertiesForKeys: [.contentModificationDateKey],
            )
        else { return [] }
        /* Named under the directory as the build spelled it, as every other path in the command is. */
        let maps = candidates.filter { $0.lastPathComponent.hasPrefix(prefix) && $0.pathExtension == "json" }.map {
            objectsDirectory.appendingPathComponent($0.lastPathComponent)
        }
        func modified(_ map: URL) -> Date {
            (try? map.resourceValues(forKeys: [.contentModificationDateKey]))?.contentModificationDate ?? .distantPast
        }
        guard let map = maps.max(by: { modified($0) < modified($1) }),
            let data = try? Data(contentsOf: map),
            let entries = try? JSONDecoder().decode([ExplicitModule].self, from: data),
            !entries.isEmpty,
            entries.allSatisfy({ entry in entry.paths.allSatisfy { manager.fileExists(atPath: $0) } }),
            let clangTarget = sdkAlignedClangTarget(arguments: arguments)
        else { return [] }
        return [
            "-Xfrontend", "-disable-implicit-swift-modules", "-Xfrontend", "-explicit-swift-module-map-file",
            "-Xfrontend", map.path, "-Xcc", "-fno-implicit-modules", "-Xcc", "-fno-implicit-module-maps",
            "-Xfrontend", "-clang-target", "-Xfrontend", clangTarget,
        ]
    }

    /* One module of an explicit module map: a Swift module's file, or a Clang module's PCM and the module map it was built from. */
    private struct ExplicitModule: Decodable {
        var modulePath: String?
        var clangModulePath: String?
        var clangModuleMapPath: String?

        var paths: [String] { [modulePath, clangModulePath, clangModuleMapPath].compactMap(\.self) }
    }

    private struct SDKSettings: Decodable {
        var version: String
        var defaultDeploymentTarget: String?

        enum CodingKeys: String, CodingKey {
            case version = "Version"
            case defaultDeploymentTarget = "DefaultDeploymentTarget"
        }
    }

    /*
     `-target`'s macOS triple with the SDK's version in place of the deployment target, `arm64-apple-macos15.0`
     under MacOSX27.2.sdk becoming `arm64-apple-macos27.2`, or nil for any other platform or an SDK whose
     settings cannot be read.
     */
    static func sdkAlignedClangTarget(arguments: [String]) -> String? {
        func value(after flag: String) -> String? {
            arguments.firstIndex(of: flag).flatMap { arguments.indices.contains($0 + 1) ? arguments[$0 + 1] : nil }
        }
        guard let target = value(after: "-target"), let sdk = value(after: "-sdk"),
            let range = target.range(of: #"-apple-macosx?[0-9.]+$"#, options: .regularExpression),
            let data = try? Data(contentsOf: URL(fileURLWithPath: sdk).appendingPathComponent("SDKSettings.json")),
            let settings = try? JSONDecoder().decode(SDKSettings.self, from: data)
        else { return nil }
        let system = target[range].prefix { !$0.isNumber }
        return "\(target[..<range.lowerBound])\(system)\(settings.defaultDeploymentTarget ?? settings.version)"
    }

    private static func deduplicated(_ commands: [Command]) -> [Command] {
        var seen: [Command] = []
        for command in commands where !seen.contains(command) {
            seen.append(command)
        }
        return seen
    }

    /* Reads MessagePack strings one after another, and stops at the first value that is not one. */
    struct MessagePackStrings {
        let bytes: [UInt8]
        var position: Int

        mutating func next() -> String? {
            guard position < bytes.count else { return nil }
            let head = bytes[position]
            let length: Int
            let headerSize: Int
            switch head {
                case 0xA0...0xBF:
                    length = Int(head & 0x1F)
                    headerSize = 1
                case 0xD9:
                    guard position + 1 < bytes.count else { return nil }
                    length = Int(bytes[position + 1])
                    headerSize = 2
                case 0xDA:
                    guard position + 2 < bytes.count else { return nil }
                    length = Int(bytes[position + 1]) << 8 | Int(bytes[position + 2])
                    headerSize = 3
                case 0xDB:
                    guard position + 4 < bytes.count else { return nil }
                    length = (position + 1...position + 4).reduce(0) { $0 << 8 | Int(bytes[$1]) }
                    headerSize = 5
                default:
                    return nil
            }
            let start = position + headerSize
            guard start + length <= bytes.count else { return nil }
            position = start + length
            return String(decoding: bytes[start..<start + length], as: UTF8.self)
        }
    }
}

import Foundation

/*
 The modules a project's own files compile into, which a typed rule asks before it says a declaration is ours
 (`FileSymbols.isOwned`), and why some may be missing when that could not be told.

 A package's are its targets' names, and a standalone script's is its own. An Xcode target's module is named for its
 product, not the target (a target `App` whose `PRODUCT_NAME` is `Capture` compiles into `Capture`), so it is read
 from what the build recorded. The index is asked first: each unit names the file it compiled and that file's module,
 which is the name its declarations are recorded under, and the store holds every target's, where the build system
 keeps the arguments of only its last few builds. Those arguments are asked too (`CompileCommands`), for a project that
 turns its index off.

 A target neither names is said in `unknown`, never left out in silence: with its module missing, every declaration of
 it would read as a dependency's, and a rule that judges only ours would find nothing and look clean (#esapaab).
 */
struct OwnedModules {
    var names: Set<String>
    /* Why a module of ours may be missing from `names`, nil when every target's is known. */
    var unknown: String?

    /* The modules of ours the builds in `layouts` compiled, whose index stores that open are `stores`. */
    static func read(
        package: PackageModel,
        fileSet: FileSet,
        layouts: [BuildLayout],
        stores: [IndexStore],
    ) -> OwnedModules {
        let named = Pipeline.ownedModules(of: package).union(fileSet.scripts.map(\.targetName))
        guard package.projectKind == .xcodeGen || package.projectKind == .xcodeProject else {
            return OwnedModules(names: named, unknown: nil)
        }
        let compiled = compiledModules(files: fileSet.targetFiles, layouts: layouts, stores: stores)
        return OwnedModules(names: named.union(compiled.names), unknown: compiled.unknown)
    }

    /* The modules the builds compiled these targets' files into, and why a target's could not be told, if any's could not. */
    static func compiledModules(
        files: [FileSet.OwnedFile],
        layouts: [BuildLayout],
        stores: [IndexStore],
    ) -> OwnedModules {
        let targetByPath = Dictionary(
            files.map { ($0.url.resolvingSymlinksInPath().path, $0.targetName) },
            uniquingKeysWith: { first, _ in first },
        )
        var names: Set<String> = []
        var unnamed = Set(files.map(\.targetName))
        for unit in stores.flatMap({ $0.units() }) where !unit.isSystem && !unit.module.isEmpty {
            guard let target = targetByPath[unit.mainFile] else { continue }
            names.insert(unit.module)
            unnamed.remove(target)
        }
        /*
         Every target's arguments, one the index names among them: a unit outlives a change of the product's name when
         the index was turned off since, and names the module the target had before.
         */
        let (tables, unread) = CompileCommands.readAll(layouts: layouts)
        for file in files {
            let modules = tables.compactMap { $0.command(for: file.url)?.moduleName }
            if !modules.isEmpty {
                names.formUnion(modules)
                unnamed.remove(file.targetName)
            }
        }
        guard !unnamed.isEmpty else { return OwnedModules(names: names, unknown: nil) }
        let reasons = unread.isEmpty ? "" : " (\(unread.joined(separator: "; ")))"
        return OwnedModules(
            names: names,
            unknown:
                "neither the index nor the build's compile arguments name the module of \(unnamed.sorted().joined(separator: ", "))\(reasons)",
        )
    }
}

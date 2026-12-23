import Foundation

/*
 Which of a package's targets the platform a run checks for never builds, and why (#19c4rxr): a target whose every
 dependent names it only for other platforms, `.target(name: "Other", condition: .when(platforms: [.linux]))` on a Mac.
 SwiftPM's build server never lists one, so nothing can check its files here, and its package builds clean without them.

 The answer is read from the manifests by the rule SwiftPM's Swift Build support follows on its branches release/6.3
 and release/6.4.x. A build of a package takes in every target of that package but one that some target of it depends on
 under a condition the platform does not meet (`ModulesGraph.isInRootPackages`), then every declared product and
 executable, then whatever those reach through dependencies whose conditions the platform does meet. So a target nothing
 depends on is built, and so is one that only a Linux target depends on, unconditionally. The branches part in one
 place: 6.3 forgets a condition past the dependency that names it (`recursivelyTraverseDependencies`), so it may build a
 target named only for Linux that a Linux target depends on too, which 6.4 and this reading leave out.

 A target is named here only when both hold: no such path reaches it, and one would if every condition were met. One no
 path reaches either way, as a local package's target nothing in the root uses, is not built for another reason, which
 is not this one's to explain, so its files stay a gap that fails the run. When any manifest here holds a dependency
 that could not be read, none is named, since that dependency may be the path. And the types phase holds the answer to
 the build server: a file named here that the server lists after all is a finding (`TypesPhase.filesNotBuilt`).
 */
struct TargetReach {
    /* A target, by where its package is among the packages the graph holds and its name. */
    private struct Node: Hashable {
        var member: Int
        var name: String
    }

    /* One dependency on a target, with the platforms its condition names, empty when it names none. */
    private struct Edge {
        var target: Node
        var platforms: [String]
        /* Whether it names a target of its own package, not a product or a plugin. */
        var isWithinPackage: Bool

        func isMet(on platform: String) -> Bool {
            platforms.isEmpty || platforms.contains(platform)
        }
    }

    /* Why each target that is not built here is not, by its package's root and its name. */
    private var reasons: [URL: [String: String]] = [:]

    init(package: PackageModel) {
        guard package.projectKind == .swiftPackage, let platform = PlatformPackageTypesPhase.platformChecked(package)
        else { return }
        let members = package.allPackages + package.outsidePackages
        guard !members.flatMap(\.targets).flatMap(\.dependencies).contains(where: { $0.name == nil }) else { return }
        let edges = Self.edges(among: members)

        /* The root's build server lists what the root's build takes in, and each local package's own lists its own. */
        var built = Set<Node>()
        var reachedAnywhere = Set<Node>()
        let sessions = members.indices.filter { index in
            index == 0
                || (index <= package.localPackages.count && members[index].targets.contains { $0.kind == "test" })
        }
        for session in sessions {
            let targets = Set(members[session].targets.map { Node(member: session, name: $0.name) })
            let products = Set(
                members[session].products.values.joined().map { Node(member: session, name: $0) }
                    + members[session].targets.filter { Self.kindsAlwaysBuilt.contains($0.kind) }.map {
                        Node(member: session, name: $0.name)
                    }
            )
            let leftOut = targets.flatMap { edges[$0, default: []] }.filter {
                $0.isWithinPackage && !$0.isMet(on: platform)
            }
            .map(\.target)
            built.formUnion(
                Self.reached(from: targets.subtracting(leftOut).union(products), edges: edges) {
                    $0.isMet(on: platform)
                }
            )
            reachedAnywhere.formUnion(Self.reached(from: targets.union(products), edges: edges) { _ in true })
        }

        let dependents = Dictionary(grouping: edges.values.joined(), by: \.target)
        for node in reachedAnywhere.subtracting(built) {
            reasons[members[node.member].root, default: [:]][node.name] = Self.reason(
                dependents: dependents[node, default: []],
                platform: platform,
            )
        }
    }

    /* Why the platform this run checks for never builds this package's target, or nil when it does or that is not known. */
    func reasonNotBuilt(target: String, of member: PackageModel) -> String? {
        reasons[member.root]?[target]
    }

    /* The kinds of target SwiftPM builds whatever depends on them: each is a product of its own. */
    private static let kindsAlwaysBuilt: Set<String> = ["executable", "test", "snippet"]

    /*
     Every dependency between the packages' targets. A name alone is a target of the same package when it has one, and a
     product otherwise, as SwiftPM reads it, and a product is every target it is built from. A dependency on a package
     that is not here, a remote one, reaches nothing here.
     */
    private static func edges(among members: [PackageModel]) -> [Node: [Edge]] {
        func product(_ name: String) -> [Node] {
            members.indices.flatMap { index in
                members[index].products[name, default: []].map { Node(member: index, name: $0) }
            }
        }
        var edges: [Node: [Edge]] = [:]
        for (index, member) in members.enumerated() {
            let names = Set(member.targets.map(\.name))
            for target in member.targets {
                let node = Node(member: index, name: target.name)
                for dependency in target.dependencies {
                    guard let name = dependency.name else { continue }
                    let isWithinPackage = !dependency.isProduct && names.contains(name)
                    let reached = isWithinPackage ? [Node(member: index, name: name)] : product(name)
                    edges[node, default: []] += reached.map {
                        Edge(target: $0, platforms: dependency.platforms, isWithinPackage: isWithinPackage)
                    }
                }
                for plugin in target.plugins {
                    let reached = names.contains(plugin) ? [Node(member: index, name: plugin)] : product(plugin)
                    edges[node, default: []] += reached.map {
                        Edge(target: $0, platforms: [], isWithinPackage: false)
                    }
                }
            }
        }
        return edges
    }

    /* These targets and every one they reach through the dependencies `follows` accepts. */
    private static func reached(
        from roots: Set<Node>,
        edges: [Node: [Edge]],
        follows: (Edge) -> Bool,
    ) -> Set<Node> {
        var reached = roots
        var pending = Array(roots)
        while let node = pending.popLast() {
            for edge in edges[node, default: []] where follows(edge) {
                if reached.insert(edge.target).inserted {
                    pending.append(edge.target)
                }
            }
        }
        return reached
    }

    /* The words the project record gives for the files of a target these dependents name and the platform does not build. */
    private static func reason(dependents: [Edge], platform: String) -> String {
        let here = "not built on \(displayName(platform)), the platform this run checks"
        guard dependents.allSatisfy({ !$0.isMet(on: platform) }) else {
            return
                "\(here): every dependency on its target is for another platform or from a target that isn't built here either"
        }
        let others = Set(dependents.flatMap(\.platforms)).map(displayName).sorted()
        return "\(here): every dependency on its target is only for \(others.joined(separator: ", "))"
    }

    /* A platform's name as its makers write it, from SwiftPM's spelling of it, which stands for one not known here. */
    private static func displayName(_ platform: String) -> String {
        displayNames[platform] ?? platform
    }

    private static let displayNames = [
        "macos": "macOS", "maccatalyst": "Mac Catalyst", "ios": "iOS", "tvos": "tvOS", "watchos": "watchOS",
        "visionos": "visionOS", "driverkit": "DriverKit", "linux": "Linux", "android": "Android",
        "windows": "Windows", "wasi": "WASI", "openbsd": "OpenBSD", "freebsd": "FreeBSD",
    ]
}

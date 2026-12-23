/*
 The part of `swift package dump-package` cohere-swift reads: the tools version, the package's language
 versions, and each target's settings, which is the only place a target's `swiftLanguageMode` appears, the plugins it
 applies, which `describe` does not name, and its dependencies with their conditions, which `describe` leaves out.

 The spellings are SwiftPM's serialized ones, measured on Swift 6.4 rather than read from the manifest
 API: the package-level list serializes as `swiftLanguageVersions` even when the manifest spells it
 `swiftLanguageModes`, and a target's mode is `{"kind":{"swiftLanguageMode":{"_0":"6"}}}`.
 */
struct DumpPackageOutput: Decodable {
    /* `{"_version": "6.4.0"}` */
    struct ToolsVersion: Decodable {
        var version: String

        enum CodingKeys: String, CodingKey {
            case version = "_version"
        }
    }

    /* One target's name, settings, dependencies and the plugins it applies. */
    struct Target: Decodable {
        var name: String
        var settings: [Setting]?
        /* `[{"byName": ["Other", {"platformNames": ["linux"]}]}]`; absent when it has none. */
        var dependencies: [Dependency]?
        /* `[{"plugin": ["Generate", null]}]`, the plugin and its package, nil for one of this package; absent when it applies none. */
        var pluginUsages: [PluginUsage]?
    }

    /*
     One plugin a target applies. Decoded so it never fails: a usage whose shape a later toolchain changed still counts
     as one, named `unnamed`, since a usage missed is a build whose inputs are taken as bounded when they are not.
     */
    struct PluginUsage: Decodable {
        var name: String

        enum CodingKeys: String, CodingKey {
            case plugin
        }

        init(from decoder: any Decoder) throws {
            let named = try? decoder.container(keyedBy: CodingKeys.self).decode([String?].self, forKey: .plugin)
            name = named?.first.flatMap { $0 } ?? "unnamed"
        }
    }

    /*
     One dependency of a target, keyed by how the manifest declares it: `target` and `byName` hold a name and a
     condition, `product` a name, a package, its module aliases and a condition, the condition last in each and null
     when there is none (SwiftPM's `TargetDescription.Dependency`). Decoded so it never fails: one whose shape a later
     toolchain changed has no name, which says a dependency is there that nobody could read (`TargetReach`).
     */
    struct Dependency: Decodable {
        var name: String?
        var isProduct: Bool
        /* The platforms its condition names, in SwiftPM's spelling, empty when it names none. */
        var platforms: [String]

        enum CodingKeys: String, CodingKey {
            case target, product, byName
        }

        /* A part of a dependency: a name, or an object, of which only a condition's platforms are read. */
        private struct Part: Decodable {
            struct Condition: Decodable {
                var platformNames: [String]?
            }

            var text: String?
            var platforms: [String]

            init(from decoder: any Decoder) throws {
                text = try? decoder.singleValueContainer().decode(String.self)
                platforms = (try? Condition(from: decoder))?.platformNames ?? []
            }
        }

        init(from decoder: any Decoder) throws {
            let container = try? decoder.container(keyedBy: CodingKeys.self)
            let key = container?.allKeys.first
            let parts = key.flatMap { try? container?.decode([Part?].self, forKey: $0) } ?? []
            name = parts.first.flatMap { $0?.text }
            isProduct = key == .product
            platforms = parts.last.flatMap { $0?.platforms } ?? []
        }
    }

    /* One build setting and the tool it is for: `swift`, `c`, `cxx` or `linker`. Only the kinds cohere-swift reads are decoded; every other kind decodes as empty. */
    struct Setting: Decodable {
        var kind: Kind
        var tool: String?
    }

    /* The setting's kind, keyed by its name. */
    struct Kind: Decodable {
        var swiftLanguageMode: LanguageMode?
        /* `{"enableUpcomingFeature": {"_0": "ExistentialAny"}}`, measured on Swift 6.4. */
        var enableUpcomingFeature: Feature?
        /* `{"strictMemorySafety": {}}`: present means on. */
        var strictMemorySafety: Empty?
        /* `{"unsafeFlags": {"_0": ["-O"]}}`, measured on Swift 6.4. */
        var unsafeFlags: Flags?
        /* `{"headerSearchPath": {"_0": "include"}}`, relative to the target's folder. */
        var headerSearchPath: Path?
        /* `{"define": {"_0": "NDEBUG"}}` or `{"define": {"_0": "LEVEL=2"}}`, a C or C++ macro the target defines. */
        var define: Feature?
    }

    /* `{"_0": ["-I", "include"]}` */
    struct Flags: Decodable {
        var flags: [String]

        enum CodingKeys: String, CodingKey {
            case flags = "_0"
        }
    }

    /* `{"_0": "include"}` */
    struct Path: Decodable {
        var path: String

        enum CodingKeys: String, CodingKey {
            case path = "_0"
        }
    }

    /* `{"_0": "ExistentialAny"}` */
    struct Feature: Decodable {
        var name: String

        enum CodingKeys: String, CodingKey {
            case name = "_0"
        }
    }

    struct Empty: Decodable {}

    /* `{"_0": "6"}` */
    struct LanguageMode: Decodable {
        var mode: String

        enum CodingKeys: String, CodingKey {
            case mode = "_0"
        }
    }

    var toolsVersion: ToolsVersion
    var swiftLanguageVersions: [String]?
    var targets: [Target]
}

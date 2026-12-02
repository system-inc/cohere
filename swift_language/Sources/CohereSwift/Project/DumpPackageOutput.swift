/*
 The part of `swift package dump-package` cohere-swift reads: the tools version, the package's language
 versions, and each target's settings, which is the only place a target's `swiftLanguageMode` appears, and the
 plugins it applies, which `describe` does not name.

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

    /* One target's name, settings and the plugins it applies. */
    struct Target: Decodable {
        var name: String
        var settings: [Setting]?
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

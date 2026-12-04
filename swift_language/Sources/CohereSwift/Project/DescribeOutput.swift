/*
 The part of `swift package describe --type json` cohere-swift reads. SwiftPM writes more; only these
 fields are decoded, so a new field in a later toolchain is ignored rather than fatal.
 */
struct DescribeOutput: Decodable {
    /* One target as `describe` writes it. `sources` are relative to `path`, and absent for some target kinds. */
    struct Target: Decodable {
        var name: String
        var type: String
        var path: String
        var sources: [String]?
        /* The target's resources, each `{"path": "/absolute/Models", "rule": {"copy": {}}}`; absent when it has none. */
        var resources: [Resource]?
        /* What compiles it: `SwiftTarget`, `ClangTarget` for C, C++ and Objective-C, `BinaryTarget`, `SystemLibraryTarget`, `PluginTarget`. */
        var moduleType: String?

        enum CodingKeys: String, CodingKey {
            case name, type, path, sources, resources
            case moduleType = "module_type"
        }
    }

    /* One resource of a target. `describe` writes its path absolute, measured on Swift 6.4. */
    struct Resource: Decodable {
        var path: String
    }

    /* A dependency. `fileSystem` ones carry an absolute `path`; `sourceControl` ones carry a URL cohere-swift never reads. */
    struct Dependency: Decodable {
        var identity: String
        var type: String
        var path: String?
    }

    /* A product and the targets it is built from. An executable's build directory is named for its product. */
    struct Product: Decodable {
        var name: String
        var targets: [String]
        /* What kind of product, as `describe` writes it: an object with one key, `{"library": ["automatic"]}` or `{"executable": null}`. */
        var type: Kind?
    }

    /* A product's kind, read from the one key of the object `describe` writes, whatever its value holds. */
    struct Kind: Decodable {
        var name: String

        private struct Key: CodingKey {
            var stringValue: String
            var intValue: Int? { nil }
            init(stringValue: String) { self.stringValue = stringValue }
            init?(intValue: Int) { nil }
        }

        init(from decoder: any Decoder) throws {
            name = try decoder.container(keyedBy: Key.self).allKeys.first?.stringValue ?? ""
        }
    }

    /* A platform the manifest names, as `describe` writes it: `{"name": "ios", "version": "18.0"}`. Absent when it names none. */
    struct Platform: Decodable {
        var name: String
    }

    var name: String
    var targets: [Target]
    var products: [Product]?
    var dependencies: [Dependency]?
    var platforms: [Platform]?
}

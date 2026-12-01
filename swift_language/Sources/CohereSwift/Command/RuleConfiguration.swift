import Foundation

/*
 Which rules run and at what severity, from the `swift` block of `Cohere.jsonc`:

     { "swift": { "rules": { "cohere-swift/force-unwrapping": "error" } } }

 A value is a severity (`error`, `warning`, `off`) or an array whose first element is one, the shape the
 TypeScript config uses. Severities and strictness only, never allow lists or ignore names. The file is JSON with
 comments, `//` and block comments and trailing commas, read by `JSONWithComments`.

 An array's second element is the rule's options, an object, and only a rule that reads one may be given it
 (`optionsRead`). Any other key, a value of the wrong type, or an option cohere-swift does not read is refused by
 name, never dropped: a setting that looks chosen and does nothing is worse than none (#4x9h976, after a
 `file-length` `max` was silently ignored). An option may only make a rule stricter, so `file-length`'s `max`
 is read at or below the house limit and refused above it, since a looser limit is an allowance.

 Formatting is not configured here. Swift has one house format built into cohere-swift (`HouseSwiftFormat`),
 so a `format` key, at the top level or in the `swift` block, is refused by name rather than read or
 ignored: a setting that looks chosen and does nothing is worse than none.

 When the package has no config, every house rule runs at `error`. That is not the permissive default the
 TypeScript loader refuses, because every rule runs, and the note this carries says so on every run, so a
 missing config never reads as a configured clean tree. A config that exists and cannot be read is an
 error, never a fallback to the defaults.

 `CohereSettings.json`, the file's old name, is never read (#w4j7hdr). A root holding it and no `Cohere.jsonc` is
 refused by name, in the Go engine's words, rather than run on the defaults: a project not yet renamed would
 otherwise print a clean verdict reached without the settings it meant, and a finding beside that verdict would
 still leave the verdict reached under the wrong settings. A root holding both reads `Cohere.jsonc`, and the note
 names the old file in the same words, so it is never mistaken for one that counts.
 */
public struct RuleConfiguration: Equatable, Sendable {
    /* How strongly a rule's findings count. `off` means the rule runs on no file. */
    public enum Severity: String, Sendable {
        case error
        case warning
        case off
    }

    /* The config named a rule or a severity this binary does not understand. */
    public struct ReadFailure: Error, CustomStringConvertible {
        public var path: String
        public var reason: String

        public var description: String { "reading \(path): \(reason)" }
    }

    /* The root holds the settings file's old name and not its new one, so nothing it holds is read. */
    public struct RetiredFileFailure: Error, CustomStringConvertible {
        public var path: String

        public var description: String { "\(path): \(RuleConfiguration.retiredFileRefusal)" }
    }

    /* The settings file a project's root holds, unless `--lint-config` names another. */
    static let fileName = "Cohere.jsonc"
    /* The settings file's old name, looked for only to be refused by name. */
    static let retiredFileName = "CohereSettings.json"
    /* The Go engine's words for the old file, word for word, so the two engines name it alike. */
    static let retiredFileRefusal = "CohereSettings.json is no longer read; rename it Cohere.jsonc"

    public var severities: [String: Severity]
    /* Each rule's options as the config gives them, by rule and then by option, for the rules that read one. */
    public var options: [String: [String: Int]]
    /* Empty when a config was read and nothing beside it needs a word. Otherwise what the lint line prints under itself. */
    public var note: String

    public init(severities: [String: Severity], options: [String: [String: Int]] = [:], note: String) {
        self.severities = severities
        self.options = options
        self.note = note
    }

    /* The options each rule reads, with the largest value each may take. A rule not named here reads none. */
    static let optionsRead: [String: [String: Int]] = [
        FileLength().name: ["max": FileLength.maximumLines]
    ]

    /* The severity a rule runs at: what the config says, or `error` for a house rule the config does not mention. */
    public func severity(of ruleName: String) -> Severity {
        severities[ruleName] ?? .error
    }

    /*
     The files `load` looks at, each of which can change what a run reads: the one `--lint-config` names, read wherever
     it sits, or else `Cohere.jsonc` at the root and the old `CohereSettings.json` beside it, whose presence turns a run
     into a refusal or adds a note. The inputs record names each there or absent (`RunInputs`).
     */
    static func filesConsulted(packageRoot: URL, explicitPath: URL?) -> [URL] {
        if let explicitPath {
            return [explicitPath]
        }
        return [packageRoot.appendingPathComponent(fileName), packageRoot.appendingPathComponent(retiredFileName)]
    }

    /*
     `definition` is the file the project is defined by, which the config is looked for beside and the note names:
     `Package.swift` for a package, `project.yml` for an xcodegen root, the `.xcodeproj` for a committed project.
     */
    public static func load(
        packageRoot: URL,
        explicitPath: URL?,
        definition: String = "Package.swift",
    ) throws -> RuleConfiguration {
        let path = explicitPath ?? packageRoot.appendingPathComponent(fileName)
        /* Looked for only beside the project: a file named by flag is read wherever it sits, whatever lies beside it. */
        let retired = packageRoot.appendingPathComponent(retiredFileName)
        let retiredPresent = explicitPath == nil && FileManager.default.fileExists(atPath: retired.path)
        guard FileManager.default.fileExists(atPath: path.path) else {
            if explicitPath != nil {
                throw ReadFailure(
                    path: path.path,
                    reason: "no such file, and a config named by flag is never replaced by the defaults",
                )
            }
            if retiredPresent {
                throw RetiredFileFailure(path: retired.path)
            }
            return RuleConfiguration(
                severities: [:],
                note:
                    "config: no Cohere.jsonc beside \(definition), so every house rule ran at error — put one at \(path.path) to change that",
            )
        }
        var configuration = try parse(Data(contentsOf: path), path: path.path)
        if retiredPresent {
            configuration.note = [configuration.note, "config: \(retired.path): \(retiredFileRefusal)"]
                .filter { !$0.isEmpty }
                .joined(separator: "; ")
        }
        return configuration
    }

    static func parse(_ data: Data, path: String) throws -> RuleConfiguration {
        let parsed: Any
        do {
            parsed = try JSONSerialization.jsonObject(with: JSONWithComments.plainJSON(from: data))
        }
        catch let failure as JSONWithComments.UnclosedComment {
            throw ReadFailure(path: path, reason: failure.description)
        }
        catch {
            /* The decoder's own words carry the line and column, which the comments made spaces leave where they were. */
            let reason = (error as NSError).userInfo[NSDebugDescriptionErrorKey] as? String ?? "\(error)"
            throw ReadFailure(path: path, reason: "not JSON with comments: \(reason)")
        }
        guard let document = parsed as? [String: Any] else {
            throw ReadFailure(path: path, reason: "the top level is not an object")
        }
        if document["format"] != nil {
            throw ReadFailure(path: path, reason: formatKeyRefusal(named: "\"format\""))
        }
        if (document["swift"] as? [String: Any])?["format"] != nil {
            throw ReadFailure(path: path, reason: formatKeyRefusal(named: "the swift block's \"format\""))
        }
        guard let swiftBlock = document["swift"] else {
            return RuleConfiguration(
                severities: [:],
                note: "config: \(path) has no swift block, so every house rule ran at error",
            )
        }
        guard let block = swiftBlock as? [String: Any] else {
            throw ReadFailure(path: path, reason: "the swift block is not an object")
        }
        /* A key cohere-swift does not read configures nothing while looking chosen, a typo for `rules` above all, so it is refused by name. */
        if let unread = block.keys.filter({ $0 != "rules" }).min() {
            throw ReadFailure(
                path: path,
                reason:
                    "the swift block's \"\(unread)\" is not read by cohere-swift, whose block holds only rules; remove it",
            )
        }
        guard let rules = block["rules"] as? [String: Any] else {
            throw ReadFailure(path: path, reason: "the swift block has no rules object")
        }
        let known = Set(RuleRegistry.allNames)
        var severities: [String: Severity] = [:]
        var options: [String: [String: Int]] = [:]
        for (name, value) in rules {
            /* A misspelled or retired rule name would leave the rule it meant at its default without a word. */
            guard known.contains(name) else {
                throw ReadFailure(
                    path: path,
                    reason: "\(name) is not a rule cohere-swift has (cohere --rules lists them); correct or remove it",
                )
            }
            if let array = value as? [Any], array.count > 1 {
                options[name] = try ruleOptions(of: name, array: array, path: path)
            }
            let spelled = (value as? String) ?? ((value as? [Any])?.first as? String)
            guard let spelled, let severity = Severity(rawValue: spelled) else {
                throw ReadFailure(
                    path: path,
                    reason: "\(name) has severity \(value), which is not error, warning or off",
                )
            }
            severities[name] = severity
        }
        return RuleConfiguration(severities: severities, options: options, note: "")
    }

    /* A rule's options, from the array after its severity, refused by name when the rule does not read them. */
    static func ruleOptions(of name: String, array: [Any], path: String) throws -> [String: Int] {
        guard array.count == 2, let given = array[1] as? [String: Any] else {
            throw ReadFailure(
                path: path,
                reason:
                    "\(name) is given \(array.count - 1) values after its severity, and a rule takes at most one, an object of options",
            )
        }
        guard let read = optionsRead[name] else {
            throw ReadFailure(
                path: path,
                reason:
                    "\(name) is given options (\(given.keys.sorted().joined(separator: ", "))), and it reads none; remove them",
            )
        }
        var options: [String: Int] = [:]
        for (key, value) in given {
            guard let largest = read[key] else {
                throw ReadFailure(
                    path: path,
                    reason:
                        "\(name) is given the option \(key), which it does not read (it reads \(read.keys.sorted().joined(separator: ", "))); remove it",
                )
            }
            /* JSON's true and false arrive as numbers that also cast to Int, so a boolean is told apart by its type. */
            guard let number = value as? Int, CFGetTypeID(value as CFTypeRef) != CFBooleanGetTypeID(), number >= 1
            else {
                throw ReadFailure(
                    path: path,
                    reason: "\(name)'s \(key) is \(value), and it must be a whole number of at least 1",
                )
            }
            guard number <= largest else {
                throw ReadFailure(
                    path: path,
                    reason:
                        "\(name)'s \(key) is \(number), above the house's \(largest); an option may only make a rule stricter",
                )
            }
            options[key] = number
        }
        return options
    }

    /* Why a format key is refused, and what to do instead. */
    static func formatKeyRefusal(named key: String) -> String {
        "\(key) configures formatting, and Swift has one house format built into cohere-swift that no project's settings change; remove the key, and bring any setting it needs to the house format (HouseSwiftFormat.swift)"
    }
}

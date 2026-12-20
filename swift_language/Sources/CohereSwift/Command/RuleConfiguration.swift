import Foundation

/*
 Which rules run and at what severity, from the `swift` block of the project's settings:

     { "swift": { "rules": { "cohere-swift/force-unwrapping": "error" } } }

 The driver reads the settings file, `Cohere.ts`, and hands over what it read as plain JSON (`--settings-json`),
 with the file every message names (`--settings-source`) and, unless a file was named on the command line, each name
 the root's settings file may have (`--settings-candidate`). cohere-swift finds and parses no settings file of its
 own, so one reading, the driver's, decides what every engine runs.

 A value is a severity (`error`, `warning`, `off`) or an array whose first element is one, the shape the
 TypeScript config uses. Severities and strictness only, never allow lists or ignore names.

 An array's second element is the rule's options, an object, and only a rule that reads one may be given it
 (`optionsRead`). Any other key, a value of the wrong type, or an option cohere-swift does not read is refused by
 name, never dropped: a setting that looks chosen and does nothing is worse than none (#4x9h976, after a
 `file-length` `max` was silently ignored). An option may only make a rule stricter, so `file-length`'s `max`
 is read at or below the house limit and refused above it, since a looser limit is an allowance.

 Formatting is not configured here. Swift has one house format built into cohere-swift (`StandardSwiftFormat`),
 so a `format` key, at the top level or in the `swift` block, is refused by name rather than read or
 ignored: a setting that looks chosen and does nothing is worse than none.

 When the run is handed no settings, every house rule runs at `error`. That is not the permissive default the
 TypeScript loader refuses, because every rule runs, and the note this carries says so on every run, so a
 missing config never reads as a configured clean tree. Settings handed over that cannot be read are an
 error, never a fallback to the defaults.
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

    public var severities: [String: Severity]
    /* Each rule's options as the config gives them, by rule and then by option, for the rules that read one. */
    public var options: [String: [String: Int]]
    /* Empty when a config was read. Otherwise the sentence the lint line prints under itself. */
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
     The settings the driver handed over: `json` holds what it read from `source`, the file every message names. With
     no source the root holds no settings file, and the note names the first of `candidates`, where one would be read.
     `definition` is the file the project is defined by, which the note names: `Package.swift` for a package,
     `project.yml` for an xcodegen root, the `.xcodeproj` for a committed project.
     */
    public static func load(
        source: URL?,
        json: URL?,
        candidates: [URL],
        definition: String = "Package.swift",
    ) throws -> RuleConfiguration {
        guard let source else {
            if let json {
                throw ReadFailure(
                    path: json.path,
                    reason: "settings were handed over with no --settings-source naming the file they were read from",
                )
            }
            guard let candidate = candidates.first else {
                return RuleConfiguration(
                    severities: [:],
                    note: "config: no settings were handed to cohere-swift, so every house rule ran at error",
                )
            }
            return RuleConfiguration(
                severities: [:],
                note:
                    "config: no \(candidate.lastPathComponent) beside \(definition), so every house rule ran at error, "
                    + "put one at \(candidate.path) to change that",
            )
        }
        guard let json else {
            throw ReadFailure(
                path: source.path,
                reason: "no --settings-json was given, so the settings read from this file were never handed over",
            )
        }
        let data: Data
        do {
            data = try Data(contentsOf: json)
        }
        catch {
            throw ReadFailure(
                path: source.path,
                reason: "the settings read from this file could not be opened at \(json.path): \(error)",
            )
        }
        return try parse(data, path: source.path)
    }

    /* `path` is the settings file the driver read `data` from, which every refusal names. */
    static func parse(_ data: Data, path: String) throws -> RuleConfiguration {
        let parsed: Any
        do {
            parsed = try JSONSerialization.jsonObject(with: data)
        }
        catch {
            let reason = (error as NSError).userInfo[NSDebugDescriptionErrorKey] as? String ?? "\(error)"
            throw ReadFailure(path: path, reason: "the settings handed over are not JSON: \(reason)")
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
        "\(key) configures formatting, and Swift has one house format built into cohere-swift that no project's settings change; remove the key, and bring any setting it needs to the house format (StandardSwiftFormat.swift)"
    }
}

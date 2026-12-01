import Foundation

/*
 What the front door hands a project's run to leave to others, in the file `COHERE_PROJECT_YIELD` names (`projectYield`
 in internal/front_door). cohere-swift reads one part of it: the Swift files the root's `ignorePatterns` match, which a
 scripts-only root's walk leaves out before it reads any, so none is checked or named (#75p367n). Discovery matches
 the patterns, with the matcher it counts them by, from the settings file it reads, so no second matcher here can
 drift from it, and the walk keeps reading only the tree's ignore files.

 The variable unset or empty is a run handed nothing, as a person's run of cohere-swift is. A file named that cannot be
 read fails the run, naming it: a run told to leave files out that checked them anyway would report on files nobody
 expects checked.
 */
enum ProjectYield {
    static let variable = "COHERE_PROJECT_YIELD"

    /* Why the file the variable named could not be read, with its path. */
    struct Failure: Error, CustomStringConvertible, Equatable {
        var description: String
    }

    /* The part of the file cohere-swift reads, the rest left to the front door. */
    private struct Encoded: Decodable {
        var ignored: [String]?
    }

    /*
     The files the root's `ignorePatterns` match, absolute with symbolic links resolved, as the file set's walk spells
     the paths it finds.
     */
    static func ignored(environment: [String: String]) throws(Failure) -> Set<String> {
        guard let named = environment[variable], !named.isEmpty else { return [] }
        let encoded: Encoded
        do {
            encoded = try JSONDecoder().decode(Encoded.self, from: Data(contentsOf: URL(fileURLWithPath: named)))
        }
        catch {
            throw Failure(
                description:
                    "\(variable) names \(named), which could not be read as what this project yields, so nothing was checked: \(error)"
            )
        }
        return Set((encoded.ignored ?? []).map { URL(fileURLWithPath: $0).resolvingSymlinksInPath().path })
    }
}

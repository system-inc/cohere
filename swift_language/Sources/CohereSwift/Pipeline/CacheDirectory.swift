import Foundation

/*
 cohere's cache directory for a project, made so that it ignores itself: the call that creates it writes a
 `.gitignore` in it holding `*`, so a run in a repository whose own rules say nothing of `.cache/` leaves
 `git status` as it found it (#6vhp0vd). The front door's `internal/cache_directory` makes it the same way, with the
 same bytes, for its table and cohere-go's store; whichever of them creates the directory first writes the file.
 Only the call that created the directory writes it, and never over a file that is there.

 A run keeps one cache folder, at its run root (#f2dnhaz). The front door that discovered several projects hands each
 project's run its folder below the root's in `COHERE_CACHE_DIRECTORY`, and the run that checks a package passes its
 environment on to cohere-swift, so the scratch is kept there. A run handed none is its own run root, and keeps the
 package's own `<root>/.cache/cohere`, as a person's run inside the package does.
 */
enum CacheDirectory {
    /* The ignore file's bytes, the same as `cache_directory.IgnoreFileContents`. */
    static let ignoreFileContents = "# cohere's cache, made by cohere and ignored whole, this file with it.\n*\n"

    /* The variable the front door hands a project's folder in, `cache_directory.Variable`. */
    static let variable = "COHERE_CACHE_DIRECTORY"

    /*
     root's cache directory, the parent of cohere-swift's scratch (`Pipeline.scratchPath(for:)`): the folder the front
     door handed in `variable`, and `own(root:)` for a run handed none. A relative value is refused as the command
     starts (`refusal(environment:)`), so one that reaches here, in a tool that never asked, is read as none, never
     against the working directory.
     */
    static func of(root: URL, environment: [String: String] = ProcessInfo.processInfo.environment) -> URL {
        guard let handed = environment[variable], handed.hasPrefix("/") else {
            return own(root: root)
        }
        return URL(fileURLWithPath: handed, isDirectory: true).standardizedFileURL
    }

    /* root's own cache directory, `<root>/.cache/cohere`, where a run handed no folder keeps its cache. */
    static func own(root: URL) -> URL {
        root.appendingPathComponent(".cache/cohere", isDirectory: true)
    }

    /*
     Why the folder the front door handed cannot be used, nil when it can or none was handed: a relative one is the
     front door's bug, and a scratch read against the working directory would be neither the folder it chose nor the
     package's own.
     */
    static func refusal(environment: [String: String] = ProcessInfo.processInfo.environment) -> String? {
        guard let handed = environment[variable], !handed.isEmpty, !handed.hasPrefix("/") else {
            return nil
        }
        return "$\(variable) is \"\(handed)\", a relative path, and must be absolute"
    }

    /*
     Makes directory and every parent it needs, and writes the ignore file in it when this call is the one that
     created it. Its parents are made with intermediate directories, and directory itself without, since only then
     does the call fail when the directory is there, which is how it knows it did not create it. The file is written
     without overwriting (`O_EXCL`), so one put there in between is never written over.
     */
    static func make(_ directory: URL) throws {
        let manager = FileManager.default
        try manager.createDirectory(at: directory.deletingLastPathComponent(), withIntermediateDirectories: true)
        do {
            try manager.createDirectory(at: directory, withIntermediateDirectories: false)
        }
        catch CocoaError.fileWriteFileExists {
            if (try? directory.resourceValues(forKeys: [.isDirectoryKey]))?.isDirectory == true {
                return
            }
            throw CocoaError(.fileWriteFileExists, userInfo: [NSFilePathErrorKey: directory.path])
        }
        do {
            try Data(ignoreFileContents.utf8).write(
                to: directory.appendingPathComponent(".gitignore"),
                options: .withoutOverwriting,
            )
        }
        catch CocoaError.fileWriteFileExists {
            /* A file put there since the directory was made is the project's, and is kept as it is. */
        }
    }
}

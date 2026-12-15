import Foundation

/*
 Where the tests make their folders, and the one way they remove them. Every folder a test makes in `base` is
 removed when that test ends, by a `defer` beside the line that made it, so a failing test cleans up too: a suite
 that leaves each fixture behind fills the temporary folder by the thousand.
 */
enum TemporaryFolder {
    /*
     `TMPDIR` when the run names one, so a suite handed a folder of its own keeps every fixture inside it and what is
     left there afterwards can be counted. Foundation's own temporary directory ignores `TMPDIR` on macOS, so it is
     only the fallback. A named folder is resolved, which takes `/private` off one under `/private/tmp`, so its paths
     have the shape the tests expect of `/var/folders/...`: a linked prefix the compilers write resolved.
     */
    static let base: URL = {
        if let named = ProcessInfo.processInfo.environment["TMPDIR"], !named.isEmpty {
            return URL(fileURLWithPath: named, isDirectory: true).resolvingSymlinksInPath()
        }
        return FileManager.default.temporaryDirectory
    }()

    /*
     The folder and everything under it, read-only parts too: a scratch checkout's `.git` holds read-only files and
     folders a plain removal stops at, so each folder is first made writable by its owner, top down. A file goes the
     same way.
     */
    static func remove(_ folder: URL) {
        makeWritable(folder)
        do {
            try FileManager.default.removeItem(at: folder)
        }
        catch {
            /*
             Ignored on purpose: the item is often gone already, or was never made, and failing a test that already
             answered would hide its answer. `TemporaryFolderTests` is where a removal that leaves things is caught.
             */
        }
    }

    /* The item and, for a folder, everything under it, writable by its owner. A link is left alone, never followed. */
    static func makeWritable(_ item: URL) {
        let attributes: [FileAttributeKey: Any]
        do {
            attributes = try FileManager.default.attributesOfItem(atPath: item.path)
        }
        catch {
            /* Nothing there to make writable. */
            return
        }
        guard let type = attributes[.type] as? FileAttributeType, type != .typeSymbolicLink,
            let permissions = attributes[.posixPermissions] as? NSNumber
        else { return }
        let owner = type == .typeDirectory ? 0o700 : 0o600
        if permissions.intValue & owner != owner {
            do {
                try FileManager.default.setAttributes(
                    [.posixPermissions: permissions.intValue | owner],
                    ofItemAtPath: item.path,
                )
            }
            catch {
                /* The removal that follows reports nothing either way; what it cannot remove stays. */
            }
        }
        guard type == .typeDirectory else { return }
        let children: [String]
        do {
            children = try FileManager.default.contentsOfDirectory(atPath: item.path)
        }
        catch {
            return
        }
        for child in children {
            makeWritable(item.appendingPathComponent(child))
        }
    }
}

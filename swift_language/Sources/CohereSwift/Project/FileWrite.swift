import Foundation

/*
 How cohere-swift writes a file, the one place it does (#mhb1zrj). Foundation's own ways stage the file in the user's
 `/var/folders/.../T/TemporaryItems` first, whatever folder it is for: `FileManager.createFile(atPath:contents:)`,
 `Data.write(to:options: .atomic)` and `String.write(to:atomically: true)`. A sandbox that lets a run write only in
 its own folder refuses that folder (ahra's commit verify does), so each of those writes failed there: measured
 2026-12-15 under its profile, every one failed in the run's own `TMPDIR`, where these succeeded. Nothing here touches
 a folder other than the target's own. `SourcesWriteNoFoundationStagingTests` fails when Sources gains one of
 Foundation's again.
 */
public enum FileWrite {
    /*
     The data written to `url` atomically: a temporary file in the target's own folder, made with `O_EXCL` so it is
     never anyone else's, written, then renamed onto the target. The rename never crosses a filesystem, and a reader
     or an interrupted run sees the old contents or the new, never half of either. The temporary file is removed when
     anything fails, and its name starts with a dot, so a walk that finds one a crash left skips it as it skips every
     hidden file. `permissions` are the new file's whole mode; nil, it gets what a new file gets, `0o666` less the
     umask, as Foundation's atomic write gives it. `unless` is asked as the last step before the rename, once the
     temporary file is whole, and what it throws refuses the write: the target keeps what it holds.
     */
    public static func atomically(
        _ data: Data,
        to url: URL,
        permissions: mode_t? = nil,
        unless refusing: () throws -> Void = {},
    ) throws {
        let temporary = url.deletingLastPathComponent()
            .appendingPathComponent(".\(url.lastPathComponent).cohere-\(UUID().uuidString)")
        let descriptor = unsafe open(temporary.path, O_CREAT | O_EXCL | O_WRONLY | O_CLOEXEC, 0o666)
        guard descriptor >= 0 else { throw Self.failure() }
        do {
            let handle = FileHandle(fileDescriptor: descriptor, closeOnDealloc: true)
            if let permissions, fchmod(descriptor, permissions) != 0 {
                throw Self.failure()
            }
            try handle.write(contentsOf: data)
            try handle.close()
            try refusing()
            guard unsafe rename(temporary.path, url.path) == 0 else { throw Self.failure() }
        }
        catch {
            /* Nothing left beside the target; the write's own failure is what the caller hears. */
            _ = unsafe unlink(temporary.path)
            throw error
        }
    }

    /*
     An empty file at `url`, made in place, or emptied when one is there: an output file a process is handed, which
     needs no atomicity, since nothing reads it before the process ends.
     */
    public static func empty(at url: URL) throws {
        let descriptor = unsafe open(url.path, O_CREAT | O_TRUNC | O_WRONLY | O_CLOEXEC, 0o666)
        guard descriptor >= 0 else { throw Self.failure() }
        close(descriptor)
    }

    /* The error `errno` names, read right after the call that set it. */
    private static func failure() -> POSIXError {
        POSIXError(POSIXErrorCode(rawValue: errno) ?? .EIO)
    }
}

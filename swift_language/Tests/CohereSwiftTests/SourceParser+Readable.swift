import Testing

@testable import CohereSwift

/* The parser as most tests want it: over files that must all read, one that does not failing the test that made it. */
extension SourceParser {
    func parse(_ owned: [FileSet.OwnedFile]) async -> Result {
        await parse(
            owned,
            unreadable: { Issue.record("a file the test needs could not be read: \($0.file): \($0.error)") },
        )
    }
}

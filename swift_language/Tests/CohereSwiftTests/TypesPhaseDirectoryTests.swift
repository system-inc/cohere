import Testing

@testable import CohereSwift

/*
 Which target a build directory's records belong to. The names are the ones measured in real scratches:
 an app's package for the testable variant, cohere-swift's own package for an executable named for its product.
 A prefix match read `cohere-swift-parity-p.build` as `cohere-swift`'s and left the parity target's files
 without a record.
 */
struct TypesPhaseDirectoryTests {
    @Test func eachDirectoryNamesItsOwnTargetOrProduct() {
        #expect(TypesPhase.directoryStem("PhotoApp-p.build") == "PhotoApp")
        #expect(TypesPhase.directoryStem("CohereSwift-t.build") == "CohereSwift")
        #expect(TypesPhase.directoryStem("PhotoAppServicesTests-p.build") == "PhotoAppServicesTests")
        #expect(TypesPhase.directoryStem("PhotoAppServices--4B1E9F07C2D85A36-testable-t.build") == "PhotoAppServices")
        #expect(TypesPhase.directoryStem("cohere-swift-p.build") == "cohere-swift")
        #expect(TypesPhase.directoryStem("cohere-swift-parity-p.build") == "cohere-swift-parity")
    }
}

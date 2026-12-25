// Package swift_tests_read_paths is what the integrate job's Swift tests read of the repository, which steward keys
// their replay on (swiftTestsKey, swiftTestsReads): their package, the paths outside it their tests read whole, and
// the policy they read part of. Its test holds every path a Swift test names to these. It sits apart
// from steward's own package so that test, the one reader of the Swift tests' sources, runs in a test binary of its
// own: Go's test cache keys a package's whole run on every file any of its tests opened, so in steward's an edit to a
// Swift test reran every steward test. A name its comments give that it doesn't declare, swiftTestsKey and
// swiftTestsReads among them, is steward's own, in command/steward.
package swift_tests_read_paths

// Package is the Swift package whose tests the integrate job's check runs, relative to the tree's root.
const Package = "swift_language"

// Files are the paths outside Package its tests read by `#filePath`, each compared whole: the contract's fixtures,
// the git index samples and the text rules' conformance corpus. What they read of policy is keyed by what it is
// (swiftTestsReads). A Swift test that reads another path outside its package adds it here, or a change
// to that path alone replays a pass that never read it.
var Files = []string{"documentation/contract/testdata", "internal/gitignore/testdata/index",
	"internal/text_rules/conformance"}

// Policy is the vocabularies and message catalog the Swift tests hold their compiled-in copies to: PolicyFiles, and the
// messages under Messages.
const (
	Policy   = "policy"
	Messages = Policy + "/messages"
)

// PolicyFiles are the files of Policy, outside Messages, that a Swift test reads, sorted. The rest are for other
// languages' rules, so a word list added for one runs no Swift test. A Swift test that reads another adds it here, or
// a change to it alone replays a pass that never read it.
var PolicyFiles = []string{Policy + "/Abbreviations.json", Policy + "/Brands.json", Policy + "/KeywordTerms.json",
	Policy + "/NameWords.json", Policy + "/Shouting.json", Policy + "/Words.txt"}

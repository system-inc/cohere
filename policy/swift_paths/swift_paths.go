// Package swift_paths names the Swift sources policy.SwiftFiles writes into cohere-swift, relative to the module root.
// It imports nothing, so steward's policy_swift generator owns them by these names without linking policy, which
// embeds every rule's messages: a test binary that linked those would change with a rule's message, and rerun every
// test it holds (#409q5yq).
package swift_paths

// Directory is where the generated sources live, from the module root.
const Directory = "swift_language/Sources/CohereSwift/Policy/"

// Owned is every source policy.SwiftFiles writes, each by name rather than by Directory, so a Swift source written by
// hand beside them is never removed as stale. policy's tests hold it to SwiftFiles in both directions, and steward's
// generator owns exactly this. It is a new slice on every call, so no caller can change another's.
func Owned() []string {
	return []string{
		Directory + "PolicyAbbreviations.generated.swift",
		Directory + "PolicyBrands.generated.swift",
		Directory + "PolicyKeywordTerms.generated.swift",
		Directory + "PolicyNameWords.generated.swift",
		Directory + "PolicyReplacedWords.generated.swift",
		Directory + "PolicyShouting.generated.swift",
		Directory + "PolicyWords.generated.swift",
		Directory + "RuleMessages.generated.swift",
	}
}

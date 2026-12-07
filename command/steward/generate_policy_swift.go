package main

// policySwiftGenerator writes the Swift sources that compile cohere's policy files into cohere-swift: the files
// policy.SwiftFiles makes, each owned by name rather than by their directory, so a Swift source written by hand beside
// them is never removed as stale.
var policySwiftGenerator = goRunGenerator(
	"policy_swift",
	"./policy/tools/generate",
	[]string{
		"swift_language/Sources/CohereSwift/Policy/PolicyAbbreviations.generated.swift",
		"swift_language/Sources/CohereSwift/Policy/PolicyBrands.generated.swift",
		"swift_language/Sources/CohereSwift/Policy/PolicyKeywordTerms.generated.swift",
		"swift_language/Sources/CohereSwift/Policy/PolicyNameWords.generated.swift",
		"swift_language/Sources/CohereSwift/Policy/PolicyShouting.generated.swift",
		"swift_language/Sources/CohereSwift/Policy/PolicyWords.generated.swift",
		"swift_language/Sources/CohereSwift/Policy/RuleMessages.generated.swift",
	},
)

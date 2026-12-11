package main

import "github.com/system-inc/cohere/policy/swift_paths"

// policySwiftGenerator writes the Swift sources that compile cohere's policy files into cohere-swift: the files
// policy.SwiftFiles makes, each owned by name rather than by their directory, so a Swift source written by hand beside
// them is never removed as stale. It owns swift_paths.Owned, which policy's tests hold to what SwiftFiles makes, read
// from a package that imports nothing, so steward links none of the rule messages policy embeds.
var policySwiftGenerator = goRunGenerator("policy_swift", "./policy/tools/generate", swift_paths.Owned())

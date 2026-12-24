// Package paths names the files internal/documentation_data's Build writes, relative to the module root. It imports
// nothing, so steward's documentation generator owns them by these names without linking the rule registries Build
// reads: a test binary that linked those would change with every rule, and rerun every test it holds (#409q5yq).
package paths

// The files Build produces under Directory. RuleNamesPath and RuleRecordPath are the ones it writes elsewhere.
const (
	Directory                = "documentation/generated"
	RulesPath                = Directory + "/rules.json"
	SetsPath                 = Directory + "/sets.json"
	CommandLineInterfacePath = Directory + "/cli.json"
	ChangelogPath            = Directory + "/changelog.json"
	BenchmarksPath           = Directory + "/benchmarks.json"
	ExamplesDirectory        = Directory + "/examples"
)

// RuleNamesPath is the Go file Build writes beside the website's data: every language's rule names, in rules.json's
// order, for the program that needs them. cohere-go's file-name rule and the folder check in discovery read
// them, since cohere's Go source names a file for the rule it ports and cohere-go can't link the TypeScript
// registry (#2xt6v5r). They are Go rather than an embed of rules.json, because a package in documentation/ would be
// named documentation, which the go command ignores, and so nothing is decoded at run time (#zyq63kk).
const RuleNamesPath = "internal/rule_names/rule_names.generated.go"

// RuleRecordPath is the record Build writes beside them: every name a TypeScript rule has had, one a line. Build only
// adds to it, so a rule that left without a line in internal/settings/retired_rules.go is still seen after every
// generator has run (#v65wj0y).
const RuleRecordPath = "internal/rule_names/every_typescript_rule.txt"

// Owned is what the documentation generator owns of what Build writes: Directory whole, since every file under it is
// one Build makes, and every file Build makes elsewhere by name. documentation_data's tests hold it to Build's output
// in both directions, and steward's generator owns exactly this. It is a new slice on every call, so no caller can
// change another's.
func Owned() []string {
	return []string{Directory, RuleNamesPath, RuleRecordPath}
}

package documentation_data

import (
	"slices"
	"strings"

	"github.com/system-inc/cohere/internal/documentation_data/paths"
)

// ruleRecordHeader opens the record of every TypeScript rule's name (paths.RuleRecordPath), each line a comment.
const ruleRecordHeader = `# Every name a TypeScript rule of cohere has had, one a line, sorted. Each is a rule today or is listed in
# internal/settings/retired_rules.go, and a test fails until it is, so a rule can't leave without a word for the
# projects that name it.
# Written by go run ./internal/documentation_data/tools/generate, which adds names and never takes one out.
# Delete a line by hand in one case alone: no release of cohere ever had the rule.
`

// readRuleRecord is the names contents, a record as renderRuleRecord writes it, holds: every line but the blank ones
// and the comments.
func readRuleRecord(contents []byte) []string {
	var names []string
	for line := range strings.Lines(string(contents)) {
		if name := strings.TrimSpace(line); name != "" && !strings.HasPrefix(name, "#") {
			names = append(names, name)
		}
	}
	return names
}

// renderRuleRecord writes the record as inputs leaves it: the names it already holds, the rules registered now and the
// retired ones, sorted, each once. A name is only ever added, so one that left the registry stays for
// UnlistedRetirements to find however often the files are written again.
func renderRuleRecord(inputs Inputs) []byte {
	names := slices.Concat(inputs.RuleRecord, inputs.RetiredRules)
	for _, registration := range inputs.Registrations {
		names = append(names, registration.Name)
	}
	slices.Sort(names)
	return []byte(ruleRecordHeader + strings.Join(slices.Compact(names), "\n") + "\n")
}

// UnlistedRetirements is every name in inputs' record that is no rule now and isn't listed as retired: a rule that
// left, or one renamed, with no line in internal/settings/retired_rules.go. A project that still names it is refused
// whole. Go's and Swift's rules aren't in the record, since their settings read no such list.
func UnlistedRetirements(inputs Inputs) []string {
	known := map[string]bool{}
	for _, registration := range inputs.Registrations {
		known[registration.Name] = true
	}
	for _, name := range inputs.RetiredRules {
		known[name] = true
	}
	return slices.DeleteFunc(slices.Clone(inputs.RuleRecord), func(name string) bool { return known[name] })
}

// UnlistedRetirementMessage says what to do about name, one of UnlistedRetirements.
func UnlistedRetirementMessage(name string) string {
	return name + " is gone: if a release had it, list it in internal/settings/retired_rules.go, or a project that " +
		"names it is refused; if no release ever had it, delete its line from " + paths.RuleRecordPath
}

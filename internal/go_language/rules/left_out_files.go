package rules

import "github.com/system-inc/cohere/internal/go_language/rule"

// judgesLeftOutFiles are the rules that also judge the files of a package a build leaves out for their build
// constraints (analysis.Pass.IgnoredFiles): vet's buildtag, for the constraints themselves, and its directive, for the
// toolchain directives. They are named here and not on rule.Rule, which holds only what every plain run reads (see
// Inputs), and TestTheRulesThatReadLeftOutFilesAreNamed holds the names to the rules' source.
var judgesLeftOutFiles = map[string]bool{rule.Namespace + "buildtag": true, rule.Namespace + "directive": true}

// JudgesLeftOutFiles reports whether the rule named ruleName, in full, judges the files a build leaves out of a
// package, so that a build has its findings in one, and that file's //cohere:ignore comments to hold to them.
func JudgesLeftOutFiles(ruleName string) bool {
	return judgesLeftOutFiles[ruleName]
}

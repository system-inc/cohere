package driver

import (
	"github.com/system-inc/cohere/internal/settings"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/internal/typescript_language/rules/nexus"
)

// testSupportFilesNotJudgedSentence is the run's account of what a library's run leaves to another: the test
// material rule judges a single file of test support only in an application, since a library's files are imported
// by projects its own program never holds.
const testSupportFilesNotJudgedSentence = "test-support files: not judged in a library's run; " +
	"the cross-repository census judges them"

// testSupportFilesNotJudged is the summary's gap (runGaps.TestSupportFilesNotJudged) for a project that declares
// itself a library and turns the test material rule on, at top level or in an override, and empty for every other.
// The rule's folder half runs in a library as anywhere, so only its file half is the gap.
func testSupportFilesNotJudged(lintConfiguration *settings.Configuration) string {
	if lintConfiguration == nil || lintConfiguration.ProjectKind != rule.ProjectKindLibrary {
		return ""
	}
	ruleName := nexus.ConsistencyRequireTestMaterialInTestsFolder.Name
	turnsOn := func(rules map[string]settings.RuleSetting) bool {
		for key, setting := range rules {
			if setting.Severity != settings.SeverityOff && settings.KeyReachesRule(key, ruleName) {
				return true
			}
		}
		return false
	}
	if turnsOn(lintConfiguration.Rules) {
		return testSupportFilesNotJudgedSentence
	}
	for _, override := range lintConfiguration.Overrides {
		if turnsOn(override.Rules) {
			return testSupportFilesNotJudgedSentence
		}
	}
	return ""
}

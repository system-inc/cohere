package nexus

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// init registers nexus/consistency-require-time-unit.
//
// A file of its own rather than a line in the package's shared `register.go`, so two authors landing at once touch
// nothing in common.
//
// No decoder: the rule takes no options. Its words are policy/TimeWords.json's, decided once for every project, and an
// option naming exempt names would be an allowance outside the External and storage cases Kirk's ruling keeps.
func init() {
	rule.Register(rule.Registration[rule.NoOptions]{Rule: ConsistencyRequireTimeUnit})
}

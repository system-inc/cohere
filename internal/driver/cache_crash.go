package driver

import "fmt"

// cacheCrash is a rule that crashed while cohere prepared the findings cache for it, which costs a run time and none of
// its findings (program.FingerprintCrash).
type cacheCrash struct {
	Rule  string `json:"rule"`
	Cause string `json:"cause"`
}

// message says which rule crashed, that it is cohere's bug, that nothing is missing, and where to report it, in the
// words of a crash that does lose a verdict (runCrash.message).
func (crash cacheCrash) message() string {
	return fmt.Sprintf("cohere's rule %s crashed while cohere prepared its cache (%s). This is a bug in cohere, not "+
		"in your code: the rule ran on every file and its findings stand, but it runs again on every file each run. "+
		"Please report it at %s with the output of `cohere --version`, the rule, and this message.",
		crash.Rule, crash.Cause, reportBugsAt)
}

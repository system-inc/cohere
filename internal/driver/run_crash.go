package driver

import (
	"fmt"
	"strings"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// runCrash is a rule that could not finish a file, or a file nothing could check, because cohere crashed.
//
// A crash is cohere's bug, never the user's, and a verdict it leaves missing fails the run (#v1ah2qq). So does a rule
// the walk stopped when its types ran out (rule.ErrorTypesRanOut), which is neither's bug and says so in its own words.
// It used to be named only under --verbose while the run ended green: TanStack/query's six react-hooks
// crashes printed a footer marker and nothing else, so a missing verdict read like a clean one. The README
// already promised that a run which could not check a file never exits 0.
type runCrash struct {
	Path string `json:"path"`
	// Rule is the rule that crashed, empty when the whole file was lost.
	Rule  string `json:"rule,omitempty"`
	Cause string `json:"cause"`
	// Language names the contract child's language that could not finish the file, as a reader says it ("Swift", "Go"),
	// and is empty for a TypeScript crash. Such a crash's Cause is the child's own sentence, and it is never a
	// panic of cohere's: cohere-swift reports a file its typed rules had no index for, cohere-go a rule
	// that failed on a package, and each says which rule it cost while every other rule ran. Wrapping that in
	// cohere's crash words would say nothing was checked and call it a bug to report, so message says the
	// child's sentence instead. Kept out of `--json`, where the cause already is that sentence.
	Language string `json:"-"`
}

// message says what crashed, that it is cohere's bug, what is missing because of it, and where to report it.
// For a file a contract child could not finish, it says the child's sentence, which already names what is
// missing.
func (crash runCrash) message() string {
	if crash.Language != "" {
		return "cohere-" + strings.ToLower(crash.Language) + " could not finish this file: " + crash.Cause
	}
	if crash.Rule != "" && crash.Cause == rule.ErrorTypesRanOut.Error() {
		return fmt.Sprintf("cohere stopped its rule %s on this file: %s, and what it answers past that can't be "+
			"trusted. The rule's verdict on this file is missing, and the file's other rules ran. A type that "+
			"multiplies out is the usual cause, such as a long chain of calls on a schema: give a step of it a type "+
			"of its own. A very long function can be too: split it. If the code is plain, report it at %s.",
			crash.Rule, crash.Cause, reportBugsAt)
	}
	what := fmt.Sprintf("cohere's rule %s crashed on this file (%s). This is a bug in cohere, not in your code: "+
		"the rule's verdict on this file is missing, and the file's other rules ran.", crash.Rule, crash.Cause)
	if crash.Rule == "" {
		what = fmt.Sprintf("cohere crashed on this file (%s). This is a bug in cohere, not in your code: "+
			"nothing in this file was checked.", crash.Cause)
	}
	return what + fmt.Sprintf(" Please report it at %s with the output of `cohere --version`, the rule, "+
		"the code that crashed it, and this message.", reportBugsAt)
}

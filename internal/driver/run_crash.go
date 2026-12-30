package driver

import (
	"fmt"
	"path/filepath"
	"strings"
)

// runCrash is a rule that could not finish a file, or a file nothing could check, because cohere crashed.
//
// A crash is cohere's bug, never the user's, and a verdict it leaves missing fails the run (#v1ah2qq). A rule the walk
// stopped when its types ran out is neither's bug, and is no crash (stoppedRule).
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
	// Fixing is whether the rule crashed on the text its file's fixes leave rather than on the file. What is missing is
	// then the fixes it would have made next, and not its verdict on the file. Kept out of `--json`, as Language is.
	Fixing bool `json:"-"`
	// InChecker is whether it was TypeScript's checker that crashed on the file, ahead of the rules
	// (program.FileCrash.InChecker). Rule is then empty. Kept out of `--json`, as Language is.
	InChecker bool `json:"-"`
	// IsHidden is whether nothing crashed and the file has a type error the run's saved types hid
	// (program.FileCrash.IsHidden). Rule is then empty, and Cause the error. Kept out of `--json`, as Language is.
	IsHidden bool `json:"-"`
	// Formatting is whether it was the formatter that failed on the file, not a rule. Rule is then formatterRuleName.
	// Kept out of `--json`, as Language is.
	Formatting bool `json:"-"`
}

// isSameRuleAndFile is whether other is of the same rule on the same file, whatever each crashed with. The compiler
// names a file with forward slashes on every system and the fix phase as the system does, so paths are compared clean.
func (crash runCrash) isSameRuleAndFile(other runCrash) bool {
	return crash.Rule == other.Rule && filepath.Clean(crash.Path) == filepath.Clean(other.Path)
}

// message says what crashed, that it is cohere's bug, what is missing because of it, and where to report it.
// For a file a contract child could not finish, it says the child's sentence, which already names what is
// missing.
func (crash runCrash) message() string {
	if crash.Language != "" {
		return "cohere-" + strings.ToLower(crash.Language) + " could not finish this file: " + crash.Cause
	}
	what := fmt.Sprintf("cohere's rule %s crashed on this file (%s). This is a bug in cohere, not in your code: "+
		"the rule's verdict on this file is missing, and the file's other rules ran.", crash.Rule, crash.Cause)
	if crash.Fixing {
		what = fmt.Sprintf("cohere's rule %s crashed on this file as its fixes leave it (%s). This is a bug in "+
			"cohere, not in your code: any fix the rule would have made next is missing, and the other rules' fixes "+
			"stand.", crash.Rule, crash.Cause)
	}
	if crash.Rule == "" {
		what = fmt.Sprintf("cohere crashed on this file (%s). This is a bug in cohere, not in your code: "+
			"nothing in this file was checked.", crash.Cause)
	}
	if crash.InChecker {
		what = fmt.Sprintf("TypeScript's checker crashed on this file (%s). This is a bug in the checker, not in your "+
			"code: what it told the rules of any type after that can't be trusted, in this file or another, so a "+
			"finding may be missing.", crash.Cause)
	}
	if crash.IsHidden {
		return fmt.Sprintf("the types cohere saved said this file has no type error, and it has one (%s). That is a "+
			"bug in cohere, not in your code. The saved types are thrown away, so run cohere again for a verdict you "+
			"can trust, and please report it at %s with the output of `cohere --version`, the last edit you made, and "+
			"this message.", crash.Cause, reportBugsAt)
	}
	if crash.Formatting {
		return fmt.Sprintf("cohere's formatter failed on this file (%s). This is a bug in cohere, not in your code: "+
			"the file's formatting was neither checked nor changed, and what the run says of its types and rules "+
			"stands. Please report it at %s with the output of `cohere --version`, the code that broke it, and this "+
			"message.", crash.Cause, reportBugsAt)
	}
	return what + fmt.Sprintf(" Please report it at %s with the output of `cohere --version`, the rule, "+
		"the code that crashed it, and this message.", reportBugsAt)
}

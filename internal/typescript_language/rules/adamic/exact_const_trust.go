package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// exactConstGuards are the rules that keep an exact const exact, in the order a withdrawn trust names them: each
// rule that trusts one declares them as its rule.Traits.Guards.
var exactConstGuards = []string{NoOptionalWidening.Name, NoHiddenKeyWrite.Name}

// exactConstTrust is whether a rule may trust an exact const to carry exactly the keys its type names: the checker
// is there to judge one, and both rules that keep it exact, adamic/no-optional-widening and
// adamic/no-hidden-key-write, are on for every file the program lints. Any file that reaches the const can give it a
// key its type hides, so the trust is the whole program's, and a repository that turns either rule off anywhere gets
// none until that override goes. adamic/single-spread trusts a spread of one with it, and adamic/no-type-predicate an
// `Object.hasOwn` on one.
//
// When a guard withdraws the trust, guard names the first of exactConstGuards some linted file turns off, and off
// where, so a finding the trust would have spared can say why it wasn't (#pcdwwnr). Both are empty when the trust
// holds, or when only the checker is missing.
type exactConstTrust struct {
	held  bool
	guard string
	off   rule.RuleOff
}

// trustsExactConsts is the exact-const trust for the file ruleContext is on.
func trustsExactConsts(ruleContext rule.Context) exactConstTrust {
	if ruleContext.TypeChecker == nil {
		return exactConstTrust{}
	}
	for _, guard := range exactConstGuards {
		if off, isOff := ruleContext.RuleOffSomewhere(guard); isOff {
			return exactConstTrust{guard: guard, off: off}
		}
	}
	return exactConstTrust{held: true}
}

// withdrawn is whether a guard, rather than a missing checker, is what keeps the trust from holding.
func (trust exactConstTrust) withdrawn() bool {
	return trust.guard != ""
}

package adamic

import "github.com/system-inc/cohere/internal/typescript_language/rule"

// exactConstGuards are the rules that keep an exact const exact, in the order a withdrawn trust names them: each
// rule that trusts one declares them as its rule.Traits.Guards.
var exactConstGuards = []string{noOptionalWideningName, NoHiddenKeyWrite.Name, InvariantMutable.Name}

// exactConstTrust is whether a rule may trust an exact const to carry exactly the keys its type names: the checker
// is there to judge one, and the three rules that keep it exact are on for every file the program lints, nowhere less
// severe than the trusting rule is in its file, or their warning would stand in for its error (#pkjhz78).
// adamic/no-optional-widening and adamic/no-hidden-key-write refuse a key added to it, and adamic/invariant-mutable a
// writable view over one of its readonly members (readonlyMadeWritable), through which `view.inner = wide` would swap
// in a value hiding keys under a member path the trust holds exact (Adamic's ruling on #wj299b1). Any file that
// reaches the const can give it a key its type hides, so the trust is the whole program's, and a repository that
// turns any of them off or down anywhere gets none until that override goes. adamic/single-spread trusts a spread of
// one with it, adamic/no-type-predicate an `Object.hasOwn` on one, and adamic/no-optional-widening a nested part of
// one.
//
// When a guard withdraws the trust, guard names the first of exactConstGuards some linted file weakens so, and weakened
// where and how, so a finding the trust would have spared can say why it wasn't (#pcdwwnr). Both are empty when the
// trust holds, or when only the checker is missing.
type exactConstTrust struct {
	held     bool
	guard    string
	weakened rule.RuleWeakened
}

// exactHeldGuards are the rules that keep a value an ExactType contract holds exact (exact_parameter.go): the three
// that keep any exact value so, invariant-mutable among them, which also refuses a writable view of a readonly field
// held exact or a property marked ExactType (exact_property.go), through which any value could be written after the
// contract checked it, nominal-class, without which a plain object typed as a class carries any value in a field the
// class holds exact, and adamic/single-spread itself, which checks every call that reaches a marked parameter. A file
// it is off for can pass anything, and one it only warns in can under a warning. In the order a withdrawn trust names
// them, the exact-const guards first, so a guard that withdraws both trusts is named the same by either.
var exactHeldGuards = []string{
	noOptionalWideningName, NoHiddenKeyWrite.Name, InvariantMutable.Name, NominalClass.Name, singleSpreadName,
}

// trustsExactConsts is the exact-const trust for the file ruleContext is on.
func trustsExactConsts(ruleContext rule.Context) exactConstTrust {
	return trustsUnder(ruleContext, exactConstGuards)
}

// trustsUnder is the trust that guards keep, for the file ruleContext is on: held while the checker is there and every
// guard is as severe everywhere as the asking rule is here (rule.Context.RuleAsSevereEverywhere), and otherwise the
// first guard that isn't.
func trustsUnder(ruleContext rule.Context, guards []string) exactConstTrust {
	if ruleContext.TypeChecker == nil {
		return exactConstTrust{}
	}
	for _, guard := range guards {
		if weakened, isLess := ruleContext.RuleLessSevereSomewhere(guard); isLess {
			return exactConstTrust{guard: guard, weakened: weakened}
		}
	}
	return exactConstTrust{held: true}
}

// exactNominalClasses answers whether every class is nominal for the file ruleContext is on: adamic/nominal-class as
// severe in every file the program lints as the asking rule is here, read as the exact trusts read their guards, so no
// object literal or other class can stand where a class type is wanted (Adamic's ruling on form 2's receiver,
// #3b0v08n). It asks once, and only when first called, so a file calling no method that declares its result exact asks
// nothing of the guard, as the held trust asks its guards only for a spread that needs them.
func exactNominalClasses(ruleContext rule.Context) func() bool {
	asked, nominal := false, false
	return func() bool {
		if !asked {
			asked, nominal = true, trustsUnder(ruleContext, []string{NominalClass.Name}).held
		}
		return nominal
	}
}

// withdrawn is whether a guard, rather than a missing checker, is what keeps the trust from holding.
func (trust exactConstTrust) withdrawn() bool {
	return trust.guard != ""
}

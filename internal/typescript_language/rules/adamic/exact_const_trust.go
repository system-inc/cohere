package adamic

import (
	"github.com/system-inc/cohere/internal/typescript_language/rule"
	"github.com/system-inc/cohere/policy"
)

// exactConstGuards are the rules that keep an exact const exact, in the order a withdrawn trust names them: each
// rule that trusts one declares them as its rule.Traits.Guards.
var exactConstGuards = []string{noOptionalWideningName, NoHiddenKeyWrite.Name, InvariantMutable.Name}

// exactConstTrust is whether a rule may trust an exact const to carry exactly the keys its type names: the checker
// is there to judge one, and the three rules that keep it exact are on for every file the program lints, and as severe
// in this one as the rule that trusts it (trustsUnder). adamic/no-optional-widening and adamic/no-hidden-key-write
// refuse a key added to it, and adamic/invariant-mutable a writable view over one of its readonly members
// (readonlyMadeWritable), through which `view.inner = wide` would swap in a value hiding keys under a member path the
// trust holds exact (Adamic's ruling on #wj299b1). Any file that reaches the const can give it a key its type hides,
// so the trust is the whole program's, and a repository that turns any of them off anywhere gets none until that
// override goes. adamic/single-spread trusts a spread of one with it, adamic/no-type-predicate an `Object.hasOwn` on
// one, and adamic/no-optional-widening a nested part of one.
//
// When a guard withdraws the trust, guard names the first of exactConstGuards that does, so a finding the trust would
// have spared can say why it wasn't (#pcdwwnr). off is where some linted file turns it off, and warns whether it is on
// everywhere and only warns here, beside an error of the trusting rule's (#pkjhz78). All are empty when the trust
// holds, or when only the checker is missing.
type exactConstTrust struct {
	held  bool
	guard string
	off   rule.RuleOff
	warns bool
}

// exactHeldGuards are the rules that keep a value an ExactType contract holds exact (exact_parameter.go): the three
// that keep any exact value so, invariant-mutable among them, which also refuses a writable view of a readonly field
// held exact or a property marked ExactType (exact_property.go), through which any value could be written after the
// contract checked it, nominal-class, without which a plain object typed as a class carries any value in a field the
// class holds exact, and adamic/single-spread itself, which checks every call that reaches a marked parameter. A file
// it is off for can pass anything. In the order a withdrawn trust names them, the exact-const guards first, so a guard
// that withdraws both trusts is named the same by either.
var exactHeldGuards = []string{
	noOptionalWideningName, NoHiddenKeyWrite.Name, InvariantMutable.Name, NominalClass.Name, singleSpreadName,
}

// trustsExactConsts is the exact-const trust the rule named asker has for the file ruleContext is on.
func trustsExactConsts(ruleContext rule.Context, asker string) exactConstTrust {
	return trustsUnder(ruleContext, asker, exactConstGuards)
}

/*
 * trustsUnder is the trust guards keep for the rule named asker, for the file ruleContext is on: held while the checker
 * is there, every guard is on for every file the program lints, and none is less severe in this file than asker is. It
 * otherwise names the first guard that fails.
 *
 * A guard off in one file withdraws the trust everywhere, since nobody then says what that file does to a value. One
 * that only warns in another file keeps it: what the guard finds there is still said, at the severity the project chose
 * for that file. In this file a warning would stand in for asker's error, and a gate that should be red would pass
 * (#pkjhz78).
 */
func trustsUnder(ruleContext rule.Context, asker string, guards []string) exactConstTrust {
	if ruleContext.TypeChecker == nil {
		return exactConstTrust{}
	}
	for _, guard := range guards {
		if off, isOff := ruleContext.RuleOffSomewhere(guard); isOff {
			return exactConstTrust{guard: guard, off: off}
		}
		if !ruleContext.RuleAsSevereFor(guard, asker) {
			return exactConstTrust{guard: guard, warns: true}
		}
	}
	return exactConstTrust{held: true}
}

// exactNominalClasses answers whether adamic/single-spread may take every class for nominal in the file ruleContext is
// on: under adamic/nominal-class, read as the exact trusts read their guards, so no object literal or other class can
// stand where a class type is wanted (Adamic's ruling on form 2's receiver, #3b0v08n). It asks once, and only when
// first called, so a file calling no method that declares its result exact asks nothing of the guard, as the held
// trust asks its guards only for a spread that needs them.
func exactNominalClasses(ruleContext rule.Context) func() bool {
	asked, nominal := false, false
	return func() bool {
		if !asked {
			asked = true
			nominal = trustsUnder(ruleContext, singleSpreadName, []string{NominalClass.Name}).held
		}
		return nominal
	}
}

// says is what the settings do to the guard that withdraws the trust, for a sentence after "the settings", with the
// guard spoken of as named, its name or "it".
func (trust exactConstTrust) says(named string) string {
	if trust.warns {
		return "only warn with " + named + " in this file"
	}
	return "turn " + named + " off for " + trust.off.Where()
}

// trustPhrases are the options of a message's `trust` phrase by name: `held`, which says nothing, and the two
// exactConstTrust.phrase chooses from.
func trustPhrases(message policy.MessageHandle) map[string]policy.MessageOption {
	return map[string]policy.MessageOption{
		"held":      message.Option("trust", "held"),
		"withdrawn": message.Option("trust", "withdrawn"),
		"warned":    message.Option("trust", "warned"),
	}
}

// phrase is the option of a message's `trust` phrase that says why the trust is withdrawn, `withdrawn` for a guard off
// somewhere and `warned` for one that only warns here, with the values that option uses added to values.
func (trust exactConstTrust) phrase(values map[string]string) string {
	values["guard"] = trust.guard
	if trust.warns {
		return "warned"
	}
	values["where"] = trust.off.Where()
	return "withdrawn"
}

// withdrawn is whether a guard, rather than a missing checker, is what keeps the trust from holding.
func (trust exactConstTrust) withdrawn() bool {
	return trust.guard != ""
}

package program

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// ruleSlot is one rule on one worker: what dispatching the rule needs that does not change between files.
type ruleSlot struct {
	name   string
	timing *RuleTiming

	// containment is the rule's boundary on the file being dispatched, made afresh each time the rule is
	// offered a file.
	containment ruleContainment

	report     func(rule.Diagnostic)
	recordNote func(key string)
	readFiles  func(reads *rule.FileReads)

	// allowance is what the rule may ask of the checker at each call on the file being dispatched.
	allowance questionAllowance

	// programView is the rule's view of the program, pointed at each file this worker dispatches and
	// released when the file ends.
	programView rule.ProgramViewSlot
}

// hear calls one of the rule's listeners inside its containment. Once the rule has crashed on this file its
// listeners are skipped, because a rule past its panic is in a state nobody tested.
func (slot *ruleSlot) hear(meter *workerMeter, listener func(node *ast.Node), node *ast.Node) {
	if slot.containment.crash != nil {
		return
	}
	defer slot.containment.recoverPanic()
	slot.allowance.renew()
	meter.call(slot.timing, listener, node)
	slot.stopIfTypesRanOut()
}

// stopIfTypesRanOut ends the rule on this file, as a crash does, once one call has spent the checker's whole allowance,
// and says whether the rule is over. From there the checker answers `any` for what it has not worked out, so what the
// rule reports is judged by a type nobody wrote and is dropped, and since a true finding may be missing too, the run
// names the rule and the file and fails. It hears nothing more of the file, so a type that never ends costs a run one
// allowance and not one at every node.
func (slot *ruleSlot) stopIfTypesRanOut() bool {
	if slot.containment.crash == nil && slot.allowance.isSpent() {
		slot.containment.crash = &RuleCrash{
			RuleName: slot.containment.ruleName,
			FileName: slot.containment.fileName,
			Cause:    rule.ErrorTypesRanOut,
		}
	}
	return slot.containment.crash != nil
}

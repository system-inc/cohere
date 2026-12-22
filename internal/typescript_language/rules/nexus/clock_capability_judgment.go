package nexus

import (
	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// clockCapabilityJudgment is one file's state: nexus's Clock, read of the program on the first read of a clock-shaped
// name, since most files have none.
type clockCapabilityJudgment struct {
	capability *capabilityJudgment
	// stopWatch is nexus's StopWatch, which a message names only where the program has it.
	stopWatch *capabilityJudgment
}

// checkCall reports `Date.now()`, `performance.now()`, and a call of `setTimeout` or `setInterval`.
func (judgment *clockCapabilityJudgment) checkCall(node *ast.Node) {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind == ast.KindPropertyAccessExpression && callee.Name().Text() == "now" {
		receiver := ast.SkipParentheses(callee.Expression())
		switch {
		case judgment.capability.isGlobal(receiver, "Date"):
			judgment.report(node, clockDateNow)
		case judgment.capability.isGlobal(receiver, "performance"):
			judgment.report(node, clockPerformanceNow)
		}
		return
	}
	switch {
	case judgment.capability.isGlobal(callee, "setTimeout"):
		judgment.reportTimer(callee, clockTimeout)
	case judgment.capability.isGlobal(callee, "setInterval"):
		judgment.reportTimer(callee, clockInterval)
	}
}

// checkNew reports `new Date()` with no argument; one with an argument converts a value and reads no clock.
func (judgment *clockCapabilityJudgment) checkNew(node *ast.Node) {
	expression := node.AsNewExpression()
	if expression.Arguments != nil && len(expression.Arguments.Nodes) > 0 {
		return
	}
	if judgment.capability.isGlobal(ast.SkipParentheses(expression.Expression), "Date") {
		judgment.report(node, clockNewDate)
	}
}

// answerTo is the first way the program's Clock answers a read, and false where it has none.
func (judgment *clockCapabilityJudgment) answerTo(read clockRead) (clockAnswer, bool) {
	for _, answer := range read.answers {
		if answer.answerMember == "" && len(judgment.capability.memberSignatures(answer.member)) > 0 ||
			answer.answerMember != "" && judgment.capability.memberAnswerHas(answer.member, answer.answerMember) {
			return answer, true
		}
	}
	return clockAnswer{}, false
}

// answerTypes are the types an answer's call may return, read off the program's Clock.
func (judgment *clockCapabilityJudgment) answerTypes(answer clockAnswer) []*checker.Type {
	typeChecker := judgment.capability.ruleContext.TypeChecker
	readTypes := memberReturnTypes(typeChecker, judgment.capability.capabilityType, answer.member)
	if answer.answerMember == "" || answer.isInstant {
		return readTypes
	}
	answerTypes := []*checker.Type{}
	for _, readType := range readTypes {
		answerTypes = append(answerTypes, memberReturnTypes(typeChecker, readType, answer.answerMember)...)
	}
	return answerTypes
}

// report reports one read of the clock on node, with the read rewritten as its reading on the clock in effect, joined
// with the import `Clock` needs: a fix where the reading has the type the read had, and a suggestion everywhere else,
// an instant in place of a Date among them (reportReplacement). A reading nexus keeps for its own timing is a
// suggestion whatever its type. A read the program's Clock can't answer names no member and has neither.
func (judgment *clockCapabilityJudgment) report(node *ast.Node, read clockRead) {
	ruleContext := judgment.capability.ruleContext
	answer, answered := judgment.answerTo(read)
	if !answered {
		ruleContext.Note("no fix: Clock lacks the member the fix calls")
		ruleContext.ReportNode(node, read.message.render(capabilityMessageNone, clockCapabilityModule, nil))
		return
	}
	way, values := capabilityMessageMember, map[string]string{"call": answer.call()}
	switch {
	case answer.isInstant:
		way = clockMessageInstant
	case answer.isReserved && judgment.stopWatch.programHasCapability():
		way = clockMessageStopWatch
		values["stopWatchModule"] = clockStopWatchModule
	case answer.isReserved:
		way = clockMessageReserved
	}
	message := read.message.render(way, clockCapabilityModule, values)
	edit, writable := judgment.capability.fix(node, answer.call())
	if !writable {
		ruleContext.ReportNode(node, message)
		return
	}
	if answer.isReserved {
		ruleContext.ReportNodeWithSuggestions(node, message, rule.Suggestion{
			Message: rule.Message{
				Id:          clockReservedReading.Id,
				Description: clockReservedReading.Render(map[string]string{"call": answer.call()}),
			},
			Fixes: []rule.Fix{edit},
		})
		return
	}
	reportReplacement(ruleContext, judgment.capability.program, node, message, edit, answer.call(),
		judgment.answerTypes(answer), clockReplacementTexts)
}

// The option of nexus's Clock for a wait that shouldn't hold the process open, by each name a nexus gives it.
const (
	clockHoldProcess  = "holdProcess"
	clockHoldsProcess = "holdsProcess"
)

// reportTimer reports one call of a platform timer on node, its message written as the program's Clock takes a wait.
func (judgment *clockCapabilityJudgment) reportTimer(node *ast.Node, timer clockTimer) {
	wait, option := judgment.scheduling(timer)
	judgment.capability.report(node, capabilityFinding{
		message:      timer.message,
		memberValues: map[string]string{"wait": wait, "option": option},
	})
}

// scheduling is how the member of the program's Clock that stands in for a timer takes a wait and its process option:
// the wait as a Duration's fields where the member's second parameter has them and otherwise as the number it is, and
// the option's name, `holdProcess` where the third parameter has it.
func (judgment *clockCapabilityJudgment) scheduling(timer clockTimer) (string, string) {
	typeChecker := judgment.capability.ruleContext.TypeChecker
	wait, option := timer.wait, clockHoldsProcess
	for _, member := range timer.message.members {
		for _, signature := range judgment.capability.memberSignatures(member) {
			parameters := signature.Parameters()
			if len(parameters) > 1 &&
				typeChecker.GetPropertyOfType(typeChecker.GetTypeOfSymbol(parameters[1]), "milliseconds") != nil {
				wait = "{ milliseconds: " + timer.wait + " }"
			}
			if len(parameters) > 2 && typeChecker.GetPropertyOfType(
				typeChecker.GetNonNullableType(typeChecker.GetTypeOfSymbol(parameters[2])),
				clockHoldProcess,
			) != nil {
				option = clockHoldProcess
			}
		}
	}
	return wait, option
}

package nexus

import (
	"math"

	"github.com/microsoft/TypeScript/tsc/shim/ast"
	"github.com/microsoft/TypeScript/tsc/shim/checker"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// instantCapabilityJudgment is one file's state: nexus's Instant, read of the program on the first `Date`-shaped name,
// since most files have none, and whether `Instant.of` answers a Date, asked on the first fix that calls `getTime` on
// what it answers.
type instantCapabilityJudgment struct {
	capability *capabilityJudgment
	// ofAnswerRead and ofAnswersGetTime are whether `Instant.of` was asked about yet, and whether what each of its
	// signatures answers has `getTime`.
	ofAnswerRead     bool
	ofAnswersGetTime bool
}

// checkNew reports `new Date(value)` given one argument or more; `new Date()` with none reads the clock and is
// nexus/correctness-require-clock's.
func (judgment *instantCapabilityJudgment) checkNew(node *ast.Node) {
	expression := node.AsNewExpression()
	if expression.Arguments == nil || len(expression.Arguments.Nodes) == 0 {
		return
	}
	if !judgment.capability.isGlobal(ast.SkipParentheses(expression.Expression), "Date") {
		return
	}
	if len(expression.Arguments.Nodes) != 1 {
		// Two or more are the parts of a wall-clock time in the host's zone, which no literal makes exact.
		judgment.report(node, instantMade, nil, "")
		return
	}
	argument := ast.SkipParentheses(expression.Arguments.Nodes[0])
	switch argument.Kind {
	case ast.KindStringLiteral:
		if !isZonedDateTimeText(argument.Text()) {
			judgment.report(node, instantMade, nil, "no fix: text that isn't RFC 3339 naming its zone")
			return
		}
		judgment.report(node, instantMade, judgment.replacedWith(node, judgment.instantOf(argument)), "")
	case ast.KindNumericLiteral:
		value, numeric := numericLiteralValue(argument.Text())
		if !numeric || math.IsInf(value, 0) || math.IsNaN(value) {
			judgment.report(node, instantMade, nil, "no fix: a number that names no instant")
			return
		}
		judgment.report(node, instantMade, judgment.replacedWith(node, judgment.instantOf(argument)), "")
	case ast.KindCallExpression:
		if !judgment.isDateMember(argument, "UTC") {
			judgment.report(node, instantMade, nil, "")
			return
		}
		judgment.reportUtc(node, argument)
	default:
		judgment.report(node, instantMade, nil, "")
	}
}

// reportUtc reports `new Date(Date.UTC(parts...))`, one finding for the pair, fixed to `Instant.of` the instant's text
// where every part is a literal Date.UTC reads exactly, and otherwise naming `Instant.onWallClock`.
func (judgment *instantCapabilityJudgment) reportUtc(node *ast.Node, utcCall *ast.Node) {
	call := utcCall.AsCallExpression()
	parts := []float64{}
	for _, part := range call.Arguments.Nodes {
		if part.Kind != ast.KindNumericLiteral {
			judgment.report(node, instantWallClock, nil, "")
			return
		}
		value, numeric := numericLiteralValue(part.Text())
		if !numeric {
			judgment.report(node, instantWallClock, nil, "")
			return
		}
		parts = append(parts, value)
	}
	text, refusal := utcInstantText(parts)
	if refusal != "" {
		judgment.report(node, instantWallClock, nil, refusal)
		return
	}
	judgment.report(node, instantMade, judgment.replacedWith(node, instantCapabilityName+"."+instantCapabilityOf+
		"('"+text+"')"), "")
}

// checkCall reports `Date.parse(text)` and `Date.UTC(parts...)`. A `Date.UTC` that is all a `new Date` is given is
// reported once, with that `new Date`.
func (judgment *instantCapabilityJudgment) checkCall(node *ast.Node) {
	switch {
	case judgment.isDateMember(node, "parse"):
		judgment.reportParse(node)
	case judgment.isDateMember(node, "UTC"):
		if judgment.isAllANewDateIsGiven(node) {
			return
		}
		judgment.report(node, instantWallClock, nil, "")
	}
}

// reportParse reports `Date.parse(text)`, fixed to `Instant.of(text).getTime()` where the text is a literal naming its
// zone and what `Instant.of` answers has `getTime`. The callee alone is rewritten and `.getTime()` written after the
// call, so the text stays as it was written.
func (judgment *instantCapabilityJudgment) reportParse(node *ast.Node) {
	call := node.AsCallExpression()
	if call.Arguments == nil || len(call.Arguments.Nodes) != 1 ||
		ast.SkipParentheses(call.Arguments.Nodes[0]).Kind != ast.KindStringLiteral {
		judgment.report(node, instantMade, nil, "")
		return
	}
	if !isZonedDateTimeText(ast.SkipParentheses(call.Arguments.Nodes[0]).Text()) {
		judgment.report(node, instantMade, nil, "no fix: text that isn't RFC 3339 naming its zone")
		return
	}
	if !judgment.instantOfAnswersGetTime() {
		judgment.report(node, instantMade, nil, "no fix: what Instant.of answers has no getTime")
		return
	}
	ruleContext := judgment.capability.ruleContext
	calleeFix, fixable := judgment.capability.fix(
		ast.SkipParentheses(call.Expression),
		instantCapabilityName+"."+instantCapabilityOf,
	)
	if !fixable {
		// fix noted why.
		judgment.report(node, instantMade, nil, "")
		return
	}
	fix, merged := ruleContext.MergeFixes([]rule.Fix{calleeFix, ruleContext.InsertAfter(node, ".getTime()")})
	if !merged {
		judgment.report(node, instantMade, nil, "no fix: the call's edits overlap")
		return
	}
	judgment.report(node, instantMade, &fix, "")
}

// isDateMember says whether a call is of member on the global Date, written `Date.member(...)` or through
// `globalThis`.
func (judgment *instantCapabilityJudgment) isDateMember(node *ast.Node, member string) bool {
	callee := ast.SkipParentheses(node.AsCallExpression().Expression)
	if callee.Kind != ast.KindPropertyAccessExpression || callee.Name().Kind != ast.KindIdentifier ||
		callee.Name().Text() != member {
		return false
	}
	return judgment.capability.isGlobal(ast.SkipParentheses(callee.Expression()), "Date")
}

// isAllANewDateIsGiven says whether a call is the one argument of a `new Date` of the global Date, through any
// parentheses.
func (judgment *instantCapabilityJudgment) isAllANewDateIsGiven(node *ast.Node) bool {
	parent := node.Parent
	for parent != nil && parent.Kind == ast.KindParenthesizedExpression {
		parent = parent.Parent
	}
	if parent == nil || parent.Kind != ast.KindNewExpression {
		return false
	}
	expression := parent.AsNewExpression()
	if expression.Arguments == nil || len(expression.Arguments.Nodes) != 1 ||
		ast.SkipParentheses(expression.Arguments.Nodes[0]) != node {
		return false
	}
	return judgment.capability.isGlobal(ast.SkipParentheses(expression.Expression), "Date")
}

// instantOf is `Instant.of` given a literal as it is written, so its quotes, escapes and digits stay as they were.
func (judgment *instantCapabilityJudgment) instantOf(literal *ast.Node) string {
	return instantCapabilityName + "." + instantCapabilityOf + "(" + judgment.capability.ruleContext.NodeText(literal) +
		")"
}

// replacedWith is node rewritten as replacement joined with the import `Instant` needs, and nil where the capability
// offers no fix, which it notes.
func (judgment *instantCapabilityJudgment) replacedWith(node *ast.Node, replacement string) *rule.Fix {
	fix, fixable := judgment.capability.fix(node, replacement)
	if !fixable {
		return nil
	}
	return &fix
}

// instantOfAnswersGetTime says whether every signature of the program's `Instant.of` answers a type with `getTime`, a
// Date's, so `.getTime()` written after it gives what `Date.parse` gave. Read once for the file.
func (judgment *instantCapabilityJudgment) instantOfAnswersGetTime() bool {
	if judgment.ofAnswerRead {
		return judgment.ofAnswersGetTime
	}
	judgment.ofAnswerRead = true
	typeChecker := judgment.capability.ruleContext.TypeChecker
	instantType := moduleFilesExportType(typeChecker, judgment.capability.moduleFiles, instantCapabilityName,
		instantCapabilityMembers)
	if instantType == nil {
		return false
	}
	of := typeChecker.GetPropertyOfType(instantType, instantCapabilityOf)
	if of == nil {
		return false
	}
	signatures := typeChecker.GetSignaturesOfType(typeChecker.GetTypeOfSymbol(of), checker.SignatureKindCall)
	if len(signatures) == 0 {
		return false
	}
	for _, signature := range signatures {
		answer := checker.CheckerGetReturnTypeOfSignature(typeChecker, signature)
		if answer == nil || typeChecker.GetPropertyOfType(answer, "getTime") == nil {
			return false
		}
	}
	judgment.ofAnswersGetTime = true
	return true
}

// report reports one Date made outside Instant on node with its message, and its fix where it has one, or the note
// that says why it has none where refusal names one.
func (judgment *instantCapabilityJudgment) report(node *ast.Node, made instantMaking, fix *rule.Fix, refusal string) {
	ruleContext := judgment.capability.ruleContext
	message := rule.Message{
		Id:          made.id,
		Description: instantTexts[made.id].Render(map[string]string{"module": instantCapabilityModule}),
	}
	if fix == nil {
		if refusal != "" {
			ruleContext.Note(refusal)
		}
		ruleContext.ReportNode(node, message)
		return
	}
	ruleContext.ReportNodeWithFixes(node, message, *fix)
}
